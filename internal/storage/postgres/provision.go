package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/ashirzad313/Cloud-Resource/internal/vm"
	"github.com/jackc/pgx/v5"
)

// A replay returns the original resource, even after termination. Never reopen it.
func (r *VMRepository) Provision(ctx context.Context, owner, key, name string) (vm.VirtualMachine, error) {
	v, err := scanVM(r.pool.QueryRow(ctx, `
		INSERT INTO virtual_machines AS v (owner_id,ec2_request_key,name,cpu_cores,memory_mb,region,status)
		VALUES ($1::text::uuid,$2::text::uuid,$3,2,1024,'eu-north-1','provisioning')
		ON CONFLICT (owner_id,ec2_request_key) DO UPDATE SET name = v.name
		WHERE v.name = excluded.name
		RETURNING `+vmColumns, owner, key, name))
	if errors.Is(err, pgx.ErrNoRows) {
		return vm.VirtualMachine{}, fmt.Errorf("%w: key already used for a different request", vm.ErrConflict)
	}
	return v, err
}

// Termination supersedes pending power requests. Cleanup must work even if
// the previous worker's lease expired. Imported instances are never eligible.
func (r *VMRepository) Terminate(ctx context.Context, owner, id string) (vm.VirtualMachine, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return vm.VirtualMachine{}, err
	}
	defer tx.Rollback(ctx)
	v, err := scanVM(tx.QueryRow(ctx, "SELECT "+vmColumns+`
		FROM virtual_machines WHERE owner_id=$1::text::uuid AND id=$2::text::uuid FOR UPDATE`, owner, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return vm.VirtualMachine{}, vm.ErrNotFound
	}
	if err != nil {
		return vm.VirtualMachine{}, err
	}
	if !v.EC2Managed || v.EC2InstanceID == nil {
		return vm.VirtualMachine{}, fmt.Errorf("%w: requires a confirmed platform launch", vm.ErrConflict)
	}
	if v.Status == vm.StatusTerminated || v.Status == vm.StatusTerminating {
		return v, nil
	}
	previous := v.Status
	v, err = scanVM(tx.QueryRow(ctx, `
		UPDATE virtual_machines SET status='terminating', ec2_target='terminated',
			updated_at=clock_timestamp(), ec2_attempts=0, ec2_attempted_at=NULL, ec2_issue=NULL
		WHERE id=$1::text::uuid RETURNING `+vmColumns, id))
	if err != nil {
		return vm.VirtualMachine{}, err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO vm_events(vm_id, from_status, to_status, created_at, source)
		VALUES ($1::text::uuid,$2,'terminating',$3,'terminate')`, id, previous, v.UpdatedAt)
	if err != nil {
		return vm.VirtualMachine{}, err
	}
	return v, tx.Commit(ctx)
}

// ClaimLaunch runs once per operator-approved VM. A unique partial index limits
// this database to one unresolved launch. A lost response requires discovery.
func ClaimLaunch(ctx context.Context, conn *pgx.Conn, v vm.VirtualMachine, account string) error {
	tag, err := conn.Exec(ctx, `
		UPDATE virtual_machines SET ec2_launch_at=clock_timestamp(),ec2_account=$3,ec2_cleanup_pending=true
		WHERE id=$1::text::uuid AND owner_id=$2::text::uuid AND ec2_request_key IS NOT NULL
		  AND status='provisioning' AND ec2_launch_at IS NULL
		  AND created_at > clock_timestamp()-interval '5 minutes'`, v.ID, v.OwnerID, account)
	if err != nil || tag.RowsAffected() != 1 {
		return errors.New("launch blocked: check for an existing lab, expired request or database error")
	}
	return nil
}

// Only use this for a definitive provider rejection, never a transport timeout.
func RejectLaunch(ctx context.Context, conn *pgx.Conn, id string) error {
	_, err := conn.Exec(ctx, `
		WITH rejected AS (
			UPDATE virtual_machines SET status='error', ec2_launch_at=NULL, ec2_account=NULL, ec2_cleanup_pending=false,
				updated_at=clock_timestamp()
			WHERE id=$1::text::uuid AND status='provisioning' AND ec2_launch_at IS NOT NULL
			RETURNING id, updated_at
		)
		INSERT INTO vm_events(vm_id,from_status,to_status,created_at,source)
		SELECT id,'provisioning','error',updated_at,'ec2' FROM rejected`, id)
	return err
}

func CheckLaunch(ctx context.Context, conn *pgx.Conn, v vm.VirtualMachine, account string) error {
	var ok bool
	err := conn.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM virtual_machines
		WHERE id=$1::text::uuid AND owner_id=$2::text::uuid AND ec2_request_key IS NOT NULL
		  AND ec2_account=$3 AND ec2_launch_at IS NOT NULL)`, v.ID, v.OwnerID, account).Scan(&ok)
	if err != nil || !ok {
		return errors.New("no launch for this owner and AWS account")
	}
	return nil
}
