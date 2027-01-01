// Package simulated keeps the provider's actual power state separate from
// customer intent. A write is confirmed only by a subsequent observation.
package simulated

import (
	"context"
	"encoding/json"

	"github.com/ashirzad313/Cloud-Resource/internal/vm"
)

type State interface {
	SetSimulatedPower(context.Context, vm.Binding, string) error
}

type Provider struct{ State State }

func (Provider) Name() string { return vm.Simulated }
func (Provider) Prepare(_ context.Context, o vm.Operation) (json.RawMessage, error) {
	return json.Marshal(o.Profile)
}
func (Provider) Launch(_ context.Context, o vm.Operation) (string, error) { return "sim-" + o.ID, nil }
func (Provider) Discover(_ context.Context, o vm.Operation) (string, error) {
	return "sim-" + o.ID, nil
}
func (Provider) Observe(_ context.Context, b vm.Binding) (string, error) {
	if b.InstanceID != "sim-"+b.VMID {
		return "", vm.ErrConflict
	}
	if b.SimulatedState == "" {
		return vm.StatusRunning, nil
	}
	return b.SimulatedState, nil
}
func (p Provider) SetPower(ctx context.Context, b vm.Binding, target string) error {
	return p.State.SetSimulatedPower(ctx, b, target)
}
func (Provider) VerifyCleanup(context.Context, vm.Operation) error { return nil }
