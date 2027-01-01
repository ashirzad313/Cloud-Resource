package postgres

import (
	"context"

	"github.com/ashirzad313/Cloud-Resource/internal/vm"
)

// A simulated dispatch changes only provider state. Never write the VM's
// reported status here. The next observation confirms completion.
func (r *VMRepository) SetSimulatedPower(ctx context.Context, b vm.Binding, target string) error {
	tag, err := r.pool.Exec(ctx, `UPDATE provisioning_operations j SET simulated_state=$3
		 FROM virtual_machines v WHERE j.vm_id=$1::text::uuid AND j.vm_id=v.id AND v.provider='simulated'
		 AND lease_id=$2::text::uuid AND lease_until>clock_timestamp()
		 AND ((v.status='starting' AND $3='running') OR (v.status='stopping' AND $3='stopped')
		 OR (v.status='terminating' AND $3='terminated'))`, b.VMID, b.Lease, target)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return vm.ErrConflict
	}
	return nil
}

func (r *VMRepository) recordSimulation(ctx context.Context, o vm.Operation, state string) (vm.LifecyclePlan, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return vm.LifecyclePlan{}, err
	}
	defer tx.Rollback(ctx)
	if err = fence(ctx, tx, o); err != nil {
		return vm.LifecyclePlan{}, err
	}
	var current string
	err = tx.QueryRow(ctx, `SELECT status FROM virtual_machines
		 WHERE id=$1::text::uuid AND provider='simulated' FOR UPDATE`, o.ID).Scan(&current)
	if err != nil {
		return vm.LifecyclePlan{}, err
	}
	var target string
	switch current {
	case vm.StatusStarting:
		target = vm.StatusRunning
	case vm.StatusStopping:
		target = vm.StatusStopped
	case vm.StatusTerminating:
		target = vm.StatusTerminated
	}
	plan, err := vm.PlanLifecycle(state, target, 0, 0, 0, true)
	if err != nil {
		return vm.LifecyclePlan{}, err
	}
	if plan.Status != current {
		_, err = tx.Exec(ctx, `WITH changed AS (
			 UPDATE virtual_machines SET status=$2,updated_at=clock_timestamp()
			 WHERE id=$1::text::uuid RETURNING id,updated_at)
			 INSERT INTO vm_events(vm_id,from_status,to_status,created_at,source)
			 SELECT id,$3::text,$2,updated_at,CASE WHEN $3::text='provisioning' THEN 'provision' END FROM changed`, o.ID, plan.Status, current)
		if err != nil {
			return vm.LifecyclePlan{}, err
		}
	}
	return plan, tx.Commit(ctx)
}
