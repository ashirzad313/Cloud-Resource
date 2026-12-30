// Command instances inspects EC2 instances matching a Name tag.
package main

import (
	"cmp"
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"text/tabwriter"
	"time"

	"github.com/ashirzad313/Cloud-Resource/internal/provider/aws"
)

func main() {
	name := flag.String("name", "", "exact EC2 Name tag (required)")
	flag.Parse()
	if *name == "" || flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	if err := run(*name); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(name string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	client, err := aws.NewClientFromEnv(ctx)
	if err != nil {
		return err
	}
	instances, err := client.ListInstancesByName(ctx, name)
	if err != nil {
		return err
	}
	return printInstances(os.Stdout, name, instances)
}

func printInstances(out io.Writer, name string, instances []aws.Instance) error {
	if len(instances) == 0 {
		_, err := fmt.Fprintf(out, "No EC2 instances found with Name=%q.\n", name)
		return err
	}

	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "INSTANCE ID\tSTATE\tTYPE\tZONE\tSUBNET ID")
	for _, vm := range instances {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", vm.ID, vm.State,
			cmp.Or(vm.Type, "-"), cmp.Or(vm.AvailabilityZone, "-"), cmp.Or(vm.SubnetID, "-"))
	}
	return w.Flush()
}
