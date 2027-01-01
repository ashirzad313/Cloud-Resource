// Command ec2-worker reconciles one operator-approved EC2 instance with one owned VM.
package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ashirzad313/Cloud-Resource/internal/provider/aws"
	"github.com/ashirzad313/Cloud-Resource/internal/storage/postgres"
	"github.com/ashirzad313/Cloud-Resource/internal/vm"
	"github.com/jackc/pgx/v5"
)

func main() {
	var b vm.Binding
	flag.StringVar(&b.VMID, "vm", "", "owned VM UUID, also the CloudResourceVM tag value")
	flag.StringVar(&b.InstanceID, "instance", "", "existing Stockholm instance ID")
	control := flag.Bool("control", false, "allow pending API start/stop requests to change this instance")
	unlink := flag.Bool("unlink", false, "detach locally and reset to a stopped simulation; leaves AWS untouched")
	flag.Parse()
	b.Region = os.Getenv("AWS_REGION")
	if flag.NArg() != 0 || (*unlink && *control) || b.Validate() != nil {
		flag.Usage()
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, b, *control, *unlink); err != nil && ctx.Err() == nil {
		slog.Error("EC2 worker stopped", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, b vm.Binding, control, unlink bool) error {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		return errors.New("set DATABASE_URL or use scripts/ec2-worker.sh")
	}
	setup, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	conn, err := pgx.Connect(setup, url)
	if err != nil {
		return errors.New("cannot connect to PostgreSQL")
	}
	defer conn.Close(context.Background())
	b.Profile, err = vm.LoadProfile()
	if err != nil {
		return err
	}
	var stored vm.Profile
	if err = conn.QueryRow(setup, `SELECT CASE WHEN provider='simulated' THEN $2::jsonb ELSE profile END FROM virtual_machines
 WHERE id=$1::text::uuid AND (provider='simulated' OR management_mode='imported')`, b.VMID, b.Profile).Scan(&stored); err != nil {
		return errors.New("expected simulation or imported VM")
	}
	b.Profile = stored
	if !unlink && os.Getenv("AWS_PROFILE") != "cloud-resource" {
		return errors.New("expected cloud-resource")
	}
	store, err := postgres.LockEC2(setup, conn, b)
	if err != nil {
		return errors.New("cannot lock VM; check PostgreSQL and stop any other worker for this VM")
	}
	if unlink {
		if err := store.Unlink(setup); err != nil {
			return errors.New("cannot unlink this VM and instance pair")
		}
		slog.Info("Local link removed. Check EC2 separately for running instances and attached disks.")
		return nil
	}

	defer func() {
		cleanup, finish := context.WithTimeout(context.Background(), 3*time.Second)
		defer finish()
		if err := store.DisableControl(cleanup); err != nil {
			slog.Warn("Power requests will be disabled when the control lease expires")
		}
	}()
	client, err := aws.NewClientFromEnv(setup)
	if err != nil {
		return errors.New("check AWS_PROFILE, AWS_REGION and your temporary session")
	}
	if control {
		b.Account, err = client.Account(setup)
		if err != nil {
			return vm.ErrForbidden
		}
		store.SetAccount(b.Account)
	}
	cancel()
	worker := vm.EC2Worker{Control: control, Provider: client, Store: store}
	slog.Info("EC2 worker started", "region", b.Region, "control", control)
	var previous vm.LifecyclePlan
	failures := 0
	for ctx.Err() == nil {
		poll, done := context.WithTimeout(ctx, 12*time.Second)
		plan, err := worker.Sync(poll)
		done()
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			if errors.Is(err, vm.ErrNotFound) || errors.Is(err, vm.ErrConflict) {
				return errors.New("check VM ownership, Stockholm region, configured instance shape, stopped status and existing links")
			}
			if errors.Is(err, aws.ErrBinding) {
				return aws.ErrBinding
			}
			failures++
			if conn.IsClosed() || failures >= 6 {
				return errors.New("cannot sync; check database, instance ID, EC2 permissions and temporary session")
			}
			// Never log raw SDK or database errors, which may contain identity details.
			slog.Warn("EC2 sync failed; will recheck state", "attempt", failures)
		} else {
			if previous != plan || failures > 0 {
				slog.Info("VM sync", "status", plan.Status, "target", plan.Target,
					"dispatch", plan.Dispatch, "issue", plan.Issue)
			}
			previous, failures = plan, 0
			if plan.Status == vm.StatusTerminated {
				return nil
			}
		}

		select {
		case <-ctx.Done():
			return nil
		case <-time.After(time.Second * time.Duration(5<<min(failures, 2))):
		}
	}
	return nil
}
