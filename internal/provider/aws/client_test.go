package aws

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	"github.com/aws/aws-sdk-go-v2/service/ec2/types"
)

type describeFunc func(context.Context, *ec2.DescribeSubnetsInput) (*ec2.DescribeSubnetsOutput, error)

func (f describeFunc) DescribeSubnets(ctx context.Context, in *ec2.DescribeSubnetsInput, _ ...func(*ec2.Options)) (*ec2.DescribeSubnetsOutput, error) {
	return f(ctx, in)
}

func TestListSubnetsPaginatesAndSorts(t *testing.T) {
	client := &Client{subnets: describeFunc(func(_ context.Context, in *ec2.DescribeSubnetsInput) (*ec2.DescribeSubnetsOutput, error) {
		switch aws.ToString(in.NextToken) {
		case "":
			return &ec2.DescribeSubnetsOutput{
				Subnets: []types.Subnet{{
					SubnetId:                aws.String("subnet-b"),
					AvailabilityZone:        aws.String("eu-north-1b"),
					AvailableIpAddressCount: aws.Int32(0),
				}},
				NextToken: aws.String("next"),
			}, nil
		case "next":
			return &ec2.DescribeSubnetsOutput{Subnets: []types.Subnet{
				{SubnetId: aws.String("subnet-z"), AvailabilityZone: aws.String("eu-north-1a")},
				{
					SubnetId:                aws.String("subnet-a"),
					VpcId:                   aws.String("vpc-test"),
					AvailabilityZone:        aws.String("eu-north-1a"),
					CidrBlock:               aws.String("10.0.0.0/24"),
					AvailableIpAddressCount: aws.Int32(251),
				},
			}}, nil
		default:
			return nil, errors.New("unexpected pagination token")
		}
	})}

	got, err := client.ListSubnets(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	want := []Subnet{
		{ID: "subnet-a", VPCID: "vpc-test", AvailabilityZone: "eu-north-1a", IPv4CIDR: "10.0.0.0/24", AvailableIPv4: aws.Int32(251)},
		{ID: "subnet-z", AvailabilityZone: "eu-north-1a"},
		{ID: "subnet-b", AvailabilityZone: "eu-north-1b", AvailableIPv4: aws.Int32(0)},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestListSubnetsDiscardsPartialResults(t *testing.T) {
	denied := errors.New("access denied")
	client := &Client{subnets: describeFunc(func(_ context.Context, in *ec2.DescribeSubnetsInput) (*ec2.DescribeSubnetsOutput, error) {
		if in.NextToken != nil {
			return nil, denied
		}
		return &ec2.DescribeSubnetsOutput{
			Subnets:   []types.Subnet{{SubnetId: aws.String("subnet-a")}},
			NextToken: aws.String("next"),
		}, nil
	})}

	got, err := client.ListSubnets(t.Context())
	if !errors.Is(err, denied) || got != nil {
		t.Fatalf("expected wrapped denial and no results, got %v, %v", got, err)
	}
}
