package integration_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ashirzad313/Cloud-Resource/internal/provider/aws"
	"github.com/ashirzad313/Cloud-Resource/internal/storage/postgres"
	"github.com/ashirzad313/Cloud-Resource/internal/vm"
	sdk "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestUpgradeRecoveryOnly(t *testing.T) {
	ctx := t.Context()
	pool, _ := testDatabase(t, func(db *pgxpool.Pool) {
		run := func(sql string, args ...any) {
			t.Helper()
			if _, err := db.Exec(ctx, sql, args...); err != nil {
				t.Fatal(err)
			}
		}
		run("CREATE TABLE schema_migrations(version text PRIMARY KEY, applied_at timestamptz DEFAULT now())")
		paths, err := filepath.Glob("../migrations/00000[1-7]*.up.sql")
		if err != nil || len(paths) != 7 {
			t.Fatal("missing historic schema")
		}
		for _, path := range paths {
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			run(string(data))
			run("INSERT INTO schema_migrations(version) VALUES ($1)", filepath.Base(path))
		}
		run(`INSERT INTO users(email,password_hash) VALUES('upgrade@example.test','unused');
 INSERT INTO virtual_machines(owner_id,name,region,cpu_cores,memory_mb,status,ec2_request_key)
 SELECT id,'stale','eu-north-1',2,1024,'provisioning',gen_random_uuid() FROM users;
 INSERT INTO virtual_machines(owner_id,name,region,cpu_cores,memory_mb,status,ec2_request_key,ec2_account,ec2_launch_at,ec2_cleanup_pending)
 SELECT id,'interrupted','eu-north-1',2,1024,'provisioning',gen_random_uuid(),'123456789012',now(),true FROM users;
 INSERT INTO virtual_machines(owner_id,name,region,cpu_cores,memory_mb,status,ec2_instance_id,ec2_observed_at,ec2_state)
 SELECT id,'import','eu-north-1',2,1024,'stopped','i-11111111',now(),'stopped' FROM users;`)
	})
	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM virtual_machines v LEFT JOIN provisioning_operations j ON v.id=j.vm_id
 WHERE (name='stale' AND v.status='error' AND j.vm_id IS NULL) OR
 (name='import' AND management_mode='imported') OR (name='interrupted' AND phase='sent' AND expires_at<=now())`).Scan(&count); err != nil || count != 3 {
		t.Fatal("legacy states classified incorrectly", count, err)
	}
	if _, err := pool.Exec(ctx, "DELETE FROM virtual_machines WHERE name='interrupted'"); err == nil {
		t.Fatal("lost recovery record")
	}
	var id string
	if err := pool.QueryRow(ctx, "SELECT id::text FROM virtual_machines WHERE name='interrupted'").Scan(&id); err != nil {
		t.Fatal(err)
	}
	fake := &launchTransport{id: id, token: id, state: "running"}
	w := vm.Executor{Store: postgres.NewVMRepository(pool), Account: account, Provider: aws.NewClient(sdk.Config{Region: vm.EC2Region, Credentials: sdk.AnonymousCredentials{}, HTTPClient: fake})}
	if err := w.Step(ctx); err != nil {
		t.Fatal(err)
	}
	if len(fake.writes) != 1 || fake.writes[0] != "TerminateInstances" {
		t.Fatalf("expected recovery only, got %v", fake.writes)
	}
}

func TestSnapshotAuthorizationAndExpiry(t *testing.T) {
	ctx := t.Context()
	pool, _ := newDatabase(t)
	repo := postgres.NewVMRepository(pool)
	call, owner, _ := testAPI(t, pool, repo)
	var me struct {
		ID string `json:"user_id"`
	}
	call(owner, "GET", "/auth/me", "", 200, &me)
	spec := profile(t)
	spec.Version++
	spec.InstanceType = "t3.small"
	spec.MemoryMB = 2048
	path := filepath.Join(t.TempDir(), "provisioning.json")
	data, err := json.Marshal(spec)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PROVISIONING_CONFIG", path)
	configured, err := vm.LoadProfile()
	if err != nil || configured != spec {
		t.Fatal("changed profile rejected", err)
	}
	svc := vm.NewService(repo, configured)
	in := vm.CreateInput{Name: "changed", Provider: vm.AWS}
	const key = "797d01c0-edee-4056-a585-1f1791ffcbb1"
	if err = repo.Authorize(ctx, me.ID, account, spec); err != nil {
		t.Fatal(err)
	}
	v, err := svc.Provision(ctx, me.ID, key, in)
	if err != nil || v.MemoryMB != 2048 {
		t.Fatal("new profile was not applied", err)
	}
	if _, err = svc.Provision(ctx, me.ID, "797d01c0-edee-4056-a585-1f1791ffcbb2", in); !errors.Is(err, vm.ErrForbidden) {
		t.Fatal("permit reused", err)
	}
	original := vm.NewService(repo, profile(t))
	replay, err := original.Provision(ctx, me.ID, key, in)
	if err != nil || replay.ID != v.ID || replay.ConfigurationVersion != spec.Version {
		t.Fatal("config change affected idempotency", err)
	}
	fake := &launchTransport{shape: spec, id: v.ID, token: v.ID, state: "running"}
	w := vm.Executor{Store: repo, Account: account, Provider: aws.NewClient(sdk.Config{Region: vm.EC2Region, Credentials: sdk.AnonymousCredentials{}, HTTPClient: fake})}
	if err = w.Step(ctx); err != nil {
		t.Fatal(err)
	}
	var ok bool
	if err = pool.QueryRow(ctx, `SELECT resolved->>'Image'='ami-test' AND resolved->>'Subnet'='subnet-test' AND resolved->>'Group'='sg-test' FROM provisioning_operations`).Scan(&ok); err != nil || !ok {
		t.Fatal("missing dispatch snapshot", err)
	}
	if _, err = pool.Exec(ctx, "UPDATE virtual_machines SET expires_at=now(); UPDATE provisioning_operations SET next_attempt=now()"); err != nil {
		t.Fatal(err)
	}
	if err = w.Step(ctx); err != nil {
		t.Fatal(err)
	}
	if strings.Join(fake.writes, ",") != "RunInstances,TerminateInstances" {
		t.Fatal(fake.writes)
	}
}

type noLaunch struct{ vm.Provisioner }

func (noLaunch) Name() string { return vm.AWS }
func (noLaunch) Prepare(context.Context, vm.Operation) (json.RawMessage, error) {
	panic("an expired request reached AWS")
}

func TestExpiredPermit(t *testing.T) {
	pool, _ := newDatabase(t)
	repo := postgres.NewVMRepository(pool)
	call, owner, _ := testAPI(t, pool, repo)
	var me struct {
		ID string `json:"user_id"`
	}
	call(owner, "GET", "/auth/me", "", 200, &me)
	if err := repo.Authorize(t.Context(), me.ID, account, profile(t)); err != nil {
		t.Fatal(err)
	}
	var v vm.VirtualMachine
	call(owner, "POST", "/vms", `{"provider":"aws","name":"expired"}`, 202, &v)
	if _, err := pool.Exec(t.Context(), "UPDATE launch_permits SET valid_until=now()"); err != nil {
		t.Fatal(err)
	}
	w := vm.Executor{Store: repo, Account: account, Provider: noLaunch{}}
	if err := w.Step(t.Context()); err != nil {
		t.Fatal(err)
	}
	call(owner, "GET", "/vms/"+v.ID, "", 200, &v)
	if v.Status != "error" || v.CleanupPending || v.ProvisioningIssue == nil || *v.ProvisioningIssue != "authorization_expired" {
		t.Fatal(v)
	}
}
