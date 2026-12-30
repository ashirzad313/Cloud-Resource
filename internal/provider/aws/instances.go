package aws

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	"github.com/aws/aws-sdk-go-v2/service/ec2/types"
)

type Instance struct {
	ID               string
	State            string
	Type             string
	AvailabilityZone string
	SubnetID         string
}

// ListInstancesByName returns every match. Multiple instances can share a Name tag.
func (c *Client) ListInstancesByName(ctx context.Context, name string) ([]Instance, error) {
	if strings.TrimSpace(name) == "" || strings.ContainsAny(name, `*?\`) {
		return nil, errors.New("provide an exact EC2 Name tag without wildcards or backslashes")
	}

	pages := ec2.NewDescribeInstancesPaginator(c.instances, &ec2.DescribeInstancesInput{
		Filters:    []types.Filter{{Name: aws.String("tag:Name"), Values: []string{name}}},
		MaxResults: aws.Int32(100),
	})

	var instances []Instance
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return nil, fmt.Errorf("describe EC2 instances: %w", err)
		}
		// Each reservation groups the instances launched by one request.
		for _, reservation := range page.Reservations {
			for _, vm := range reservation.Instances {
				instances = append(instances, instanceFromEC2(vm))
			}
		}
	}

	slices.SortFunc(instances, func(a, b Instance) int {
		return cmp.Compare(a.ID, b.ID)
	})
	return instances, nil
}

func instanceFromEC2(vm types.Instance) Instance {
	instance := Instance{
		ID:       aws.ToString(vm.InstanceId),
		State:    "unknown",
		Type:     string(vm.InstanceType),
		SubnetID: aws.ToString(vm.SubnetId),
	}
	if vm.State != nil && vm.State.Name != "" {
		instance.State = string(vm.State.Name)
	}
	if vm.Placement != nil {
		instance.AvailabilityZone = aws.ToString(vm.Placement.AvailabilityZone)
	}
	return instance
}
