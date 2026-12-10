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

// List retrieves all stored VMs. Pagination is added with the REST API later.
func (r *VMRepository) List(ctx context.Context) ([]vm.VirtualMachine, error) {
	const query = `
		SELECT id::text, name, cpu_cores, memory_mb, region, status,
		       created_at, updated_at
		FROM virtual_machines
		ORDER BY created_at, id
	`

	rows, err := r.pool.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("query virtual machines: %w", err)
	}
	defer rows.Close()

	machines := make([]vm.VirtualMachine, 0)
	for rows.Next() {
		var machine vm.VirtualMachine
		if err := rows.Scan(
			&machine.ID,
			&machine.Name,
			&machine.CPUCores,
			&machine.MemoryMB,
			&machine.Region,
			&machine.Status,
			&machine.CreatedAt,
			&machine.UpdatedAt,
		); err != nil {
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
func (r *VMRepository) Create(ctx context.Context, input vm.CreateInput) (vm.VirtualMachine, error) {
	const query = `
		INSERT INTO virtual_machines (name, cpu_cores, memory_mb, region)
		VALUES ($1, $2, $3, $4)
		RETURNING id::text, name, cpu_cores, memory_mb, region, status,
		          created_at, updated_at
	`

	var machine vm.VirtualMachine
	err := r.pool.QueryRow(ctx, query,
		input.Name, input.CPUCores, input.MemoryMB, input.Region,
	).Scan(
		&machine.ID,
		&machine.Name,
		&machine.CPUCores,
		&machine.MemoryMB,
		&machine.Region,
		&machine.Status,
		&machine.CreatedAt,
		&machine.UpdatedAt,
	)
	if err != nil {
		return vm.VirtualMachine{}, fmt.Errorf("insert virtual machine: %w", err)
	}

	return machine, nil
}

// Get retrieves a single VM by its primary key.
func (r *VMRepository) Get(ctx context.Context, id string) (vm.VirtualMachine, error) {
	const query = `
		SELECT id::text, name, cpu_cores, memory_mb, region, status,
		       created_at, updated_at
		FROM virtual_machines
		WHERE id = $1::text::uuid
	`

	var machine vm.VirtualMachine
	err := r.pool.QueryRow(ctx, query, id).Scan(
		&machine.ID, &machine.Name, &machine.CPUCores, &machine.MemoryMB,
		&machine.Region, &machine.Status, &machine.CreatedAt, &machine.UpdatedAt,
	)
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
func (r *VMRepository) Delete(ctx context.Context, id string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin VM deletion: %w", err)
	}
	defer tx.Rollback(ctx)

	var status string
	err = tx.QueryRow(ctx,
		"SELECT status FROM virtual_machines WHERE id = $1::text::uuid FOR UPDATE",
		id,
	).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return vm.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("lock virtual machine: %w", err)
	}
	if status != vm.StatusStopped {
		return fmt.Errorf("%w: virtual machine must be stopped before deletion", vm.ErrConflict)
	}

	if _, err := tx.Exec(ctx,
		"DELETE FROM virtual_machines WHERE id = $1::text::uuid", id,
	); err != nil {
		return fmt.Errorf("delete virtual machine: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit VM deletion: %w", err)
	}
	return nil
}

// Transition atomically checks the expected state and stores the new state.
func (r *VMRepository) Transition(ctx context.Context, id, from, to string) (vm.VirtualMachine, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return vm.VirtualMachine{}, fmt.Errorf("begin VM transition: %w", err)
	}
	defer tx.Rollback(ctx)

	var current string
	err = tx.QueryRow(ctx,
		"SELECT status FROM virtual_machines WHERE id = $1::text::uuid FOR UPDATE",
		id,
	).Scan(&current)
	if errors.Is(err, pgx.ErrNoRows) {
		return vm.VirtualMachine{}, vm.ErrNotFound
	}
	if err != nil {
		return vm.VirtualMachine{}, fmt.Errorf("lock VM for transition: %w", err)
	}
	if current != from {
		return vm.VirtualMachine{}, fmt.Errorf("%w: cannot transition from %s to %s; expected %s",
			vm.ErrConflict, current, to, from)
	}

	const query = `
		UPDATE virtual_machines
		SET status = $2, updated_at = clock_timestamp()
		WHERE id = $1::text::uuid
		RETURNING id::text, name, cpu_cores, memory_mb, region, status,
		          created_at, updated_at
	`
	var machine vm.VirtualMachine
	err = tx.QueryRow(ctx, query, id, to).Scan(
		&machine.ID, &machine.Name, &machine.CPUCores, &machine.MemoryMB,
		&machine.Region, &machine.Status, &machine.CreatedAt, &machine.UpdatedAt,
	)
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
			WHERE status IN ('starting', 'stopping')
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
func (r *VMRepository) ListEvents(ctx context.Context, id string) ([]vm.Event, error) {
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
		"SELECT EXISTS (SELECT 1 FROM virtual_machines WHERE id = $1::text::uuid)",
		id,
	).Scan(&exists)
	if err != nil {
		return nil, fmt.Errorf("check VM existence: %w", err)
	}
	if !exists {
		return nil, vm.ErrNotFound
	}

	rows, err := tx.Query(ctx, `
		SELECT id, vm_id::text, from_status, to_status, created_at
		FROM vm_events
		WHERE vm_id = $1::text::uuid
		ORDER BY id
	`, id)
	if err != nil {
		return nil, fmt.Errorf("list VM events: %w", err)
	}
	defer rows.Close()

	events := make([]vm.Event, 0)
	for rows.Next() {
		var event vm.Event
		if err := rows.Scan(&event.ID, &event.VMID, &event.FromStatus,
			&event.ToStatus, &event.CreatedAt); err != nil {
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
