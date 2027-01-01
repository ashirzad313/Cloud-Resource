// Command ec2-lab combines an authenticated exercise client and a one-VM worker.
// Each run is explicitly authorized for a disposable launch and its cleanup.
package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"regexp"
	"syscall"
	"time"

	"github.com/ashirzad313/Cloud-Resource/internal/provider/aws"
	"github.com/ashirzad313/Cloud-Resource/internal/storage/postgres"
	"github.com/ashirzad313/Cloud-Resource/internal/vm"
	"github.com/jackc/pgx/v5"
)

type session struct {
	account string
	api     api
	cloud   *aws.Client
	machine vm.VirtualMachine
	worker  vm.EC2Worker
	conn    *pgx.Conn
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	cleanup := len(args) == 2 && args[0] == "cleanup" &&
		regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`).MatchString(args[1])
	recoverLab := len(args) == 1 && args[0] == "recover"
	status := len(args) == 1 && args[0] == "status"
	if !cleanup && !recoverLab && !status && (len(args) != 1 || (args[0] != "run" && args[0] != "check")) {
		return errors.New("use scripts/ec2-lab.sh check | run | status | recover | cleanup VM_UUID")
	}
	if os.Getenv("AWS_PROFILE") != "cloud-resource" || os.Getenv("AWS_REGION") != vm.EC2Region {
		return errors.New("expected cloud-resource in Stockholm")
	}
	root, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	setup, cancel := context.WithTimeout(root, 90*time.Second)
	defer cancel()
	account, err := accountID(setup)
	if err != nil {
		return err
	}
	client, err := aws.NewClientFromEnv(setup)
	if err != nil {
		return errors.New("cannot initialize AWS SDK")
	}
	var spec aws.LaunchSpec
	if args[0] == "check" || args[0] == "run" {
		if err := checkPlan(setup); err != nil {
			return err
		}
		spec, err = client.LabSpec(setup, account)
		if err != nil {
			return fmt.Errorf("check Stockholm default network and eligible Amazon Linux image: %s", reason(err))
		}
		fmt.Println("Free plan check passed. Stockholm launch configuration resolved. No launch yet.")
		if args[0] == "check" {
			return nil
		}
	}
	s := session{cloud: client, account: account}
	if err := s.api.login(setup, os.Stdin); err != nil {
		return err
	}
	if os.Getenv("DATABASE_URL") == "" {
		return errors.New("use scripts/ec2-lab.sh to reach the local database")
	}
	s.conn, err = pgx.Connect(setup, os.Getenv("DATABASE_URL"))
	if err != nil {
		return errors.New("cannot connect to local database")
	}
	defer s.conn.Close(context.Background())
	if !status {
		if err := postgres.LockLab(setup, s.conn); err != nil {
			return errors.New("another lab may still be active; cannot acquire exclusive session")
		}
	}
	var me struct {
		ID string `json:"user_id"`
	}
	if err := s.api.request(setup, "/auth/me", "", nil, &me); err != nil {
		return err
	}
	id, err := postgres.PendingLab(setup, s.conn, me.ID, account)
	if err != nil {
		return err
	}
	if status || recoverLab {
		if id == "" {
			fmt.Println("No unfinished managed lab for this owner and AWS account.")
			return nil
		}
		fmt.Println("Pending cleanup for VM", id)
		if status {
			return nil
		}
	}
	if cleanup {
		id = args[1]
	}
	if cleanup || recoverLab {
		if err := s.api.request(setup, "/vms/"+id, "", nil, &s.machine); err != nil {
			return err
		}
		if err := postgres.CheckLaunch(setup, s.conn, s.machine, account); err != nil {
			return err
		}
		return s.cleanup()
	}
	if id != "" {
		return fmt.Errorf("VM %s needs cleanup; run bash scripts/ec2-lab.sh recover before launching", id)
	}
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return err
	}
	key := fmt.Sprintf("%x-%x-%x-%x-%x", nonce[:4], nonce[4:6], nonce[6:8], nonce[8:10], nonce[10:])
	if err := s.api.request(setup, "/vms/ec2", key, map[string]string{"name": "stockholm-lab"}, &s.machine); err != nil {
		return err
	}
	if !s.machine.EC2Managed || s.machine.Status != vm.StatusProvisioning {
		return errors.New("expected a fresh provisioning request")
	}
	if err := postgres.ClaimLaunch(setup, s.conn, s.machine, account); err != nil {
		return err
	}
	id = s.machine.ID
	fmt.Println("VM", id, "— if interrupted, run: bash scripts/ec2-lab.sh cleanup", id)
	active, finish := context.WithTimeout(root, 8*time.Minute)
	defer finish()
	instance, launchErr := client.Launch(active, id, spec)
	if launchErr != nil && aws.DefinitelyRejected(launchErr) {
		if err := postgres.RejectLaunch(setup, s.conn, id); err != nil {
			return errors.New("launch rejected; could not record rejection")
		}
		return fmt.Errorf("AWS refused launch: %s", reason(launchErr))
	}
	if launchErr != nil {
		fmt.Println("Launch outcome unknown. Searching by client token, with no second launch.")
	} else {
		fmt.Println("Instance", instance)
		err = s.exercise(active, instance)
	}
	// Always attempt cleanup, including on timeout, interrupt or lost reply.
	if cleanupErr := s.cleanup(); cleanupErr != nil {
		return fmt.Errorf("cleanup unconfirmed for VM %s: %w", id, cleanupErr)
	}
	if launchErr != nil {
		return errors.New("recovered an uncertain launch; power exercise incomplete")
	}
	return err
}

func reason(err error) string {
	var service interface{ ErrorCode() string }
	if errors.As(err, &service) {
		return service.ErrorCode()
	}
	return "check local connectivity, configuration and resource ownership"
}
