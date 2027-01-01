package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/ashirzad313/Cloud-Resource/internal/vm"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Serialize replays before looking up a permit. A replay after expiration
// still returns the original resource and never consumes a second permit.
func (r *VMRepository) Provision(ctx context.Context, owner, key string, in vm.CreateInput, spec vm.Profile) (vm.VirtualMachine, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return vm.VirtualMachine{}, err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended(lower($1::text||$2::text),16))`, owner, key); err != nil {
		return vm.VirtualMachine{}, err
	}
	var same bool
	err = tx.QueryRow(ctx, `SELECT requested=$3::jsonb FROM virtual_machines WHERE owner_id=$1::text::uuid AND request_key=$2::text::uuid`, owner, key, in).Scan(&same)
	if err == nil {
		if !same {
			return vm.VirtualMachine{}, fmt.Errorf("%w: key already used for a different request", vm.ErrConflict)
		}
		return scanVM(tx.QueryRow(ctx, `SELECT `+vmColumns+` FROM virtual_machines WHERE owner_id=$1::text::uuid AND request_key=$2::text::uuid`, owner, key))
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return vm.VirtualMachine{}, err
	}

	var permit *string
	if in.Provider == vm.AWS {
		err = tx.QueryRow(ctx, `SELECT p.id::text FROM launch_permits p
			 WHERE owner_id=$1::text::uuid AND p.profile=$2::jsonb AND valid_until>clock_timestamp()
			 AND NOT EXISTS(SELECT 1 FROM provisioning_operations WHERE permit_id=p.id)
			 ORDER BY valid_until LIMIT 1`, owner, spec).Scan(&permit)
		if errors.Is(err, pgx.ErrNoRows) {
			return vm.VirtualMachine{}, vm.ErrForbidden
		}
		if err != nil {
			return vm.VirtualMachine{}, err
		}
	}
	v, err := scanVM(tx.QueryRow(ctx, `INSERT INTO virtual_machines
		 (owner_id,request_key,name,cpu_cores,memory_mb,region,status,provider,requested,profile)
		 VALUES ($1::text::uuid,$2::text::uuid,$3,$4,$5,$6,'provisioning',$7,$8,$9)
		 RETURNING `+vmColumns, owner, key, in.Name, spec.CPUCores, spec.MemoryMB, spec.Region, in.Provider, in, spec))
	if err == nil {
		_, err = tx.Exec(ctx, `INSERT INTO provisioning_operations(vm_id,permit_id) VALUES($1::text::uuid,$2::text::uuid)`, v.ID, permit)
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return vm.VirtualMachine{}, vm.ErrConflict
	}
	if err != nil {
		return vm.VirtualMachine{}, err
	}
	return v, tx.Commit(ctx)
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
	if v.ManagementMode != "managed" || (v.Provider == vm.AWS && v.EC2InstanceID == nil) || v.Status == vm.StatusProvisioning || v.Status == vm.StatusError {
		return vm.VirtualMachine{}, fmt.Errorf("%w: requires a confirmed platform launch", vm.ErrConflict)
	}
	if v.Status == vm.StatusTerminated || v.Status == vm.StatusTerminating {
		return v, nil
	}
	previous := v.Status
	v, err = scanVM(tx.QueryRow(ctx, `
		UPDATE virtual_machines SET status='terminating', ec2_target=CASE WHEN provider='aws' THEN 'terminated' END,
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
