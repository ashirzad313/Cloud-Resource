package aws

import (
	"context"
	"errors"
	"fmt"

	"github.com/ashirzad313/Cloud-Resource/internal/vm"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	"github.com/aws/aws-sdk-go-v2/service/ec2/types"
)

const manager = "CloudResource-EC2-Lab"

type LaunchSpec struct {
	image, subnet, group, root string
}

func filter(name, value string) types.Filter {
	return types.Filter{Name: aws.String(name), Values: []string{value}}
}

// Resolve resources from the operator's own default VPC and Amazon catalog.
// None of these selectors are accepted in an Internet-facing request.
func (c *Client) LabSpec(ctx context.Context, account string) (LaunchSpec, error) {
	var spec LaunchSpec
	if c.region != vm.EC2Region || account == "" {
		return spec, ErrBinding
	}
	networks, err := c.compute.DescribeSubnets(ctx, &ec2.DescribeSubnetsInput{
		Filters: []types.Filter{filter("default-for-az", "true"), filter("owner-id", account),
			filter("state", "available")},
	})
	if err != nil {
		return spec, err
	}
	var vpc string
	for _, subnet := range networks.Subnets {
		id := aws.ToString(subnet.SubnetId)
		if aws.ToInt32(subnet.AvailableIpAddressCount) > 0 && !aws.ToBool(subnet.AssignIpv6AddressOnCreation) &&
			id != "" && (spec.subnet == "" || id < spec.subnet) {
			spec.subnet, vpc = id, aws.ToString(subnet.VpcId)
		}
	}
	if vpc == "" {
		return spec, errors.New("no available default subnet in this account")
	}
	groups, err := c.compute.DescribeSecurityGroups(ctx, &ec2.DescribeSecurityGroupsInput{
		Filters: []types.Filter{filter("vpc-id", vpc), filter("group-name", "default")},
	})
	if err != nil {
		return spec, err
	}
	if len(groups.SecurityGroups) != 1 || aws.ToString(groups.SecurityGroups[0].OwnerId) != account {
		return spec, ErrBinding
	}
	group := groups.SecurityGroups[0]
	spec.group = aws.ToString(group.GroupId)
	// Never change an existing group. Reject CIDRs, prefix lists and other groups.
	for _, rule := range group.IpPermissions {
		if len(rule.IpRanges)+len(rule.Ipv6Ranges)+len(rule.PrefixListIds) != 0 {
			return spec, errors.New("default security group permits external ingress")
		}
		for _, pair := range rule.UserIdGroupPairs {
			if aws.ToString(pair.GroupId) != spec.group {
				return spec, errors.New("default security group permits another group")
			}
		}
	}
	images := ec2.NewDescribeImagesPaginator(c.compute, &ec2.DescribeImagesInput{
		Owners: []string{"amazon"}, Filters: []types.Filter{
			filter("name", "al2023-ami-2023.*-kernel-*-x86_64"), filter("state", "available"),
			filter("architecture", "x86_64"), filter("root-device-type", "ebs"),
			filter("virtualization-type", "hvm"), filter("free-tier-eligible", "true"),
		},
	})
	var newest string
	for images.HasMorePages() {
		page, err := images.NextPage(ctx)
		if err != nil {
			return spec, err
		}
		for _, img := range page.Images {
			if len(img.BlockDeviceMappings) != 1 || len(img.ProductCodes) != 0 {
				continue
			}
			root := img.BlockDeviceMappings[0]
			if root.Ebs == nil || aws.ToInt32(root.Ebs.VolumeSize) != 8 ||
				aws.ToString(root.DeviceName) != aws.ToString(img.RootDeviceName) {
				continue
			}
			if date := aws.ToString(img.CreationDate); date > newest {
				newest, spec.image, spec.root = date, aws.ToString(img.ImageId), aws.ToString(img.RootDeviceName)
			}
		}
	}
	if spec.image == "" || spec.root == "" || spec.group == "" {
		return spec, errors.New("no eligible Amazon Linux 2023 image or security group")
	}
	return spec, nil
}

func owned(instance types.Instance, id string) bool {
	var match, managed bool
	for _, tag := range instance.Tags {
		switch aws.ToString(tag.Key) {
		case "CloudResourceVM":
			match = aws.ToString(tag.Value) == id
		case "ManagedBy":
			managed = aws.ToString(tag.Value) == manager
		}
	}
	return id != "" && aws.ToString(instance.ClientToken) == id && match && managed
}

// Launch one fixed-shape disposable VM. Keep one token and one immutable
// launch request per VM. A subsequent process only performs discovery.
func (c *Client) Launch(ctx context.Context, id string, spec LaunchSpec) (string, error) {
	if c.region != vm.EC2Region || id == "" || spec.image == "" || spec.group == "" || spec.subnet == "" || spec.root == "" {
		return "", ErrBinding
	}
	tags := []types.Tag{
		{Key: aws.String("Name"), Value: aws.String("cloud-resource-" + id)},
		{Key: aws.String("CloudResourceVM"), Value: aws.String(id)},
		{Key: aws.String("ManagedBy"), Value: aws.String(manager)},
	}
	out, err := c.compute.RunInstances(ctx, &ec2.RunInstancesInput{
		ClientToken: aws.String(id), ImageId: aws.String(spec.image),
		InstanceType: types.InstanceTypeT3Micro, MinCount: aws.Int32(1), MaxCount: aws.Int32(1),
		CreditSpecification: &types.CreditSpecificationRequest{CpuCredits: aws.String("standard")},
		MetadataOptions:     &types.InstanceMetadataOptionsRequest{HttpTokens: "required"},
		NetworkInterfaces: []types.InstanceNetworkInterfaceSpecification{{
			DeviceIndex: aws.Int32(0), SubnetId: aws.String(spec.subnet), Groups: []string{spec.group},
			AssociatePublicIpAddress: aws.Bool(false), DeleteOnTermination: aws.Bool(true),
		}},
		BlockDeviceMappings: []types.BlockDeviceMapping{{
			DeviceName: aws.String(spec.root),
			Ebs: &types.EbsBlockDevice{
				VolumeType: "gp3", VolumeSize: aws.Int32(8), DeleteOnTermination: aws.Bool(true),
				Encrypted: aws.Bool(true),
			},
		}},
		TagSpecifications: []types.TagSpecification{
			{ResourceType: "instance", Tags: tags}, {ResourceType: "volume", Tags: tags},
		},
	}, func(o *ec2.Options) { o.RetryMaxAttempts = 1 })
	if err != nil {
		return "", err
	}
	if len(out.Instances) != 1 || aws.ToString(out.Instances[0].InstanceId) == "" {
		return "", errors.New("uncertain launch result")
	}
	return aws.ToString(out.Instances[0].InstanceId), nil
}

// Never infer deletion from a missing response. Look up only this launch token.
func (c *Client) Discover(ctx context.Context, id string) (string, error) {
	if id == "" || c.region != vm.EC2Region {
		return "", ErrBinding
	}
	out, err := c.instances.DescribeInstances(ctx, &ec2.DescribeInstancesInput{
		Filters: []types.Filter{filter("client-token", id)},
	})
	if err != nil {
		return "", err
	}
	if out.NextToken != nil || len(out.Reservations) > 1 {
		return "", ErrBinding
	}
	if len(out.Reservations) == 0 {
		return "", errors.New("launch not yet visible")
	}
	items := out.Reservations[0].Instances
	if len(items) != 1 || !owned(items[0], id) || items[0].InstanceType != "t3.micro" {
		return "", ErrBinding
	}
	return aws.ToString(items[0].InstanceId), nil
}

func (c *Client) CheckVolumes(ctx context.Context, id string) error {
	out, err := c.compute.DescribeVolumes(ctx, &ec2.DescribeVolumesInput{
		Filters: []types.Filter{filter("tag:CloudResourceVM", id)},
	})
	if err != nil {
		return err
	}
	if len(out.Volumes) != 0 || out.NextToken != nil {
		return fmt.Errorf("tagged volumes still visible: %d", len(out.Volumes))
	}
	return nil
}

// A single launch attempt allows definite authorization or validation failures
// to release the lab slot. Unknown errors must retain the recovery record.
func DefinitelyRejected(err error) bool {
	var service interface{ ErrorCode() string }
	if errors.As(err, &service) {
		switch service.ErrorCode() {
		case "UnauthorizedOperation", "AccessDenied", "AuthFailure", "InvalidAMIID.NotFound",
			"InvalidParameterValue", "InvalidParameterCombination", "InsufficientInstanceCapacity",
			"InstanceLimitExceeded", "VcpuLimitExceeded", "Unsupported", "OptInRequired":
			return true
		}
	}
	return false
}
