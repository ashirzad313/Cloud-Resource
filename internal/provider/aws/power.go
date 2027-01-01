package aws

import (
	"context"
	"errors"
	"fmt"

	"github.com/ashirzad313/Cloud-Resource/internal/vm"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
)

type powerAPI interface {
	StartInstances(context.Context, *ec2.StartInstancesInput, ...func(*ec2.Options)) (*ec2.StartInstancesOutput, error)
	StopInstances(context.Context, *ec2.StopInstancesInput, ...func(*ec2.Options)) (*ec2.StopInstancesOutput, error)
}

var ErrBinding = errors.New("instance must match the selected ID, approved type and CloudResourceVM tag")

// Observe verifies the operator's binding on every read. A missing instance,
// absent tag or permission error must never become a synthetic stopped state.
func (c *Client) Observe(ctx context.Context, b vm.Binding) (string, error) {
	if err := b.Validate(); err != nil {
		return "", err
	}
	if c.region != b.Region {
		return "", errors.New("EC2 client region differs from the VM region")
	}
	out, err := c.instances.DescribeInstances(ctx, &ec2.DescribeInstancesInput{
		InstanceIds: []string{b.InstanceID},
	})
	if err != nil {
		return "", fmt.Errorf("describe instance: %w", err)
	}
	if len(out.Reservations) != 1 || len(out.Reservations[0].Instances) != 1 {
		return "", ErrBinding
	}
	instance := out.Reservations[0].Instances[0]
	if aws.ToString(instance.InstanceId) != b.InstanceID || string(instance.InstanceType) != b.Profile.InstanceType || instance.State == nil {
		return "", ErrBinding
	}
	if b.Managed && (aws.ToString(out.Reservations[0].OwnerId) != b.Account || !owned(instance, b.VMID)) {
		return "", ErrBinding
	}
	for _, tag := range instance.Tags {
		if aws.ToString(tag.Key) == "CloudResourceVM" && aws.ToString(tag.Value) == b.VMID {
			return string(instance.State.Name), nil
		}
	}
	return "", ErrBinding
}

// SetPower rechecks the ID, tag and source state immediately before a single
// attempt. A later DescribeInstances call confirms completion.
func (c *Client) SetPower(ctx context.Context, b vm.Binding, target string) error {
	state, err := c.Observe(ctx, b)
	if err != nil {
		return err
	}
	once := func(o *ec2.Options) { o.RetryMaxAttempts = 1 }
	switch target {
	case vm.StatusRunning:
		if state == "stopped" {
			if err := c.CheckSpending(ctx, b.Account, b.Profile); err != nil {
				return err
			}
			_, err = c.power.StartInstances(ctx, &ec2.StartInstancesInput{InstanceIds: []string{b.InstanceID}}, once)
		}
	case vm.StatusTerminated:
		if !b.Managed {
			return ErrBinding
		}
		if state == "pending" || state == "stopping" || state == "running" || state == "stopped" {
			_, err = c.compute.TerminateInstances(ctx, &ec2.TerminateInstancesInput{
				InstanceIds: []string{b.InstanceID},
			}, once)
		}
	case vm.StatusStopped:
		if state == "running" {
			_, err = c.power.StopInstances(ctx, &ec2.StopInstancesInput{InstanceIds: []string{b.InstanceID}}, once)
		}
	default:
		return errors.New("unsupported power target")
	}
	return err
}
