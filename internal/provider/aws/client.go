// Package aws reads cloud resources through the AWS SDK for Go v2.
package aws

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
)

type Client struct {
	ec2 ec2.DescribeSubnetsAPIClient
}

func NewClient(cfg aws.Config) *Client {
	return &Client{ec2: ec2.NewFromConfig(cfg)}
}

type Subnet struct {
	ID               string
	VPCID            string
	AvailabilityZone string
	IPv4CIDR         string
	AvailableIPv4    *int32 // A missing count is different from zero free addresses.
}

// ListSubnets returns all visible subnets in the client's region, ordered by zone and ID.
func (c *Client) ListSubnets(ctx context.Context) ([]Subnet, error) {
	pages := ec2.NewDescribeSubnetsPaginator(c.ec2, &ec2.DescribeSubnetsInput{
		MaxResults: aws.Int32(100),
	})

	var subnets []Subnet
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return nil, fmt.Errorf("describe EC2 subnets: %w", err)
		}
		for _, s := range page.Subnets {
			subnets = append(subnets, Subnet{
				ID:               aws.ToString(s.SubnetId),
				VPCID:            aws.ToString(s.VpcId),
				AvailabilityZone: aws.ToString(s.AvailabilityZone),
				IPv4CIDR:         aws.ToString(s.CidrBlock),
				AvailableIPv4:    s.AvailableIpAddressCount,
			})
		}
	}

	slices.SortFunc(subnets, func(a, b Subnet) int {
		return cmp.Or(cmp.Compare(a.AvailabilityZone, b.AvailabilityZone), cmp.Compare(a.ID, b.ID))
	})
	return subnets, nil
}
