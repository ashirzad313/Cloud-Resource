package integration_test

import (
	"context"
	"crypto/rand"
	"net"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/ashirzad313/Cloud-Resource/migrations"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Always use an isolated database, even if DATABASE_URL is set for development.
func newDatabase(t *testing.T) (*pgxpool.Pool, func() *pgx.Conn) {
	t.Helper()
	return testDatabase(t, nil)
}

func testDatabase(t *testing.T, seed func(*pgxpool.Pool)) (*pgxpool.Pool, func() *pgx.Conn) {
	t.Helper()
	if testing.Short() {
		t.Skip("requires Docker")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	var dsn string
	if os.Getenv("TEST_LOCAL_POSTGRES") == "1" && os.Getenv("GITHUB_ACTIONS") != "true" {
		// Isolated local cluster with a random password. Never accept a database URL from the caller.
		dir, err := os.MkdirTemp("", "pg")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.RemoveAll(dir) })
		data := dir + "/data"
		run := func(command string, args ...string) {
			t.Helper()
			if out, err := exec.Command(command, args...).CombinedOutput(); err != nil {
				t.Fatalf("%s: %v %s", command, err, out)
			}
		}
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		_, port, _ := net.SplitHostPort(listener.Addr().String())
		listener.Close()
		password := rand.Text()
		if err := os.WriteFile(dir+"/password", []byte(password), 0600); err != nil {
			t.Fatal(err)
		}
		run("initdb", "-D", data, "-U", "postgres", "-A", "scram-sha-256", "--pwfile="+dir+"/password", "-E", "UTF8", "--no-locale")
		run("pg_ctl", "-D", data, "-l", dir+"/log", "-o", "-c listen_addresses=127.0.0.1 -c unix_socket_directories= -p "+port, "-w", "start")
		t.Cleanup(func() { run("pg_ctl", "-D", data, "-m", "immediate", "-w", "stop") })
		dsn = "postgres://postgres:" + password + "@127.0.0.1:" + port + "/postgres?sslmode=disable"
	} else {
		if err := exec.CommandContext(ctx, "docker", "info").Run(); err != nil {
			if os.Getenv("GITHUB_ACTIONS") == "true" {
				t.Fatal("Docker is required for CI integration tests")
			}
			t.Skip("start Docker to run the EC2 integration test")
		}
		password := rand.Text()
		cmd := exec.CommandContext(ctx, "docker", "run", "--rm", "-d", "-p", "127.0.0.1::5432",
			"-e", "POSTGRES_PASSWORD", "postgres:17-alpine")
		cmd.Env = append(os.Environ(), "POSTGRES_PASSWORD="+password)
		cmd.Stderr = os.Stderr
		out, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}
		container := strings.TrimSpace(string(out))
		t.Cleanup(func() {
			cleanup, finish := context.WithTimeout(context.Background(), 20*time.Second)
			defer finish()
			if err := exec.CommandContext(cleanup, "docker", "rm", "-f", container).Run(); err != nil {
				t.Errorf("remove test database container: %v", err)
			}
		})
		out, err = exec.CommandContext(ctx, "docker", "port", container, "5432/tcp").Output()
		address := strings.TrimSpace(string(out))
		if err != nil || !regexp.MustCompile(`^127\.0\.0\.1:[0-9]+$`).MatchString(address) {
			t.Fatal("expected a loopback-only database port")
		}
		dsn = "postgres://postgres:" + password + "@" + address + "/postgres?sslmode=disable"
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal("cannot create test database pool")
	}
	t.Cleanup(pool.Close)
	for pool.Ping(ctx) != nil {
		if ctx.Err() != nil {
			t.Fatal("test database did not start")
		}
		time.Sleep(200 * time.Millisecond)
	}
	if seed != nil {
		seed(pool)
	}
	if _, err := migrations.Apply(ctx, pool); err != nil {
		t.Fatal(err)
	}
	return pool, func() *pgx.Conn {
		t.Helper()
		conn, err := pgx.Connect(t.Context(), dsn)
		if err != nil {
			t.Fatal("connect test worker")
		}
		t.Cleanup(func() { conn.Close(context.Background()) })
		return conn
	}
}
