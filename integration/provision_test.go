package integration_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/ashirzad313/Cloud-Resource/internal/provider/aws"
	"github.com/ashirzad313/Cloud-Resource/internal/provider/simulated"
	"github.com/ashirzad313/Cloud-Resource/internal/storage/postgres"
	"github.com/ashirzad313/Cloud-Resource/internal/vm"
	sdk "github.com/aws/aws-sdk-go-v2/aws"
)

const account = "123456789012"

type launchTransport struct {
	id, state, token string
	shape            vm.Profile
	writes           []string
	volume           bool
}

func (f *launchTransport) Do(req *http.Request) (*http.Response, error) {
	if f.shape.InstanceType == "" {
		f.shape.InstanceType = "t3.micro"
		f.shape.MemoryMB = 1024
	}
	if res := safetyResponse(req, f.shape); res != nil {
		return res, nil
	}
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
			"MinCount": "1", "MaxCount": "1", "ClientToken": f.id, "ImageId": "ami-test", "InstanceType": f.shape.InstanceType,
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
		result = fmt.Sprintf(`<reservationSet><item><ownerId>123456789012</ownerId><instancesSet><item>
			<instanceId>%s</instanceId><instanceType>%s</instanceType><clientToken>%s</clientToken>
			<instanceState><name>%s</name></instanceState><tagSet>
			<item><key>CloudResourceVM</key><value>%s</value></item>
			<item><key>ManagedBy</key><value>CloudResource-EC2-Lab</value></item>
			</tagSet></item></instancesSet></item></reservationSet>`, instanceID, f.shape.InstanceType, f.token, f.state, f.id)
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

func safetyResponse(r *http.Request, p vm.Profile) *http.Response {
	var body string
	if strings.HasPrefix(r.URL.Host, "sts.") {
		body = `<GetCallerIdentityResponse><GetCallerIdentityResult><Account>123456789012</Account></GetCallerIdentityResult></GetCallerIdentityResponse>`
	} else if strings.Contains(r.URL.Host, "freetier") {
		body = `{"accountId":"123456789012","accountPlanStatus":"ACTIVE","accountPlanType":"FREE","accountPlanExpirationDate":"2099-01-01T00:00:00Z","accountPlanRemainingCredits":{"amount":10,"unit":"USD"}}`
	} else {
		if err := r.ParseForm(); err != nil || r.Form.Get("Action") != "DescribeInstanceTypes" {
			return nil
		}
		body = fmt.Sprintf(`<DescribeInstanceTypesResponse><instanceTypeSet><item><instanceType>%s</instanceType><freeTierEligible>true</freeTierEligible><vCpuInfo><defaultVCpus>2</defaultVCpus></vCpuInfo><memoryInfo><sizeInMiB>%d</sizeInMiB></memoryInfo></item></instanceTypeSet></DescribeInstanceTypesResponse>`, p.InstanceType, p.MemoryMB)
	}
	return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body)), Request: r}
}

// Simulate process loss exactly after AWS accepts RunInstances. No result or
// lease release reaches PostgreSQL. All later calls use a fresh executor.
type crashAfterLaunch struct{ vm.Provisioner }

func (c crashAfterLaunch) Launch(ctx context.Context, o vm.Operation) (string, error) {
	_, err := c.Provisioner.Launch(ctx, o)
	if err != nil {
		return "", err
	}
	panic("worker interrupted")
}

func TestManagedLifecycle(t *testing.T) {
	pool, _ := newDatabase(t)
	ctx := t.Context()
	api, worker, operator := roles(t, pool)
	repo := postgres.NewVMRepository(worker)
	approver := postgres.NewVMRepository(operator)
	call, owner, other := testAPI(t, api, postgres.NewVMRepository(api))
	var me struct {
		ID string `json:"user_id"`
	}
	call(owner, "GET", "/auth/me", "", 200, &me)
	const create = `{"name":"lab","provider":"aws"}`
	call("", "POST", "/vms", create, 401, nil)
	call(owner, "POST", "/vms", `{"name":"lab","provider":"aws","instance_id":"i-12345678"}`, 400, nil)
	call(owner, "POST", "/vms", `{"name":"lab","provider":"aws","cpu_cores":2}`, 400, nil)
	call(owner, "POST", "/vms", create, 403, nil)
	if err := approver.Authorize(ctx, me.ID, account, profile(t)); err != nil {
		t.Fatal(err)
	}
	call(other, "POST", "/vms", create, 403, nil)
	var machine, replay vm.VirtualMachine
	call(owner, "POST", "/vms", create, 202, &machine)
	call(owner, "POST", "/vms", create, 202, &replay)
	call(owner, "POST", "/vms", `{"name":"lab","provider":"simulated"}`, 409, nil)
	call(owner, "POST", "/vms", `{"name":"different","provider":"aws"}`, 409, nil)
	if machine.ID != replay.ID || !machine.EC2Managed || machine.Status != "provisioning" {
		t.Fatal("admission or replay")
	}
	path := "/vms/" + machine.ID
	confirm := fmt.Sprintf(`{"confirm":"%s"}`, machine.ID)
	call(owner, "DELETE", path, "", 409, nil)
	call(owner, "POST", path+"/start", "", 409, nil)
	call(owner, "POST", path+"/terminate", confirm, 409, nil)
	fake := &launchTransport{shape: profile(t), id: machine.ID, token: machine.ID, state: "pending"}
	client := aws.NewClient(sdk.Config{Region: vm.EC2Region, Credentials: sdk.AnonymousCredentials{}, HTTPClient: fake})
	if err := client.CheckSpending(ctx, account, profile(t)); err != nil {
		t.Fatal(err)
	}
	if err := client.CheckSpending(ctx, "999999999999", profile(t)); err == nil {
		t.Fatal("account mismatch accepted")
	}
	if op, err := repo.Claim(ctx, vm.AWS, "999999999999"); err != nil || op != nil {
		t.Fatal("cross-account recovery")
	}
	w := vm.Executor{Account: account, Store: repo, Provider: crashAfterLaunch{client}}
	func() {
		defer func() {
			if recover() != "worker interrupted" {
				t.Errorf("expected simulated crash, writes %v", fake.writes)
			}
		}()
		if err := w.Step(ctx); err != nil {
			t.Fatal(err)
		}
	}()
	if t.Failed() {
		return
	}
	if op, err := repo.Claim(ctx, vm.AWS, account); err != nil || op != nil {
		t.Fatal("second worker took active lease")
	}
	if _, err := pool.Exec(ctx, `UPDATE provisioning_operations SET lease_until=now()-interval '1 second' WHERE lease_id IS NOT NULL`); err != nil {
		t.Fatal(err)
	}
	w = vm.Executor{Account: account, Store: repo, Provider: client}
	tick := func(state, want string) vm.VirtualMachine {
		t.Helper()
		fake.state = state
		if _, err := pool.Exec(ctx, `UPDATE provisioning_operations SET next_attempt=now()`); err != nil {
			t.Fatal(err)
		}
		if err := w.Step(ctx); err != nil {
			t.Fatal(err)
		}
		var got vm.VirtualMachine
		call(owner, "GET", path, "", 200, &got)
		if got.Status != want {
			t.Fatalf("observed %s got %+v expected %s, writes %v", state, got, want, fake.writes)
		}
		return got
	}
	fake.token = "wrong"
	if got := tick("pending", "provisioning"); got.ProvisioningIssue == nil {
		t.Fatal("unverified identity")
	}
	fake.token = machine.ID
	tick("pending", "starting")
	tick("running", "running")
	call(owner, "POST", path+"/stop", "", 202, nil)
	tick("running", "stopping")
	tick("stopped", "stopped")
	call(owner, "POST", path+"/start", "", 202, nil)
	tick("stopped", "starting")
	tick("running", "running")
	call(other, "POST", path+"/terminate", confirm, 404, nil)
	call(owner, "POST", path+"/terminate", `{"confirm":"wrong"}`, 400, nil)
	call(owner, "POST", path+"/terminate", confirm, 202, nil)
	call(owner, "POST", path+"/terminate", confirm, 202, nil)
	tick("running", "terminating")
	tick("shutting-down", "terminating")
	fake.volume = true
	if got := tick("terminated", "terminated"); !got.CleanupPending {
		t.Fatal("disk still present")
	}
	if !errors.Is(approver.Authorize(ctx, me.ID, account, profile(t)), vm.ErrConflict) {
		t.Fatal("slot released before disk verification")
	}
	fake.volume = false
	if got := tick("terminated", "terminated"); got.CleanupPending {
		t.Fatal("slot not released")
	}
	call(owner, "POST", "/vms", create, 202, &replay)
	if replay.Status != "terminated" || !slices.Equal(fake.writes, []string{"RunInstances", "StopInstances", "StartInstances", "TerminateInstances"}) {
		t.Fatalf("unexpected lifecycle: %s %v", replay.Status, fake.writes)
	}
	if err := approver.Authorize(ctx, me.ID, account, profile(t)); err != nil {
		t.Fatal(err)
	}
	t.Log("Recovered a lost response. Exactly one launch. Slot held until EBS verification.")
}

func TestSimulatedRecovery(t *testing.T) {
	pool, _ := newDatabase(t)
	ctx := t.Context()
	repo := postgres.NewVMRepository(pool)
	call, owner, other := testAPI(t, pool, repo)
	var machine, second vm.VirtualMachine
	const create = `{"name":"test"}`
	call(owner, "POST", "/vms", create, 202, &machine)
	call(other, "POST", "/vms", create, 202, &second)
	if machine.ID == second.ID || machine.Provider != vm.Simulated {
		t.Fatal("owner scope or safe default")
	}
	op, err := repo.Claim(ctx, vm.Simulated, "")
	if err != nil || op == nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, "UPDATE provisioning_operations SET lease_until=now()-interval '1 second' WHERE lease_id IS NOT NULL"); err != nil {
		t.Fatal(err)
	}
	w := vm.Executor{Provider: simulated.Provider{State: repo}, Store: repo}
	for range 2 {
		if err = w.Step(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if !errors.Is(repo.Release(ctx, *op, "failed", "stale"), vm.ErrConflict) {
		t.Fatal("expired worker wrote state")
	}
	call(owner, "GET", "/vms/"+machine.ID, "", 200, &machine)
	if machine.Status != "running" {
		t.Fatal("worker did not recover")
	}
	call(other, "GET", "/vms/"+machine.ID, "", 404, nil)
}

func TestConcurrentAdmissionAndRollback(t *testing.T) {
	pool, _ := newDatabase(t)
	ctx := t.Context()
	api, worker, _ := roles(t, pool)
	repo := postgres.NewVMRepository(api)
	call, owner, _ := testAPI(t, api, repo)
	var me struct {
		ID string `json:"user_id"`
	}
	call(owner, "GET", "/auth/me", "", 200, &me)
	svc := vm.NewService(repo, profile(t))
	input := vm.CreateInput{Name: "parallel"}
	const key = "20023456-aaaa-4444-bbbb-222222222222"
	if _, err := pool.Exec(ctx, "REVOKE INSERT(vm_id,permit_id) ON provisioning_operations FROM cr_api"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Provision(ctx, me.ID, key, input); err == nil {
		t.Fatal("accepted request without durable operation")
	}
	var count int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM virtual_machines").Scan(&count); err != nil || count != 0 {
		t.Fatal("orphan VM after rollback", err)
	}
	if _, err := pool.Exec(ctx, "GRANT INSERT(vm_id,permit_id) ON provisioning_operations TO cr_api"); err != nil {
		t.Fatal(err)
	}
	results := make(chan vm.VirtualMachine, 8)
	for range cap(results) {
		go func() {
			v, err := svc.Provision(ctx, me.ID, key, input)
			if err != nil {
				t.Error(err)
			}
			results <- v
		}()
	}
	var id string
	for range cap(results) {
		v := <-results
		if v.ID == "" || (id != "" && id != v.ID) {
			t.Error("one key returned different identities")
		}
		id = v.ID
	}
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM provisioning_operations").Scan(&count); err != nil || count != 1 {
		t.Fatal("expected exactly one operation", err)
	}
	workers := postgres.NewVMRepository(worker)
	exec := vm.Executor{Provider: simulated.Provider{State: workers}, Store: workers}
	if err := exec.Step(ctx); err != nil {
		t.Fatal(err)
	}
	path := "/vms/" + id
	call(owner, "POST", path+"/stop", "", 202, nil)
	for range 2 {
		if _, err := pool.Exec(ctx, "UPDATE provisioning_operations SET next_attempt=now()"); err != nil {
			t.Fatal(err)
		}
		if err := exec.Step(ctx); err != nil {
			t.Fatal(err)
		}
	}
	call(owner, "DELETE", path, "", 204, nil)
}
