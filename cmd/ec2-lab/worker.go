package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/ashirzad313/Cloud-Resource/internal/storage/postgres"
	"github.com/ashirzad313/Cloud-Resource/internal/vm"
)

func (s *session) attach(ctx context.Context, instance string) error {
	b := vm.Binding{VMID: s.machine.ID, InstanceID: instance, Region: vm.EC2Region, Managed: true}
	store, err := postgres.LockEC2(ctx, s.conn, b)
	if err != nil {
		return errors.New("cannot acquire exclusive VM lock")
	}
	s.worker = vm.EC2Worker{Store: store, Provider: s.cloud}
	return nil
}

// An independent observation must bind the instance before a termination
// request can be accepted. In recovery mode, never replay a pending start.
func (s *session) exercise(ctx context.Context, instance string) error {
	if err := s.attach(ctx, instance); err != nil {
		return err
	}
	s.worker.Control = true
	if err := s.wait(ctx, vm.StatusRunning); err != nil {
		return err
	}
	path := "/vms/" + s.machine.ID
	if err := s.api.request(ctx, path+"/stop", "", struct{}{}, &s.machine); err != nil {
		return err
	}
	if err := s.wait(ctx, vm.StatusStopped); err != nil {
		return err
	}
	if err := checkPlan(ctx); err != nil {
		return err
	}
	if err := s.api.request(ctx, path+"/start", "", struct{}{}, &s.machine); err != nil {
		return err
	}
	return s.wait(ctx, vm.StatusRunning)
}

func poll(ctx context.Context, f func(context.Context) error) error {
	var last error
	for ctx.Err() == nil {
		step, cancel := context.WithTimeout(ctx, 15*time.Second)
		last = f(step)
		cancel()
		if last == nil {
			return nil
		}
		select {
		case <-ctx.Done():
		case <-time.After(5 * time.Second):
		}
	}
	if last != nil {
		return fmt.Errorf("deadline or interrupt: %w", last)
	}
	return ctx.Err()
}

func (s *session) wait(ctx context.Context, wanted string) error {
	var previous string
	return poll(ctx, func(step context.Context) error {
		plan, err := s.worker.Sync(step)
		if err != nil {
			return fmt.Errorf("sync: %s", reason(err))
		}
		if err := s.api.request(step, "/vms/"+s.machine.ID, "", nil, &s.machine); err != nil {
			return err
		}
		if s.machine.Status != previous {
			fmt.Println("GET /vms/{id}", s.machine.Status)
			previous = s.machine.Status
		}
		if wanted == "" || (s.machine.Status == wanted && plan.Status == wanted) {
			return nil
		}
		return fmt.Errorf("waiting for %s, last status %s", wanted, s.machine.Status)
	})
}

func (s *session) cleanup() error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	id := s.machine.ID
	fmt.Println("Checking cleanup for", id)
	if s.machine.Status != vm.StatusTerminated {
		if s.worker.Store == nil {
			var instance string
			if s.machine.EC2InstanceID != nil {
				instance = *s.machine.EC2InstanceID
			} else {
				err := poll(ctx, func(step context.Context) error {
					found, err := s.cloud.Discover(step, id)
					if err != nil || found == "" {
						return errors.New("launch not confirmed; inspect EC2 by CloudResourceVM tag")
					}
					instance = found
					return nil
				})
				if err != nil {
					return err
				}
			}
			if err := s.attach(ctx, instance); err != nil {
				return err
			}
		}
		s.worker.Control = false
		if err := s.wait(ctx, ""); err != nil {
			return err
		}
		if s.machine.Status != vm.StatusTerminated {
			if err := s.api.request(ctx, "/vms/"+id+"/terminate", "", map[string]string{"confirm": id}, &s.machine); err != nil {
				return err
			}
			s.worker.Control = true
			if err := s.wait(ctx, vm.StatusTerminated); err != nil {
				return err
			}
		}
	}
	if err := poll(ctx, func(step context.Context) error {
		if s.cloud.CheckVolumes(step, id) != nil {
			return errors.New("could not verify removal of tagged EBS volumes")
		}
		return nil
	}); err != nil {
		return err
	}
	if err := postgres.FinishLab(ctx, s.conn, s.machine, s.account); err != nil {
		return err
	}
	fmt.Println("Confirmed terminated. No tagged EBS volumes visible.")
	return s.api.events(ctx, id)
}
