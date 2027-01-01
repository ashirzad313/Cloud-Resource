// Package aws accesses cloud resources through the AWS SDK for Go v2.
package aws

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"slices"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	"github.com/aws/aws-sdk-go-v2/service/freetier"
	"github.com/aws/aws-sdk-go-v2/service/sts"
)

type Client struct {
	compute   *ec2.Client
	identity  *sts.Client
	billing   *freetier.Client
	region    string
	subnets   ec2.DescribeSubnetsAPIClient
	instances ec2.DescribeInstancesAPIClient
	power     powerAPI
}

func NewClient(cfg aws.Config) *Client {
	api := ec2.NewFromConfig(cfg)
	return &Client{identity: sts.NewFromConfig(cfg), billing: freetier.NewFromConfig(cfg), compute: api, region: cfg.Region, subnets: api, instances: api, power: api}
}

// NewClientFromEnv uses the explicit profile and region selected for the local CLI.
func NewClientFromEnv(ctx context.Context) (*Client, error) {
	profile, region := os.Getenv("AWS_PROFILE"), os.Getenv("AWS_REGION")
	if profile == "" || region == "" {
		return nil, errors.New("set AWS_PROFILE and AWS_REGION before querying EC2")
	}
	cfg, err := config.LoadDefaultConfig(ctx,
		config.WithSharedConfigProfile(profile),
		config.WithRegion(region),
	)
	if err != nil {
		return nil, fmt.Errorf("load AWS profile %q in %s: %w", profile, region, err)
	}
	return NewClient(cfg), nil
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
	pages := ec2.NewDescribeSubnetsPaginator(c.subnets, &ec2.DescribeSubnetsInput{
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
