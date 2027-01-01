package vm

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"
)

const EC2Region = "eu-north-1"

var instanceIDPattern = regexp.MustCompile(`^i-([0-9a-f]{8}|[0-9a-f]{17})$`)

// A trusted operator selects the pair. Neither ID comes from a user's power request.
type Binding struct {
	VMID           string
	InstanceID     string
	Region         string
	Managed        bool
	Profile        Profile
	Account        string
	Lease          string
	SimulatedState string
}

func (b Binding) Validate() error {
	if !uuidPattern.MatchString(b.VMID) || b.VMID != strings.ToLower(b.VMID) ||
		!instanceIDPattern.MatchString(b.InstanceID) || b.Region != EC2Region {
		return errors.New("expected a lowercase VM UUID, an EC2 instance ID and the Stockholm region")
	}
	return nil
}

// LifecyclePlan is computed under the row lock. Only a committed plan can cause a write to AWS.
type LifecyclePlan struct {
	Status   string
	Target   string
	Dispatch bool
	Issue    string
}

func PlanLifecycle(state, target string, age, sinceAttempt time.Duration, attempts int, control bool) (LifecyclePlan, error) {
	var observed string
	switch state {
	case "pending":
		observed = StatusStarting
	case "running", "stopping", "stopped", "terminated":
		observed = state
	case "shutting-down":
		observed = StatusTerminating
	default:
		return LifecyclePlan{}, errors.New("unrecognized EC2 state")
	}

	if target == "" || target == observed {
		return LifecyclePlan{Status: observed}, nil
	}
	if target == StatusTerminated {
		// Cleanup survives an outage. Keep observing after AWS starts shutting down.
		return LifecyclePlan{
			Status: StatusTerminating, Target: target,
			Dispatch: control && observed != StatusTerminating &&
				(attempts == 0 || sinceAttempt >= 30*time.Second),
		}, nil
	}
	if observed == StatusTerminated || observed == StatusTerminating {
		return LifecyclePlan{Status: observed, Issue: "instance_terminating"}, nil
	}
	// Avoid replaying an old request after a prolonged outage. The observed
	// state is authoritative even when a request timed out.
	if age >= 5*time.Minute {
		return LifecyclePlan{Status: observed, Issue: "request_expired"}, nil
	}

	plan := LifecyclePlan{Target: target}
	switch target {
	case StatusRunning:
		plan.Status = StatusStarting
	case StatusStopped:
		plan.Status = StatusStopping
	default:
		return LifecyclePlan{}, errors.New("invalid EC2 power target")
	}

	// A transition already in progress needs another read, never a second write.
	stable := observed == StatusRunning || observed == StatusStopped
	plan.Dispatch = control && stable && attempts < 3 &&
		(attempts == 0 || sinceAttempt >= 30*time.Second)
	return plan, nil
}

type PowerProvider interface {
	Observe(context.Context, Binding) (string, error)
	SetPower(context.Context, Binding, string) error
}

type ObservationStore interface {
	Binding() Binding
	Record(context.Context, string, bool) (LifecyclePlan, error)
}

// EC2Worker reads first on every pass, including after an interrupted request.
// Network calls are outside the PostgreSQL transaction.
type EC2Worker struct {
	Provider PowerProvider
	Store    ObservationStore
	Control  bool
}

func (w EC2Worker) Sync(ctx context.Context) (LifecyclePlan, error) {
	binding := w.Store.Binding()
	state, err := w.Provider.Observe(ctx, binding)
	if err != nil {
		return LifecyclePlan{}, err
	}
	plan, err := w.Store.Record(ctx, state, w.Control)
	if err != nil {
		return LifecyclePlan{}, err
	}
	if w.Control && plan.Dispatch {
		return plan, w.Provider.SetPower(ctx, binding, plan.Target)
	}
	return plan, nil
}
