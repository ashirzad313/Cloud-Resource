package aws

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	"github.com/aws/aws-sdk-go-v2/service/ec2/types"
)

type instanceQuery func(*ec2.DescribeInstancesInput) (*ec2.DescribeInstancesOutput, error)

func (q instanceQuery) DescribeInstances(_ context.Context, in *ec2.DescribeInstancesInput, _ ...func(*ec2.Options)) (*ec2.DescribeInstancesOutput, error) {
	return q(in)
}

func TestListInstancesByName(t *testing.T) {
	const name = "cloud-resource-lab-01"
	query := instanceQuery(func(in *ec2.DescribeInstancesInput) (*ec2.DescribeInstancesOutput, error) {
		if len(in.Filters) != 1 || aws.ToString(in.Filters[0].Name) != "tag:Name" ||
			!slices.Equal(in.Filters[0].Values, []string{name}) {
			t.Fatalf("unexpected EC2 filters: %+v", in.Filters)
		}
		switch aws.ToString(in.NextToken) {
		case "":
			return &ec2.DescribeInstancesOutput{
				Reservations: []types.Reservation{
					{Instances: []types.Instance{
						{InstanceId: aws.String("i-c")},
						{
							InstanceId:   aws.String("i-a"),
							InstanceType: types.InstanceTypeT3Micro,
							State:        &types.InstanceState{Name: types.InstanceStateNameRunning},
							Placement:    &types.Placement{AvailabilityZone: aws.String("eu-north-1a")},
							SubnetId:     aws.String("subnet-a"),
						},
					}},
					{Instances: []types.Instance{{InstanceId: aws.String("i-d")}}},
				},
				NextToken: aws.String("next"),
			}, nil
		case "next":
			return &ec2.DescribeInstancesOutput{
				Reservations: []types.Reservation{{Instances: []types.Instance{{
					InstanceId: aws.String("i-b"),
					State:      &types.InstanceState{Name: types.InstanceStateNameTerminated},
				}}}},
			}, nil
		default:
			return nil, errors.New("unexpected pagination token")
		}
	})
	client := &Client{instances: query}
	got, err := client.ListInstancesByName(t.Context(), name)
	if err != nil {
		t.Fatal(err)
	}
	want := []Instance{
		{ID: "i-a", State: "running", Type: "t3.micro", AvailabilityZone: "eu-north-1a", SubnetID: "subnet-a"},
		{ID: "i-b", State: "terminated"},
		{ID: "i-c", State: "unknown"},
		{ID: "i-d", State: "unknown"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestListInstancesRejectsBroadFilters(t *testing.T) {
	client := &Client{}
	for _, name := range []string{"", " ", "*", "lab-?", "lab\\*"} {
		if _, err := client.ListInstancesByName(t.Context(), name); err == nil {
			t.Errorf("expected invalid filter error for %q", name)
		}
	}
}

func TestListInstancesEmptyAndFailedReads(t *testing.T) {
	client := &Client{instances: instanceQuery(func(*ec2.DescribeInstancesInput) (*ec2.DescribeInstancesOutput, error) {
		return &ec2.DescribeInstancesOutput{}, nil
	})}
	if rows, err := client.ListInstancesByName(t.Context(), "lab"); err != nil || len(rows) != 0 {
		t.Fatalf("expected no matches, got %v, %v", rows, err)
	}

	denied := errors.New("access denied")
	client.instances = instanceQuery(func(in *ec2.DescribeInstancesInput) (*ec2.DescribeInstancesOutput, error) {
		if in.NextToken != nil {
			return nil, denied
		}
		return &ec2.DescribeInstancesOutput{
			Reservations: []types.Reservation{{Instances: []types.Instance{{InstanceId: aws.String("i-a")}}}},
			NextToken:    aws.String("next"),
		}, nil
	})
	if rows, err := client.ListInstancesByName(t.Context(), "lab"); !errors.Is(err, denied) || rows != nil {
		t.Fatalf("expected failure without partial results, got %v, %v", rows, err)
	}
}
