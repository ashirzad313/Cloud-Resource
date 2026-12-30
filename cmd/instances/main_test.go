package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/ashirzad313/Cloud-Resource/internal/provider/aws"
)

func TestPrintInstances(t *testing.T) {
	var out bytes.Buffer
	if err := printInstances(&out, "lab", nil); err != nil {
		t.Fatal(err)
	}
	if out.String() != "No EC2 instances found with Name=\"lab\".\n" {
		t.Fatalf("unexpected empty result: %q", out.String())
	}

	out.Reset()
	rows := []aws.Instance{
		{ID: "i-a", State: "running", Type: "t3.micro", AvailabilityZone: "eu-north-1a", SubnetID: "subnet-a"},
		{ID: "i-b", State: "terminated"},
	}
	if err := printInstances(&out, "lab", rows); err != nil {
		t.Fatal(err)
	}
	got := strings.Join(strings.Fields(out.String()), " ")
	want := "INSTANCE ID STATE TYPE ZONE SUBNET ID i-a running t3.micro eu-north-1a subnet-a i-b terminated - - -"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
