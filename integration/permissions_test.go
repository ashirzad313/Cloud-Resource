package integration_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"testing"

	"github.com/ashirzad313/Cloud-Resource/migrations"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Use real runtime logins, not SET ROLE on a test superuser.
func roles(t *testing.T, admin *pgxpool.Pool) (api, worker, operator *pgxpool.Pool) {
	t.Helper()
	secret := func() string { var b [32]byte; rand.Read(b[:]); return hex.EncodeToString(b[:]) }
	a, w, o := secret(), secret(), secret()
	for range 2 {
		if err := migrations.RuntimeRoles(t.Context(), admin, a, w, o); err != nil {
			t.Fatal(err)
		}
	}
	login := func(user, password string) *pgxpool.Pool {
		cfg := admin.Config()
		cfg.ConnConfig.User, cfg.ConnConfig.Password = user, password
		pool, err := pgxpool.NewWithConfig(t.Context(), cfg)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(pool.Close)
		if err = pool.Ping(t.Context()); err != nil {
			t.Fatal(err)
		}
		return pool
	}
	return login("cr_api", a), login("cr_worker", w), login("cr_operator", o)
}

func TestRuntimeBoundaries(t *testing.T) {
	admin, _ := newDatabase(t)
	api, worker, operator := roles(t, admin)
	deny := func(pool *pgxpool.Pool, sql string) {
		t.Helper()
		tx, err := pool.Begin(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(context.Background())
		if _, err = tx.Exec(t.Context(), sql); err == nil {
			t.Fatalf("unexpected permission for %s", sql)
		}
	}
	for _, pool := range []*pgxpool.Pool{api, worker, operator} {
		deny(pool, "CREATE TABLE accidental_ddl (id int)")
		deny(pool, "UPDATE schema_migrations SET version=version")
	}
	deny(worker, "SELECT password_hash FROM users")
	deny(operator, "SELECT password_hash FROM users")
	deny(api, "UPDATE provisioning_operations SET phase='sent'")
	deny(api, "UPDATE virtual_machines SET ec2_account='123456789012'")
	deny(api, "INSERT INTO launch_permits(owner_id,account,profile) SELECT id,'123456789012','{}' FROM users")
	deny(worker, "UPDATE launch_permits SET valid_until=now()")
}
