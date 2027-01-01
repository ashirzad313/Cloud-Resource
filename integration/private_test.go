//go:build recovery

package integration_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/ashirzad313/Cloud-Resource/internal/auth"
	"github.com/ashirzad313/Cloud-Resource/internal/vm"
)

// Explicitly opt in via scripts/private-demo.sh drill. Never stop a container
// selected only by name or by an arbitrary API address.
func TestPrivateRestart(t *testing.T) {
	apiID, dbID := os.Getenv("DEMO_API_ID"), os.Getenv("DEMO_DB_ID")
	valid := regexp.MustCompile(`^[a-f0-9]{64}$`)
	if !valid.MatchString(apiID) || !valid.MatchString(dbID) {
		t.Fatal("expected full container IDs from the private Terraform state")
	}
	docker := func(args ...string) string {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, "docker", args...).Output()
		if err != nil {
			t.Fatalf("docker %s: %v", args[0], err)
		}
		return strings.TrimSpace(string(out))
	}
	if docker("inspect", "-f", `{{.Name}} {{index .Config.Labels "cloud-resource.exercise"}}`, apiID) != "/cloud-resource-private-api recovery" ||
		docker("port", apiID, "8080/tcp") != "127.0.0.1:18085" ||
		docker("inspect", "-f", "{{.Name}}", dbID) != "/cloud-resource-private-db" ||
		docker("port", dbID) != "" {
		t.Fatal("refusing to interrupt an unexpected deployment")
	}

	const base = "http://127.0.0.1:18085"
	client := http.Client{Timeout: 4 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	var token auth.AccessToken
	call := func(method, path string, body any, status int, dest any) {
		t.Helper()
		var data []byte
		if body != nil {
			var err error
			data, err = json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
		}
		req, err := http.NewRequestWithContext(t.Context(), method, base+path, bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		if token.AccessToken != "" {
			req.Header.Set("Authorization", "Bearer "+token.AccessToken)
		}
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		if res.StatusCode != status {
			t.Fatalf("%s %s: HTTP %d, want %d", method, path, res.StatusCode, status)
		}
		if dest != nil {
			if err := json.NewDecoder(res.Body).Decode(dest); err != nil {
				t.Fatal(err)
			}
		} else {
			io.Copy(io.Discard, res.Body)
		}
	}

	user := map[string]string{"email": rand.Text() + "@demo.test", "password": rand.Text()}
	call("POST", "/auth/register", user, 201, nil)
	call("POST", "/auth/login", user, 200, &token)
	var machine vm.VirtualMachine
	call("POST", "/vms", map[string]any{
		"name": "restart-test", "region": vm.EC2Region, "cpu_cores": 2, "memory_mb": 1024,
	}, 201, &machine)
	if machine.EC2Managed || machine.EC2InstanceID != nil || !regexp.MustCompile(`^[0-9a-f-]{36}$`).MatchString(machine.ID) {
		t.Fatal("expected a disposable simulated VM")
	}
	path := "/vms/" + machine.ID
	call("POST", path+"/start", nil, 202, &machine)
	if machine.Status != "starting" {
		t.Fatal("missing accepted transition")
	}
	t.Log("202 Accepted. Interrupting the API and worker before completion.")
	docker("kill", "--signal=KILL", apiID)
	restarted := false
	defer func() {
		if !restarted {
			exec.Command("docker", "start", apiID).Run()
		}
	}()

	stored := docker("exec", dbID, "psql", "-U", "cloud_resource", "-d", "cloud_resource", "-Atc",
		"SELECT status FROM virtual_machines WHERE id='"+machine.ID+"' AND ec2_instance_id IS NULL")
	if stored != "starting" {
		t.Fatalf("expected durable starting state, got %q", stored)
	}
	t.Log("PostgreSQL still holds starting. Restarting without replaying POST /start.")
	docker("start", apiID)
	restarted = true
	deadline := time.Now().Add(time.Minute)
	for {
		if time.Now().After(deadline) {
			t.Fatal("API did not recover")
		}
		res, err := client.Get(base + "/ready")
		if err == nil {
			res.Body.Close()
			if res.StatusCode == http.StatusOK {
				break
			}
		}
		time.Sleep(300 * time.Millisecond)
	}
	for time.Now().Before(deadline) {
		call("GET", path, nil, 200, &machine)
		if machine.Status == "running" {
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	var events []vm.Event
	call("GET", path+"/events", nil, 200, &events)
	if machine.Status != "running" || len(events) != 2 ||
		events[0].FromStatus != "stopped" || events[0].ToStatus != "starting" ||
		events[1].FromStatus != "starting" || events[1].ToStatus != "running" {
		t.Fatalf("unexpected recovery: status=%s, events=%v", machine.Status, events)
	}
	t.Log("Recovered running. Two events, one start request, no AWS calls.")
}
