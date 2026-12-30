package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/ashirzad313/Cloud-Resource/internal/vm"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// VMRepository handles persistence of virtual machine records in PostgreSQL.
type VMRepository struct {
	pool *pgxpool.Pool
}

func NewVMRepository(pool *pgxpool.Pool) *VMRepository {
	return &VMRepository{pool: pool}
}

const vmColumns = `id::text, owner_id::text, name, cpu_cores, memory_mb, region, status,
	created_at, updated_at, ec2_instance_id, ec2_state, ec2_observed_at, ec2_control_until,
	ec2_target, ec2_issue, ec2_request_key IS NOT NULL`

func scanVM(row pgx.Row) (vm.VirtualMachine, error) {
	var v vm.VirtualMachine
	err := row.Scan(&v.ID, &v.OwnerID, &v.Name, &v.CPUCores, &v.MemoryMB, &v.Region, &v.Status,
		&v.CreatedAt, &v.UpdatedAt, &v.EC2InstanceID, &v.EC2State, &v.EC2ObservedAt, &v.EC2ControlUntil,
		&v.EC2Target, &v.EC2Issue, &v.EC2Managed)
	return v, err
}

// List retrieves a bounded, ordered and optionally filtered slice of the owner's VMs.
// The service may request one extra matching row to determine has_more.
func (r *VMRepository) List(ctx context.Context, ownerID string, options vm.ListOptions) ([]vm.VirtualMachine, error) {
	const query = `
		SELECT ` + vmColumns + `
		FROM virtual_machines
		WHERE owner_id = $1::text::uuid
		  AND ($2::text = '' OR status = $2::text)
		  AND ($3::text = '' OR region = $3::text)
		ORDER BY created_at, id
		LIMIT $4::integer OFFSET $5::integer
	`

	rows, err := r.pool.Query(ctx, query,
		ownerID, options.Status, options.Region, options.Limit, options.Offset,
	)
	if err != nil {
		return nil, fmt.Errorf("query virtual machines: %w", err)
	}
	defer rows.Close()

	machines := make([]vm.VirtualMachine, 0)
	for rows.Next() {
		machine, err := scanVM(rows)
		if err != nil {
			return nil, fmt.Errorf("scan virtual machine: %w", err)
		}
		machines = append(machines, machine)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate virtual machines: %w", err)
	}
	return machines, nil
}

// Create inserts a VM and returns the complete stored record, including defaults.
func (r *VMRepository) Create(ctx context.Context, ownerID string, input vm.CreateInput) (vm.VirtualMachine, error) {
	const query = `
		INSERT INTO virtual_machines (owner_id, name, cpu_cores, memory_mb, region)
		VALUES ($1::text::uuid, $2, $3, $4, $5)
		RETURNING ` + vmColumns

	machine, err := scanVM(r.pool.QueryRow(ctx, query,
		ownerID, input.Name, input.CPUCores, input.MemoryMB, input.Region,
	))
	if err != nil {
		return vm.VirtualMachine{}, fmt.Errorf("insert virtual machine: %w", err)
	}

	return machine, nil
}

// Get retrieves a single VM by its primary key.
func (r *VMRepository) Get(ctx context.Context, ownerID, id string) (vm.VirtualMachine, error) {
	const query = `
		SELECT ` + vmColumns + `
		FROM virtual_machines
		WHERE id = $1::text::uuid AND owner_id = $2::text::uuid
	`

	machine, err := scanVM(r.pool.QueryRow(ctx, query, id, ownerID))
	if errors.Is(err, pgx.ErrNoRows) {
		return vm.VirtualMachine{}, vm.ErrNotFound
	}
	if err != nil {
		return vm.VirtualMachine{}, fmt.Errorf("get virtual machine: %w", err)
	}
	return machine, nil
}

// Delete removes only a stopped VM. The row lock keeps the status check
// and deletion atomic with respect to concurrent updates and deletes.
func (r *VMRepository) Delete(ctx context.Context, ownerID, id string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin VM deletion: %w", err)
	}
	defer tx.Rollback(ctx)

	var status string
	var linked bool
	err = tx.QueryRow(ctx,
		"SELECT status, ec2_instance_id IS NOT NULL FROM virtual_machines WHERE id = $1::text::uuid AND owner_id = $2::text::uuid FOR UPDATE",
		id, ownerID,
	).Scan(&status, &linked)
	if errors.Is(err, pgx.ErrNoRows) {
		return vm.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("lock virtual machine: %w", err)
	}
	if linked {
		return fmt.Errorf("%w: unlink EC2 before deleting the VM", vm.ErrConflict)
	}
	if status != vm.StatusStopped {
		return fmt.Errorf("%w: virtual machine must be stopped before deletion", vm.ErrConflict)
	}

	if _, err := tx.Exec(ctx,
		"DELETE FROM virtual_machines WHERE id = $1::text::uuid AND owner_id = $2::text::uuid", id, ownerID,
	); err != nil {
		return fmt.Errorf("delete virtual machine: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit VM deletion: %w", err)
	}
	return nil
}

// Transition atomically checks the expected state and stores the new state.
func (r *VMRepository) Transition(ctx context.Context, ownerID, id, from, to string) (vm.VirtualMachine, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return vm.VirtualMachine{}, fmt.Errorf("begin VM transition: %w", err)
	}
	defer tx.Rollback(ctx)

	var current string
	var linked, controlReady bool
	err = tx.QueryRow(ctx,
		`SELECT status, ec2_instance_id IS NOT NULL,
		        COALESCE(ec2_control_until > clock_timestamp(), false)
		 FROM virtual_machines WHERE id = $1::text::uuid AND owner_id = $2::text::uuid FOR UPDATE`,
		id, ownerID,
	).Scan(&current, &linked, &controlReady)
	if errors.Is(err, pgx.ErrNoRows) {
		return vm.VirtualMachine{}, vm.ErrNotFound
	}
	if err != nil {
		return vm.VirtualMachine{}, fmt.Errorf("lock VM for transition: %w", err)
	}
	if linked && !controlReady {
		return vm.VirtualMachine{}, fmt.Errorf("%w: EC2 control worker is not active", vm.ErrConflict)
	}
	if current != from {
		return vm.VirtualMachine{}, fmt.Errorf("%w: cannot transition from %s to %s; expected %s",
			vm.ErrConflict, current, to, from)
	}

	const query = `
		UPDATE virtual_machines
		SET status = $2::text, updated_at = clock_timestamp(),
		    ec2_target = CASE WHEN ec2_instance_id IS NULL THEN NULL
		                      WHEN $2::text = 'starting' THEN 'running' ELSE 'stopped' END,
		    ec2_attempts = 0, ec2_attempted_at = NULL, ec2_issue = NULL
		WHERE id = $1::text::uuid AND owner_id = $3::text::uuid
		RETURNING ` + vmColumns
	machine, err := scanVM(tx.QueryRow(ctx, query, id, to, ownerID))
	if err != nil {
		return vm.VirtualMachine{}, fmt.Errorf("update VM state: %w", err)
	}
	// Persist the event in the same transaction as the state update.
	if _, err := tx.Exec(ctx, `
		INSERT INTO vm_events (vm_id, from_status, to_status, created_at)
		VALUES ($1::text::uuid, $2, $3, $4)
	`, id, current, to, machine.UpdatedAt); err != nil {
		return vm.VirtualMachine{}, fmt.Errorf("record VM transition: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return vm.VirtualMachine{}, fmt.Errorf("commit VM transition: %w", err)
	}
	return machine, nil
}

// CompletePending completes up to 50 eligible simulated transitions.
// The row selection and state changes happen together in one transaction.
// SKIP LOCKED lets cooperating workers process different rows concurrently.
func (r *VMRepository) CompletePending(ctx context.Context, minAgeSeconds int32) ([]vm.Completion, error) {
	const query = `
		WITH pending AS (
			SELECT id, status
			FROM virtual_machines
			WHERE ec2_instance_id IS NULL AND status IN ('starting', 'stopping')
			  AND updated_at <= NOW() - ($1::integer * INTERVAL '1 second')
			ORDER BY updated_at, id
			LIMIT 50
			FOR UPDATE SKIP LOCKED
		), updated AS (
			UPDATE virtual_machines AS v
			SET status = CASE pending.status
				WHEN 'starting' THEN 'running'
				WHEN 'stopping' THEN 'stopped'
			END,
			updated_at = clock_timestamp()
			FROM pending
			WHERE v.id = pending.id
			RETURNING v.id, pending.status AS from_status,
			          v.status AS to_status, v.updated_at
		)
		INSERT INTO vm_events (vm_id, from_status, to_status, created_at)
		SELECT id, from_status, to_status, updated_at FROM updated
		RETURNING vm_id::text, from_status, to_status
	`

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin pending VM completion: %w", err)
	}
	defer tx.Rollback(ctx)

	rows, err := tx.Query(ctx, query, minAgeSeconds)
	if err != nil {
		return nil, fmt.Errorf("complete pending VMs: %w", err)
	}
	defer rows.Close()

	var completed []vm.Completion
	for rows.Next() {
		var transition vm.Completion
		if err := rows.Scan(&transition.ID, &transition.From, &transition.To); err != nil {
			return nil, fmt.Errorf("scan completed transition: %w", err)
		}
		completed = append(completed, transition)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read completed transitions: %w", err)
	}
	rows.Close()

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit pending VM completion: %w", err)
	}
	return completed, nil
}

// ListEvents uses one consistent snapshot to distinguish a missing VM from
// an existing VM with no recorded transitions, even during concurrent deletion.
func (r *VMRepository) ListEvents(ctx context.Context, ownerID, id string) ([]vm.Event, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{
		IsoLevel:   pgx.RepeatableRead,
		AccessMode: pgx.ReadOnly,
	})
	if err != nil {
		return nil, fmt.Errorf("begin VM event read: %w", err)
	}
	defer tx.Rollback(ctx)

	var exists bool
	err = tx.QueryRow(ctx,
		"SELECT EXISTS (SELECT 1 FROM virtual_machines WHERE id = $1::text::uuid AND owner_id = $2::text::uuid)",
		id, ownerID,
	).Scan(&exists)
	if err != nil {
		return nil, fmt.Errorf("check VM existence: %w", err)
	}
	if !exists {
		return nil, vm.ErrNotFound
	}

	rows, err := tx.Query(ctx, `
		SELECT e.id, e.vm_id::text, e.from_status, e.to_status, e.created_at, e.source
		FROM vm_events AS e
		JOIN virtual_machines AS v ON v.id = e.vm_id
		WHERE e.vm_id = $1::text::uuid AND v.owner_id = $2::text::uuid
		ORDER BY e.id
	`, id, ownerID)
	if err != nil {
		return nil, fmt.Errorf("list VM events: %w", err)
	}
	defer rows.Close()

	events := make([]vm.Event, 0)
	for rows.Next() {
		var event vm.Event
		if err := rows.Scan(&event.ID, &event.VMID, &event.FromStatus,
			&event.ToStatus, &event.CreatedAt, &event.Source); err != nil {
			return nil, fmt.Errorf("scan VM event: %w", err)
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read VM events: %w", err)
	}
	rows.Close()
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit VM event read: %w", err)
	}
	return events, nil
}
