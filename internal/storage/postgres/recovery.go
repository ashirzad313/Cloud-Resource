package postgres

import (
	"context"
	"errors"

	"github.com/ashirzad313/Cloud-Resource/internal/vm"
	"github.com/jackc/pgx/v5"
)

// A lab owns its dedicated session from before RunInstances through the
// final volume check. The two-integer key is separate from per-VM locks.
func LockLab(ctx context.Context, conn *pgx.Conn) error {
	var ok bool
	if err := conn.QueryRow(ctx, "SELECT pg_try_advisory_lock(74632001, 15)").Scan(&ok); err != nil {
		return errors.New("cannot establish lab session")
	}
	if !ok {
		return vm.ErrConflict
	}
	return nil
}

// An accepted API row without an operator-approved launch is never eligible.
func PendingLab(ctx context.Context, conn *pgx.Conn, owner, account string) (string, error) {
	var id string
	err := conn.QueryRow(ctx, `
		SELECT id::text FROM virtual_machines
		WHERE owner_id=$1::text::uuid AND ec2_account=$2 AND ec2_cleanup_pending
		  AND ec2_request_key IS NOT NULL AND ec2_launch_at IS NOT NULL`, owner, account).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", errors.New("cannot read lab recovery status; check the current database migration")
	}
	return id, nil
}

// Release is idempotent and fenced by owner, account, VM, instance and state.
// The caller must have just confirmed that no tagged EBS volumes remain.
func FinishLab(ctx context.Context, conn *pgx.Conn, v vm.VirtualMachine, account string) error {
	if v.EC2InstanceID == nil || !v.EC2Managed || v.Status != vm.StatusTerminated {
		return vm.ErrConflict
	}
	tag, err := conn.Exec(ctx, `
		UPDATE virtual_machines SET ec2_cleanup_pending=false
		WHERE id=$1::text::uuid AND owner_id=$2::text::uuid AND ec2_account=$3
		  AND status='terminated' AND ec2_state='terminated' AND ec2_instance_id=$4`,
		v.ID, v.OwnerID, account, *v.EC2InstanceID)
	if err != nil || tag.RowsAffected() != 1 {
		return errors.New("cannot record completion of lab cleanup")
	}
	return nil
}
