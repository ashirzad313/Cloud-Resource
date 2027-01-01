package vm

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"
)

// Operation is a short-lived claim on a durable job. Sent is deliberately
// irreversible: after committing it, even a crash before the network call
// must lead to discovery, never a new launch.
type Operation struct {
	ID, Lease, Phase, Account, Instance, Status string
	Provider, SimulatedState                    string
	Profile                                     Profile
	PermitValid                                 bool
	Failures                                    int
	Resolved                                    json.RawMessage
}

func (o Operation) Binding() Binding {
	return Binding{
		VMID: o.ID, Region: o.Profile.Region, InstanceID: o.Instance, Managed: true,
		Profile: o.Profile, Account: o.Account, Lease: o.Lease, SimulatedState: o.SimulatedState,
	}
}

type Provisioner interface {
	Name() string
	PowerProvider
	Prepare(context.Context, Operation) (json.RawMessage, error)
	Launch(context.Context, Operation) (string, error)
	Discover(context.Context, Operation) (string, error)
	VerifyCleanup(context.Context, Operation) error
}

type Operations interface {
	Claim(context.Context, string, string) (*Operation, error)
	Reserve(context.Context, Operation) error
	RecordObservation(context.Context, Operation, string) (LifecyclePlan, error)
	Release(context.Context, Operation, string, string) error
}

var ErrRejected = errors.New("definite provider rejection")

type Executor struct {
	Store    Operations
	Provider Provisioner
	Account  string
}

// Step performs at most one bounded pass. Store calls never hold a
// transaction over provider I/O. Failed storage writes leave the lease to expire.
func (w Executor) Step(ctx context.Context) error {
	op, err := w.Store.Claim(ctx, w.Provider.Name(), w.Account)
	if err != nil || op == nil {
		return err
	}
	run, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	phase, issue, err := w.process(run, op)
	if err != nil {
		return err
	}
	if err := w.Store.Release(ctx, *op, phase, issue); err != nil {
		return err
	}
	if issue != "" {
		slog.Warn("provisioning needs attention", "vm_id", op.ID, "issue", issue, "phase", phase)
	} else if phase != op.Phase {
		slog.Info("operation advanced", "vm_id", op.ID, "phase", phase)
	}
	return nil
}

func (w Executor) process(ctx context.Context, o *Operation) (string, string, error) {
	var err error
	if o.Phase == "queued" {
		if !o.PermitValid {
			return "failed", "authorization_expired", nil
		}
		o.Resolved, err = w.Provider.Prepare(ctx, *o)
		if err != nil {
			if o.Failures >= 4 {
				return "failed", "preflight_failed", nil
			}
			return "queued", "preflight_failed", nil
		}
		if err = w.Store.Reserve(ctx, *o); err != nil {
			if errors.Is(err, ErrForbidden) {
				return "failed", "authorization_expired", nil
			}
			return "", "", err
		}
		o.Phase = "sent"
		o.Instance, err = w.Provider.Launch(ctx, *o)
		if errors.Is(err, ErrRejected) {
			return "failed", "launch_rejected", nil
		}
		if err != nil || o.Instance == "" {
			return "sent", "launch_uncertain", nil
		}
	} else if o.Instance == "" {
		o.Instance, err = w.Provider.Discover(ctx, *o)
		if err != nil || o.Instance == "" {
			if o.Failures >= 5 {
				return "sent", "operator_review_required", nil
			}
			return "sent", "launch_uncertain", nil
		}
	}
	// Once termination is durably observed, the instance may disappear from
	// DescribeInstances before a restarted worker verifies its volumes.
	if o.Status != StatusTerminated {
		state, err := w.Provider.Observe(ctx, o.Binding())
		if err != nil {
			return o.Phase, "observation_failed", nil
		}
		plan, err := w.Store.RecordObservation(ctx, *o, state)
		if err != nil {
			return "", "", err
		}
		if plan.Dispatch {
			if err := w.Provider.SetPower(ctx, o.Binding(), plan.Target); err != nil {
				return "monitor", "power_blocked", nil
			}
		}
		if plan.Status != StatusTerminated {
			return "monitor", "", nil
		}
	}
	if err := w.Provider.VerifyCleanup(ctx, *o); err != nil {
		return "monitor", "cleanup_pending", nil
	}
	return "done", "", nil
}
