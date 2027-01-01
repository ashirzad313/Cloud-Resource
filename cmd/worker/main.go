// Command worker owns provisioning independently of the HTTP server.
// The default process has no AWS client. Live execution is host-only.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ashirzad313/Cloud-Resource/internal/provider/aws"
	"github.com/ashirzad313/Cloud-Resource/internal/provider/simulated"
	"github.com/ashirzad313/Cloud-Resource/internal/settings"
	"github.com/ashirzad313/Cloud-Resource/internal/storage/postgres"
	"github.com/ashirzad313/Cloud-Resource/internal/vm"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if err := run(ctx); err != nil && ctx.Err() == nil {
		slog.Error("worker stopped", "reason", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	live := flag.Bool("aws", false, "process approved operations for this AWS account")
	owner := flag.String("authorize", "", "issue one five-minute AWS permit to an owner UUID and exit")
	check := flag.Bool("check", false, "verify AWS eligibility and resolve a launch without creating resources")
	flag.Parse()
	if flag.NArg() != 0 || (*check && *owner != "") || (*live && (*check || *owner != "")) {
		return errors.New("choose only one worker mode")
	}
	setup, done := context.WithTimeout(ctx, 60*time.Second)
	defer done()
	var exec vm.Executor
	var profile vm.Profile
	if *live || *owner != "" || *check {
		if os.Getenv("AWS_PROFILE") != "cloud-resource" || os.Getenv("AWS_REGION") != vm.EC2Region {
			return errors.New("expected cloud-resource in Stockholm")
		}
		client, err := aws.NewClientFromEnv(setup)
		if err != nil {
			return errors.New("cannot load AWS session")
		}
		account, err := client.Account(setup)
		if err != nil {
			return errors.New("cannot verify AWS account")
		}
		exec.Account, exec.Provider = account, client
		if !*live {
			profile, err = vm.LoadProfile()
			if err != nil {
				return err
			}
			if _, err = client.Prepare(setup, vm.Operation{Account: account, Profile: profile}); err != nil {
				return errors.New("Free plan, profile or infrastructure check failed")
			}
			if *check {
				slog.Info("Preflight passed. No resources created.")
				return nil
			}
			fmt.Printf("Allow one %s in %s for %s and automatic termination after 15 minutes. Type RUN: ", profile.InstanceType, profile.Region, *owner)
			var confirm string
			if _, err = fmt.Scanln(&confirm); err != nil || confirm != "RUN" {
				return errors.New("authorization cancelled")
			}
		}
	}
	url, err := settings.Value("DATABASE_URL")
	if err != nil || url == "" {
		return errors.New("missing worker database configuration")
	}
	pool, err := pgxpool.New(setup, url)
	if err != nil {
		return errors.New("invalid database configuration")
	}
	defer pool.Close()
	if pool.Ping(setup) != nil {
		return errors.New("database unavailable")
	}
	repo := postgres.NewVMRepository(pool)
	if *owner != "" {
		if err := repo.Authorize(setup, *owner, exec.Account, profile); err != nil {
			return errors.New("cannot issue permit, check owner, permissions and outstanding work")
		}
		slog.Info("one launch authorized for five minutes")
		return nil
	}
	exec.Store = repo
	done()
	if !*live {
		exec.Provider = simulated.Provider{State: repo}
	}
	exec.Run(ctx)
	return nil
}
