// Command ec2-lab is an optional API-only customer. It cannot reach PostgreSQL
// or the AWS SDK. The independent worker owns recovery and expiration.
package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"regexp"
	"time"

	"github.com/ashirzad313/Cloud-Resource/internal/vm"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func run(args []string) error {
	if len(args) != 1 && len(args) != 2 {
		return errors.New("expected simulate, run, status or cleanup VM_UUID")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Minute)
	defer cancel()
	var a api
	if err := a.login(ctx, os.Stdin); err != nil {
		return err
	}
	if args[0] == "status" || args[0] == "recover" {
		for offset := 0; ; offset += vm.MaxPageLimit {
			var page vm.Page
			path := fmt.Sprintf("/vms?limit=%d&offset=%d", vm.MaxPageLimit, offset)
			if err := a.request(ctx, path, "", nil, &page); err != nil {
				return err
			}
			for _, v := range page.Items {
				fmt.Println(v.ID, v.Provider, v.Status, "cleanup pending", v.CleanupPending)
				if v.ProvisioningIssue != nil {
					fmt.Println(*v.ProvisioningIssue)
				}
				if args[0] == "recover" && v.CleanupPending && v.EC2Managed {
					if v.EC2InstanceID == nil {
						return errors.New("worker must confirm the launch identity before termination")
					}
					return cleanup(ctx, &a, v.ID)
				}
			}
			if !page.HasMore {
				return nil
			}
		}
	}
	if args[0] == "cleanup" && len(args) == 2 && regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`).MatchString(args[1]) {
		return cleanup(ctx, &a, args[1])
	}
	if len(args) != 1 || (args[0] != "run" && args[0] != "simulate") {
		return errors.New("invalid exercise")
	}
	kind := vm.Simulated
	if args[0] == "run" {
		kind = vm.AWS
	}
	var nonce [16]byte
	rand.Read(nonce[:])
	key := fmt.Sprintf("%x-%x-%x-%x-%x", nonce[:4], nonce[4:6], nonce[6:8], nonce[8:10], nonce[10:])
	var v vm.VirtualMachine
	fmt.Println("Idempotency-Key", key)
	if err := a.request(ctx, "/vms", key, map[string]string{"name": "stockholm-lab", "provider": kind}, &v); err != nil {
		return err
	}
	fmt.Println("VM", v.ID)
	path := "/vms/" + v.ID
	if err := wait(ctx, &a, v.ID, vm.StatusRunning); err != nil {
		return err
	}
	for _, step := range []struct{ action, state string }{{"stop", vm.StatusStopped}, {"start", vm.StatusRunning}} {
		if err := a.request(ctx, path+"/"+step.action, "", struct{}{}, &v); err != nil {
			return err
		}
		if err := wait(ctx, &a, v.ID, step.state); err != nil {
			return err
		}
	}
	return cleanup(ctx, &a, v.ID)
}

func cleanup(ctx context.Context, a *api, id string) error {
	var v vm.VirtualMachine
	if err := a.request(ctx, "/vms/"+id+"/terminate", "", map[string]string{"confirm": id}, &v); err != nil {
		return err
	}
	if err := wait(ctx, a, id, vm.StatusTerminated); err != nil {
		return err
	}
	return a.events(ctx, id)
}
func wait(ctx context.Context, a *api, id, want string) error {
	var previous string
	for {
		var v vm.VirtualMachine
		if err := a.request(ctx, "/vms/"+id, "", nil, &v); err != nil {
			return err
		}
		if v.Status != previous {
			fmt.Println(v.Status)
			previous = v.Status
		}
		if v.Status == vm.StatusError {
			return errors.New("provisioning failed, inspect the VM status")
		}
		if v.Status == want && (want != vm.StatusTerminated || !v.CleanupPending) {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
}
