package integration_test

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/ashirzad313/Cloud-Resource/internal/provider/aws"
	"github.com/ashirzad313/Cloud-Resource/internal/storage/postgres"
	"github.com/ashirzad313/Cloud-Resource/internal/vm"
	sdk "github.com/aws/aws-sdk-go-v2/aws"
)

const account = "123456789012"

type launchTransport struct {
	id, state, token string
	writes           []string
	volume           bool
}

func (f *launchTransport) Do(req *http.Request) (*http.Response, error) {
	defer req.Body.Close()
	if err := req.ParseForm(); err != nil {
		return nil, err
	}
	param := req.Form.Get
	action := param("Action")
	var result string
	switch action {
	case "DescribeSubnets":
		result = "<subnetSet><item><subnetId>subnet-test</subnetId><vpcId>vpc-test</vpcId><availableIpAddressCount>10</availableIpAddressCount></item></subnetSet>"
	case "DescribeSecurityGroups":
		result = "<securityGroupInfo><item><ownerId>" + account + "</ownerId><groupId>sg-test</groupId></item></securityGroupInfo>"
	case "DescribeImages":
		result = `<imagesSet><item><imageId>ami-test</imageId><creationDate>2026-01-01</creationDate>
			<rootDeviceName>/dev/xvda</rootDeviceName><blockDeviceMapping><item><deviceName>/dev/xvda</deviceName>
			<ebs><volumeSize>8</volumeSize></ebs></item></blockDeviceMapping></item></imagesSet>`
	case "RunInstances":
		for k, want := range map[string]string{
			"MinCount": "1", "MaxCount": "1", "ClientToken": f.id, "ImageId": "ami-test", "InstanceType": "t3.micro",
			"NetworkInterface.1.AssociatePublicIpAddress": "false", "NetworkInterface.1.SubnetId": "subnet-test",
			"BlockDeviceMapping.1.Ebs.DeleteOnTermination": "true", "BlockDeviceMapping.1.Ebs.VolumeSize": "8",
			"CreditSpecification.CpuCredits": "standard", "MetadataOptions.HttpTokens": "required",
			"TagSpecification.1.ResourceType": "instance", "TagSpecification.2.ResourceType": "volume",
			"TagSpecification.1.Tag.2.Value": f.id, "TagSpecification.2.Tag.2.Value": f.id,
		} {
			if param(k) != want {
				return nil, fmt.Errorf("incorrect launch value %s: %q, want %q", k, param(k), want)
			}
		}
		f.writes = append(f.writes, action)
		result = "<instancesSet><item><instanceId>" + instanceID + "</instanceId></item></instancesSet>"
	case "DescribeInstances":
		if param("InstanceId.1") != instanceID && param("Filter.1.Value.1") != f.id {
			return nil, errors.New("unscoped discovery")
		}
		result = fmt.Sprintf(`<reservationSet><item><instancesSet><item>
			<instanceId>%s</instanceId><instanceType>t3.micro</instanceType><clientToken>%s</clientToken>
			<instanceState><name>%s</name></instanceState><tagSet>
			<item><key>CloudResourceVM</key><value>%s</value></item>
			<item><key>ManagedBy</key><value>CloudResource-EC2-Lab</value></item>
			</tagSet></item></instancesSet></item></reservationSet>`, instanceID, f.token, f.state, f.id)
	case "StopInstances", "StartInstances", "TerminateInstances":
		if param("InstanceId.1") != instanceID || param("InstanceId.2") != "" {
			return nil, errors.New("unexpected target")
		}
		f.writes = append(f.writes, action)
		result = "<instancesSet/>"
	case "DescribeVolumes":
		result = "<volumeSet/>"
		if f.volume {
			result = "<volumeSet><item><volumeId>vol-test</volumeId></item></volumeSet>"
		}
	default:
		return nil, fmt.Errorf("unexpected operation %s", action)
	}
	body := fmt.Sprintf("<%sResponse>%s</%sResponse>", action, result, action)
	return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
}

func TestManagedLifecycle(t *testing.T) {
	pool, connect := newDatabase(t)
	repo := postgres.NewVMRepository(pool)
	call, owner, other := testAPI(t, pool, repo)
	ctx := t.Context()
	conn := connect()
	var machine, replay, second vm.VirtualMachine
	const create = `{"name":"lab"}`
	call("", "POST", "/vms/ec2", create, 401, nil)
	call(owner, "POST", "/vms/ec2", `{"name":"lab","instance_id":"i-12345678"}`, 400, nil)
	call(owner, "POST", "/vms/ec2", create, 202, &machine)
	call(owner, "POST", "/vms/ec2", create, 202, &replay)
	call(owner, "POST", "/vms/ec2", `{"name":"other"}`, 409, nil)
	call(other, "POST", "/vms/ec2", create, 202, &second)
	if !machine.EC2Managed || machine.ID != replay.ID || second.ID == machine.ID || machine.Status != "provisioning" {
		t.Fatal("owner-scoped creation failed")
	}
	path := "/vms/" + machine.ID
	confirm := fmt.Sprintf(`{"confirm":"%s"}`, machine.ID)
	call(owner, "DELETE", path, "", 409, nil)
	call(owner, "POST", path+"/start", "", 409, nil)
	call(owner, "POST", path+"/terminate", confirm, 409, nil)
	pending := func(ownerID, awsAccount, want string) {
		t.Helper()
		got, err := postgres.PendingLab(ctx, conn, ownerID, awsAccount)
		if err != nil || got != want {
			t.Fatalf("pending lab got %q, want %q, err=%v", got, want, err)
		}
	}
	pending(machine.OwnerID, account, "")
	if err := postgres.LockLab(ctx, conn); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(postgres.LockLab(ctx, connect()), vm.ErrConflict) {
		t.Fatal("parallel cleanup admitted during active lab")
	}
	if err := postgres.ClaimLaunch(ctx, conn, machine, account); err != nil {
		t.Fatal(err)
	}
	if postgres.ClaimLaunch(ctx, conn, replay, account) == nil || postgres.ClaimLaunch(ctx, conn, second, account) == nil {
		t.Fatal("duplicate or concurrent launch")
	}
	if postgres.CheckLaunch(ctx, conn, machine, "wrong") == nil {
		t.Fatal("cross-account recovery")
	}
	t.Log("One committed request per key and owner. Second concurrent launch blocked.")
	fake := &launchTransport{id: machine.ID, token: machine.ID, state: "pending"}
	client := aws.NewClient(sdk.Config{Region: vm.EC2Region, Credentials: sdk.AnonymousCredentials{}, HTTPClient: fake})
	spec, err := client.LabSpec(ctx, account)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Launch(ctx, machine.ID, spec); err != nil {
		t.Fatal(err)
	}
	// Drop the first process's session before it can persist the AWS ID.
	if err := conn.Close(ctx); err != nil {
		t.Fatal(err)
	}
	conn = connect()
	if err := postgres.LockLab(ctx, conn); err != nil {
		t.Fatal(err)
	}
	pending(machine.OwnerID, account, machine.ID)
	pending(machine.OwnerID, "999999999999", "")
	pending(second.OwnerID, account, "")
	restored, err := postgres.PendingLab(ctx, conn, machine.OwnerID, account)
	if err != nil {
		t.Fatal(err)
	}
	found, err := client.Discover(ctx, restored)
	if err != nil || found != instanceID {
		t.Fatalf("discovery: %s %v", found, err)
	}
	b := vm.Binding{VMID: machine.ID, InstanceID: found, Region: vm.EC2Region, Managed: true}
	store, err := postgres.LockEC2(ctx, conn, b)
	if err != nil {
		t.Fatal(err)
	}
	worker := vm.EC2Worker{Provider: client, Store: store, Control: true}
	sync := func(state, want string) {
		t.Helper()
		fake.state = state
		plan, err := worker.Sync(ctx)
		if err != nil || plan.Status != want {
			t.Fatalf("sync %s: %+v %v", state, plan, err)
		}
	}
	sync("pending", "starting")
	sync("running", "running")
	if !errors.Is(store.Unlink(ctx), vm.ErrNotFound) {
		t.Fatal("managed VM unlinked")
	}
	call(owner, "POST", path+"/stop", "", 202, nil)
	sync("running", "stopping")
	sync("stopped", "stopped")
	call(owner, "POST", path+"/start", "", 202, nil)
	sync("stopped", "starting")
	sync("running", "running")
	call(other, "POST", path+"/terminate", confirm, 404, nil)
	call(owner, "POST", path+"/terminate", `{"confirm":"wrong"}`, 400, nil)
	call(owner, "POST", path+"/terminate", confirm, 202, nil)
	call(owner, "POST", path+"/terminate", confirm, 202, nil)
	fake.token = "wrong-token"
	if _, err := worker.Sync(ctx); !errors.Is(err, aws.ErrBinding) {
		t.Fatal("mismatched token accepted")
	}
	fake.token = machine.ID
	sync("running", "terminating")
	sync("shutting-down", "terminating")
	sync("terminated", "terminated")
	call(owner, "POST", "/vms/ec2", create, 202, &replay)
	if replay.Status != "terminated" || !slices.Equal(fake.writes, []string{"RunInstances", "StopInstances", "StartInstances", "TerminateInstances"}) {
		t.Fatalf("unexpected lifecycle: %s, %v", replay.Status, fake.writes)
	}
	// Terminated is not enough. Keep the reservation through the EBS check.
	if err := conn.Close(ctx); err != nil {
		t.Fatal(err)
	}
	conn = connect()
	if err := postgres.LockLab(ctx, conn); err != nil {
		t.Fatal(err)
	}
	pending(machine.OwnerID, account, machine.ID)
	if postgres.ClaimLaunch(ctx, conn, second, account) == nil {
		t.Fatal("released the lab slot before verifying disk cleanup")
	}
	if postgres.FinishLab(ctx, conn, replay, "999999999999") == nil {
		t.Fatal("released another AWS account's lab")
	}
	fake.volume = true
	if client.CheckVolumes(ctx, machine.ID) == nil {
		t.Fatal("missed remaining volume")
	}
	fake.volume = false
	if err := client.CheckVolumes(ctx, machine.ID); err != nil {
		t.Fatal(err)
	}
	if err := postgres.FinishLab(ctx, conn, replay, account); err != nil {
		t.Fatal(err)
	}
	pending(machine.OwnerID, account, "")
	t.Log("Two interrupted sessions recovered. One EC2 launch. Slot held until EBS verification.")
	if err := postgres.ClaimLaunch(ctx, conn, second, account); err != nil {
		t.Fatal(err)
	}
	if err := postgres.RejectLaunch(ctx, conn, second.ID); err != nil {
		t.Fatal(err)
	}
	pending(second.OwnerID, account, "")
	t.Log("Verified launch recovery, stop, restart, owner-only termination and EBS checks.")
}
