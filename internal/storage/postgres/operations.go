package postgres

import (
	"context"
	"errors"

	"github.com/ashirzad313/Cloud-Resource/internal/vm"
	"github.com/jackc/pgx/v5"
)

// Authorize issues one short-lived permit. Only the operator can insert
// permits. A UNIQUE constraint makes consumption atomic with admission.
func (r *VMRepository) Authorize(ctx context.Context, owner, account string, profile vm.Profile) error {
	if !profile.Safe() {
		return vm.ErrForbidden
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(74632002)"); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `INSERT INTO launch_permits(owner_id,account,profile)
		 SELECT $1::text::uuid,$2,$3::jsonb
		 WHERE NOT EXISTS (SELECT 1 FROM virtual_machines WHERE provider='aws' AND management_mode='managed'
		 AND (status='provisioning' OR ec2_cleanup_pending))
		 AND NOT EXISTS (SELECT 1 FROM launch_permits p WHERE valid_until>clock_timestamp()
		 AND NOT EXISTS (SELECT 1 FROM provisioning_operations WHERE permit_id=p.id))`, owner, account, profile)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return vm.ErrConflict
	}
	return tx.Commit(ctx)
}

func (r *VMRepository) Claim(ctx context.Context, kind, account string) (*vm.Operation, error) {
	if !(kind == vm.Simulated && account == "" || kind == vm.AWS && account != "") {
		return nil, vm.ErrForbidden
	}
	var o vm.Operation
	err := r.pool.QueryRow(ctx, `WITH candidate AS (
		 SELECT j.vm_id, v.status, COALESCE(v.profile,'{}'::jsonb) AS profile, COALESCE(v.ec2_instance_id,'') AS instance,
		   (v.provider='simulated' OR COALESCE(p.valid_until>clock_timestamp() AND p.profile=v.profile
		       AND p.owner_id=v.owner_id AND p.account=$2,false)) AS authorized
		 FROM provisioning_operations j JOIN virtual_machines v ON v.id=j.vm_id
		 LEFT JOIN launch_permits p ON p.id=j.permit_id
		 WHERE v.provider=$1 AND v.management_mode='managed' AND j.phase IN ('queued','sent','monitor')
		   AND (v.provider='simulated' OR COALESCE(v.ec2_account,p.account)=$2)
		   AND (v.provider<>'simulated' OR j.phase<>'monitor' OR v.status IN ('starting','stopping','terminating','terminated'))
		   AND j.next_attempt<=clock_timestamp()
		   AND (j.lease_until IS NULL OR j.lease_until<=clock_timestamp())
		 ORDER BY j.next_attempt,j.vm_id LIMIT 1 FOR UPDATE OF j SKIP LOCKED
		 )
		 UPDATE provisioning_operations j SET lease_id=gen_random_uuid(),lease_until=clock_timestamp()+interval '90 seconds'
		 FROM candidate c WHERE c.vm_id=j.vm_id RETURNING j.vm_id::text,j.lease_id::text,j.phase,
		 j.failures,j.resolved,c.status,c.profile,c.instance,c.authorized,COALESCE(j.simulated_state,'')`, kind, account).
		Scan(&o.ID, &o.Lease, &o.Phase, &o.Failures, &o.Resolved, &o.Status, &o.Profile, &o.Instance, &o.PermitValid, &o.SimulatedState)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	o.Account = account
	o.Provider = kind
	return &o, nil
}

// Lock the claim before the VM everywhere. A stale worker cannot finalize
// another worker's work, even if its own response arrives late.
func fence(ctx context.Context, tx pgx.Tx, o vm.Operation) error {
	var valid bool
	err := tx.QueryRow(ctx, `SELECT true FROM provisioning_operations WHERE vm_id=$1::text::uuid
		 AND lease_id=$2::text::uuid AND lease_until>clock_timestamp() AND phase=$3 FOR UPDATE`, o.ID, o.Lease, o.Phase).Scan(&valid)
	if errors.Is(err, pgx.ErrNoRows) {
		return vm.ErrConflict
	}
	return err
}

func (r *VMRepository) Reserve(ctx context.Context, o vm.Operation) error {
	if o.Phase != "queued" || len(o.Resolved) == 0 {
		return vm.ErrConflict
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err = fence(ctx, tx, o); err != nil {
		return err
	}
	if o.Provider == vm.AWS {
		tag, err := tx.Exec(ctx, `UPDATE virtual_machines v SET ec2_account=$2,ec2_launch_at=clock_timestamp(),
			 ec2_cleanup_pending=true,expires_at=clock_timestamp()+interval '15 minutes'
			 FROM provisioning_operations j JOIN launch_permits p ON j.permit_id=p.id
			 WHERE v.id=$1::text::uuid AND j.vm_id=v.id AND v.provider='aws' AND v.management_mode='managed'
			 AND v.status='provisioning' AND v.ec2_launch_at IS NULL AND v.owner_id=p.owner_id
			 AND p.profile=v.profile AND p.account=$2 AND p.valid_until>clock_timestamp()
			 AND v.created_at>clock_timestamp()-interval '5 minutes'`, o.ID, o.Account)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return vm.ErrForbidden
		}
	}
	_, err = tx.Exec(ctx, `UPDATE provisioning_operations SET phase='sent',resolved=$2,
		 simulated_state=CASE WHEN $3='simulated' THEN 'running' END WHERE vm_id=$1::text::uuid`, o.ID, o.Resolved, o.Provider)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *VMRepository) RecordObservation(ctx context.Context, o vm.Operation, state string) (vm.LifecyclePlan, error) {
	if o.Provider == vm.Simulated {
		return r.recordSimulation(ctx, o, state)
	}
	conn, err := r.pool.Acquire(ctx)
	if err != nil {
		return vm.LifecyclePlan{}, err
	}
	defer conn.Release()
	store := EC2Store{conn: conn.Conn(), link: o.Binding(), claim: &o}
	return store.Record(ctx, state, true)
}

func (r *VMRepository) Release(ctx context.Context, o vm.Operation, phase, issue string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err = fence(ctx, tx, o); err != nil {
		return err
	}
	failures, delay := 0, 3
	if issue != "" {
		failures = o.Failures + 1
		delay = 1 << min(failures, 5)
	}
	if phase == "failed" {
		status := vm.StatusError
		tag, err := tx.Exec(ctx, `WITH changed AS (
			 UPDATE virtual_machines SET status=$2,updated_at=clock_timestamp(),ec2_account=NULL,ec2_launch_at=NULL,
			 ec2_cleanup_pending=false,expires_at=NULL,provisioning_issue=NULLIF($3,'')
			 WHERE id=$1::text::uuid AND status='provisioning' AND ec2_instance_id IS NULL
			 RETURNING id,updated_at)
			 INSERT INTO vm_events(vm_id,from_status,to_status,created_at,source)
			 SELECT id,'provisioning',$2,updated_at,'provision' FROM changed`, o.ID, status, issue)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return vm.ErrConflict
		}
	} else {
		tag, err := tx.Exec(ctx, `UPDATE virtual_machines SET provisioning_issue=NULLIF($2,''),
			 ec2_cleanup_pending=CASE WHEN $3='done' THEN false ELSE ec2_cleanup_pending END
			 WHERE id=$1::text::uuid AND ($3<>'done' OR (provider='simulated' AND status='terminated') OR (ec2_account=$4 AND ec2_instance_id=$5 AND
			 status='terminated' AND ec2_state='terminated' AND management_mode='managed'))`, o.ID, issue, phase, o.Account, o.Instance)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return vm.ErrConflict
		}
	}
	_, err = tx.Exec(ctx, `UPDATE provisioning_operations SET phase=$2,lease_id=NULL,lease_until=NULL,
		 failures=$3,next_attempt=clock_timestamp()+$4::integer*interval '1 second' WHERE vm_id=$1::text::uuid`, o.ID, phase, failures, delay)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}
