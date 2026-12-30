// Command subnets lists the EC2 subnets visible to a local AWS profile.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"strconv"
	"text/tabwriter"
	"time"

	"github.com/ashirzad313/Cloud-Resource/internal/provider/aws"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	client, err := aws.NewClientFromEnv(ctx)
	if err != nil {
		return err
	}
	subnets, err := client.ListSubnets(ctx)
	if err != nil {
		return err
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
