package migrations

import (
	"context"
	"errors"
	"fmt"
	"regexp"

	"github.com/jackc/pgx/v5/pgxpool"
)

// This bootstrap runs only against the dedicated local platform cluster.
// Passwords are random hex strings. Never log the DDL or return it to users.
func RuntimeRoles(ctx context.Context, pool *pgxpool.Pool, api, worker, operator string) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(74632001)"); err != nil {
		return err
	}
	if api == worker || api == operator || worker == operator {
		return errors.New("runtime passwords must be distinct")
	}
	for role, password := range map[string]string{"cr_api": api, "cr_worker": worker, "cr_operator": operator} {
		if !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(password) {
			return errors.New("expected independent 32-byte hex secrets")
		}
		var exists bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM pg_roles WHERE rolname=$1)", role).Scan(&exists); err != nil {
			return err
		}
		verb := "CREATE"
		if exists {
			verb = "ALTER"
		}
		if _, err = tx.Exec(ctx, fmt.Sprintf("%s ROLE %s LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS PASSWORD '%s'", verb, role, password)); err != nil {
			return errors.New("role bootstrap failed")
		}
	}
	_, err = tx.Exec(ctx, `
		 REVOKE CREATE ON SCHEMA public FROM PUBLIC;
		 REVOKE ALL ON ALL TABLES IN SCHEMA public FROM cr_api,cr_worker,cr_operator;
		 GRANT USAGE ON SCHEMA public TO cr_api,cr_worker,cr_operator;
		 GRANT SELECT,INSERT ON users TO cr_api;
		 GRANT SELECT,INSERT ON vm_events TO cr_api,cr_worker;
		 GRANT SELECT ON virtual_machines,provisioning_operations,launch_permits TO cr_api,cr_worker,cr_operator;
		 GRANT INSERT(owner_id,request_key,name,cpu_cores,memory_mb,region,status,provider,requested,profile),
		 UPDATE(status,updated_at,ec2_target,ec2_attempts,ec2_attempted_at,ec2_issue),DELETE ON virtual_machines TO cr_api;
		 GRANT INSERT(vm_id,permit_id) ON provisioning_operations TO cr_api;
		 GRANT UPDATE(phase,resolved,simulated_state,lease_id,lease_until,failures,next_attempt) ON provisioning_operations TO cr_worker;
		 GRANT UPDATE(status,updated_at,provider,management_mode,profile,ec2_instance_id,ec2_state,ec2_observed_at,
		 ec2_control_until,ec2_target,ec2_attempts,ec2_attempted_at,ec2_issue,ec2_account,ec2_launch_at,ec2_cleanup_pending,
		 expires_at,provisioning_issue) ON virtual_machines TO cr_worker;
		 GRANT INSERT(owner_id,account,profile) ON launch_permits TO cr_operator;
 `)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}
