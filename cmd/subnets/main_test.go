package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/ashirzad313/Cloud-Resource/internal/provider/aws"
)

func TestPrintSubnets(t *testing.T) {
	var out bytes.Buffer
	if err := printSubnets(&out, nil); err != nil || out.String() != "No subnets found.\n" {
		t.Fatalf("empty result: %q, %v", out.String(), err)
	}

	out.Reset()
	rows := []aws.Subnet{
		{ID: "subnet-a", VPCID: "vpc-example", AvailabilityZone: "eu-north-1a", IPv4CIDR: "10.0.0.0/24", AvailableIPv4: new(int32)},
		{ID: "subnet-b", VPCID: "vpc-example", AvailabilityZone: "eu-north-1b"},
	}
	if err := printSubnets(&out, rows); err != nil {
		t.Fatal(err)
	}
	got := strings.Join(strings.Fields(out.String()), " ")
	want := "ZONE SUBNET ID VPC ID IPV4 CIDR FREE IPV4 " +
		"eu-north-1a subnet-a vpc-example 10.0.0.0/24 0 " +
		"eu-north-1b subnet-b vpc-example - -"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
