package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/ashirzad313/Cloud-Resource/internal/vm"
	"github.com/jackc/pgx/v5"
)

// EC2Store uses one dedicated connection for the worker lifetime. Disconnecting
// releases the session lock, even on a crash. Never return this connection to a pool.
type EC2Store struct {
	conn *pgx.Conn
	link vm.Binding
}

func LockEC2(ctx context.Context, conn *pgx.Conn, b vm.Binding) (*EC2Store, error) {
	if err := b.Validate(); err != nil {
		return nil, err
	}
	var acquired bool
	if err := conn.QueryRow(ctx, "SELECT pg_try_advisory_lock(hashtextextended($1, 13))", b.VMID).Scan(&acquired); err != nil {
		return nil, err
	}
	if !acquired {
		return nil, fmt.Errorf("%w: another worker holds this VM", vm.ErrConflict)
	}
	return &EC2Store{conn: conn, link: b}, nil
}

func (s *EC2Store) Binding() vm.Binding { return s.link }

// Record persists observed state, completion events and any dispatch reservation atomically.
func (s *EC2Store) Record(ctx context.Context, state string, control bool) (vm.EC2Plan, error) {
	tx, err := s.conn.Begin(ctx)
	if err != nil {
		return vm.EC2Plan{}, err
	}
	defer tx.Rollback(ctx)

	var current, instance, target string
	var attempts int
	var updated, now time.Time
	var attempted *time.Time
	err = tx.QueryRow(ctx, `
		SELECT status, COALESCE(ec2_instance_id, ''), COALESCE(ec2_target, ''),
		       ec2_attempts, updated_at, ec2_attempted_at, clock_timestamp()
		FROM virtual_machines
		WHERE id = $1::text::uuid AND owner_id IS NOT NULL AND region = $2
		  AND cpu_cores = 2 AND memory_mb = 1024
		  AND (ec2_request_key IS NOT NULL) = $3::boolean
		  AND (NOT $3::boolean OR ec2_launch_at IS NOT NULL)
		FOR UPDATE`, s.link.VMID, s.link.Region, s.link.Managed).
		Scan(&current, &instance, &target, &attempts, &updated, &attempted, &now)
	if errors.Is(err, pgx.ErrNoRows) {
		return vm.EC2Plan{}, vm.ErrNotFound
	}
	if err != nil {
		return vm.EC2Plan{}, err
	}
	initial := vm.StatusStopped
	if s.link.Managed {
		initial = vm.StatusProvisioning
	}
	if (instance == "" && current != initial) || (instance != "" && instance != s.link.InstanceID) {
		return vm.EC2Plan{}, vm.ErrConflict
	}

	var elapsed time.Duration
	if attempted != nil {
		elapsed = now.Sub(*attempted)
	}
	plan, err := vm.PlanEC2(state, target, now.Sub(updated), elapsed, attempts, control)
	if err != nil {
		return vm.EC2Plan{}, err
	}
	if (current == vm.StatusTerminated && plan.Status != vm.StatusTerminated) ||
		(!s.link.Managed && instance == "" && (plan.Status == vm.StatusTerminated || plan.Status == vm.StatusTerminating)) {
		return vm.EC2Plan{}, vm.ErrConflict
	}
	if plan.Target == "" {
		attempts, attempted = 0, nil
	}
	if plan.Dispatch {
		attempts = min(3, attempts+1)
		attempted = &now
	}
	var until *time.Time
	if control {
		expiry := now.Add(20 * time.Second)
		until = &expiry
	}
	_, err = tx.Exec(ctx, `
		UPDATE virtual_machines SET
			ec2_instance_id = $2, ec2_state = $3, ec2_observed_at = $4,
			ec2_control_until = $5, ec2_target = NULLIF($6::text, ''),
			ec2_attempts = $7, ec2_attempted_at = $8,
			ec2_issue = COALESCE(NULLIF($9::text, ''), ec2_issue),
			status = $10::text,
			updated_at = CASE WHEN status <> $10::text OR ec2_instance_id IS NULL
			                  THEN $4 ELSE updated_at END
		WHERE id = $1::text::uuid`, s.link.VMID, s.link.InstanceID, state, now, until,
		plan.Target, attempts, attempted, plan.Issue, plan.Status)
	if err != nil {
		return vm.EC2Plan{}, err
	}
	if current != plan.Status {
		if _, err := tx.Exec(ctx, `
			INSERT INTO vm_events(vm_id, from_status, to_status, created_at, source)
			VALUES ($1::text::uuid, $2, $3, $4, 'ec2')`, s.link.VMID, current, plan.Status, now); err != nil {
			return vm.EC2Plan{}, err
		}
	}
	return plan, tx.Commit(ctx)
}

// DisableControl revokes the short API admission lease immediately on shutdown.
func (s *EC2Store) DisableControl(ctx context.Context) error {
	_, err := s.conn.Exec(ctx, `
		UPDATE virtual_machines SET ec2_control_until = NULL
		WHERE id = $1::text::uuid AND ec2_instance_id = $2`, s.link.VMID, s.link.InstanceID)
	return err
}

// Unlink is an explicit local operator action. It cancels pending intent, keeps
// event history and restores a stopped simulation without touching AWS.
func (s *EC2Store) Unlink(ctx context.Context) error {
	var count int
	err := s.conn.QueryRow(ctx, `
		WITH old AS (
			SELECT id, status FROM virtual_machines
			WHERE id = $1::text::uuid AND region = $2 AND ec2_instance_id = $3 AND ec2_request_key IS NULL
			FOR UPDATE
		), reset AS (
			UPDATE virtual_machines v SET status = 'stopped', updated_at = clock_timestamp(),
				ec2_instance_id = NULL, ec2_state = NULL, ec2_observed_at = NULL,
				ec2_control_until = NULL, ec2_target = NULL, ec2_attempted_at = NULL,
				ec2_attempts = 0, ec2_issue = NULL
			FROM old WHERE old.id = v.id
			RETURNING v.id, old.status, v.updated_at
		), event AS (
			INSERT INTO vm_events(vm_id, from_status, to_status, created_at, source)
			SELECT id, status, 'stopped', updated_at, 'unlink' FROM reset WHERE status <> 'stopped'
		)
		SELECT count(*) FROM reset`, s.link.VMID, s.link.Region, s.link.InstanceID).Scan(&count)
	if err != nil {
		return err
	}
	if count != 1 {
		return vm.ErrNotFound
	}
	return nil
}
