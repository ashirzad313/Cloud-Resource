// Command subnets lists the EC2 subnets visible to a local AWS profile.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"text/tabwriter"
	"time"

	"github.com/ashirzad313/Cloud-Resource/internal/provider/aws"
	"github.com/aws/aws-sdk-go-v2/config"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	profile, region := os.Getenv("AWS_PROFILE"), os.Getenv("AWS_REGION")
	if profile == "" || region == "" {
		return errors.New("set AWS_PROFILE and AWS_REGION before listing subnets")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	cfg, err := config.LoadDefaultConfig(ctx,
		config.WithSharedConfigProfile(profile),
		config.WithRegion(region),
	)
	if err != nil {
		return fmt.Errorf("load AWS profile %q: %w", profile, err)
	}

	subnets, err := aws.NewClient(cfg).ListSubnets(ctx)
	if err != nil {
		return fmt.Errorf("profile %q in %s: %w", profile, region, err)
	}
	return printSubnets(os.Stdout, subnets)
}

func printSubnets(out io.Writer, subnets []aws.Subnet) error {
	if len(subnets) == 0 {
		_, err := fmt.Fprintln(out, "No subnets found.")
		return err
	}

	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "ZONE\tSUBNET ID\tVPC ID\tIPV4 CIDR\tFREE IPV4")
	for _, s := range subnets {
		cidr, free := s.IPv4CIDR, "-"
		if cidr == "" {
			cidr = "-"
		}
		if s.AvailableIPv4 != nil {
			free = strconv.Itoa(int(*s.AvailableIPv4))
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", s.AvailabilityZone, s.ID, s.VPCID, cidr, free)
	}
	return w.Flush()
}
