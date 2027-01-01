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
	workerID := os.Getenv("DEMO_WORKER_ID")
	apiID, dbID := os.Getenv("DEMO_API_ID"), os.Getenv("DEMO_DB_ID")
	valid := regexp.MustCompile(`^[a-f0-9]{64}$`)
	if !valid.MatchString(workerID) || !valid.MatchString(apiID) || !valid.MatchString(dbID) {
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
		docker("inspect", "-f", `{{.Name}} {{index .Config.Labels "cloud-resource.exercise"}}`, workerID) != "/cloud-resource-private-worker recovery" ||
		docker("port", workerID) != "" || docker("port", dbID) != "" {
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
		if path == "/vms" && method == "POST" {
			req.Header.Set("Idempotency-Key", "76ff96a2-78ad-44bc-a1dc-290955f5f69b")
		}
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
	// The API accepts work with the worker offline. Neither client replay nor
	// a second HTTP call should be required, even if the API also dies.
	docker("kill", "--signal=KILL", workerID)
	defer func() { exec.Command("docker", "start", workerID).Run() }()
	var machine vm.VirtualMachine
	call("POST", "/vms", map[string]string{"name": "restart-test", "provider": "simulated"}, 202, &machine)
	if machine.Provider != vm.Simulated || machine.Status != vm.StatusProvisioning || !regexp.MustCompile(`^[0-9a-f-]{36}$`).MatchString(machine.ID) {
		t.Fatal("expected queued simulation")
	}
	path := "/vms/" + machine.ID
	docker("kill", "--signal=KILL", apiID)
	defer func() { exec.Command("docker", "start", apiID).Run() }()
	phase := docker("exec", dbID, "psql", "-U", "cloud_resource", "-d", "cloud_resource", "-Atc", "SELECT phase FROM provisioning_operations WHERE vm_id='"+machine.ID+"'")
	if phase != "queued" {
		t.Fatal("missing durable queue entry")
	}
	docker("start", workerID)
	deadline := time.Now().Add(45 * time.Second)
	for docker("exec", dbID, "psql", "-U", "cloud_resource", "-d", "cloud_resource", "-Atc", "SELECT status FROM virtual_machines WHERE id='"+machine.ID+"'") != "running" {
		if time.Now().After(deadline) {
			t.Fatal("independent worker failed to recover")
		}
		time.Sleep(500 * time.Millisecond)
	}
	t.Log("Worker recovered the queued VM with the API offline")
	docker("start", apiID)
	deadline = time.Now().Add(time.Minute)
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
	if machine.Status != "running" || len(events) != 1 || events[0].FromStatus != "provisioning" || events[0].ToStatus != "running" {
		t.Fatalf("unexpected recovery %v", events)
	}
	t.Log("One committed lifecycle event. No AWS calls.")
}
