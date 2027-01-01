package integration_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/ashirzad313/Cloud-Resource/internal/auth"
	"github.com/ashirzad313/Cloud-Resource/internal/httpapi"
	"github.com/ashirzad313/Cloud-Resource/internal/provider/aws"
	"github.com/ashirzad313/Cloud-Resource/internal/provider/simulated"
	"github.com/ashirzad313/Cloud-Resource/internal/storage/postgres"
	"github.com/ashirzad313/Cloud-Resource/internal/vm"
	sdk "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// The real SDK serializes and decodes each request. This transport never opens a socket.
type ec2Transport struct {
	tag, state string
	shape      vm.Profile
	writes     []string
}

const instanceID = "i-0123456789abcdef0"

func (e *ec2Transport) Do(req *http.Request) (*http.Response, error) {
	if res := safetyResponse(req, e.shape); res != nil {
		return res, nil
	}
	defer req.Body.Close()
	if err := req.ParseForm(); err != nil {
		return nil, err
	}
	if req.Form.Get("InstanceId.1") != instanceID || req.Form.Get("InstanceId.2") != "" {
		return nil, errors.New("expected exactly one EC2 instance")
	}
	action := req.Form.Get("Action")
	var result string
	switch action {
	case "DescribeInstances":
		result = fmt.Sprintf(`<reservationSet><item><instancesSet><item>
			<instanceId>%s</instanceId><instanceType>%s</instanceType>
			<instanceState><name>%s</name></instanceState>
			<tagSet><item><key>CloudResourceVM</key><value>%s</value></item></tagSet>
			</item></instancesSet></item></reservationSet>`, instanceID, e.shape.InstanceType, e.state, e.tag)
	case "StartInstances", "StopInstances":
		e.writes = append(e.writes, action)
		result = "<instancesSet/>"
	default:
		return nil, fmt.Errorf("unexpected EC2 action %q", action)
	}
	body := fmt.Sprintf(`<%sResponse xmlns="http://ec2.amazonaws.com/doc/2016-11-15/">%s</%sResponse>`, action, result, action)
	return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
}

func profile(t *testing.T) vm.Profile {
	t.Helper()
	t.Setenv("PROVISIONING_CONFIG", "../config/provisioning.json")
	p, err := vm.LoadProfile()
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestPowerRechecksBinding(t *testing.T) {
	b := vm.Binding{
		VMID: "12345678-0000-4000-8000-0123456789ab", InstanceID: instanceID, Region: vm.EC2Region, Profile: profile(t),
	}
	fake := &ec2Transport{shape: profile(t), tag: b.VMID, state: "stopped"}
	cfg := sdk.Config{Credentials: sdk.AnonymousCredentials{}, HTTPClient: fake}
	if _, err := aws.NewClient(cfg).Observe(t.Context(), b); err == nil {
		t.Fatal("client without a matching region should reject the binding")
	}
	cfg.Region = b.Region
	client := aws.NewClient(cfg)
	if state, err := client.Observe(t.Context(), b); err != nil || state != "stopped" {
		t.Fatalf("initial observation: %q, %v", state, err)
	}
	fake.tag = "reassigned"
	if err := client.SetPower(t.Context(), b, vm.StatusRunning); !errors.Is(err, aws.ErrBinding) || len(fake.writes) != 0 {
		t.Fatalf("expected a fresh tag check before dispatch, got %v, writes %v", err, fake.writes)
	}
}

type apiRequest func(token, method, path, body string, status int, dest any)

func testAPI(t *testing.T, pool *pgxpool.Pool, repo *postgres.VMRepository) (apiRequest, string, string) {
	t.Helper()
	tokens, err := auth.NewTokenManager(strings.Repeat("ab", 32))
	if err != nil {
		t.Fatal(err)
	}
	users := auth.NewService(postgres.NewUserRepository(pool), tokens)
	router := httpapi.NewRouter(pool, vm.NewService(repo, profile(t)), users, tokens, slog.New(slog.NewTextHandler(io.Discard, nil)))
	request := func(token, method, path, body string, status int, dest any) {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		if path == "/vms" && method == "POST" {
			r.Header.Set("Idempotency-Key", "cc310aad-85a5-4e16-9fd0-123456789012")
		}
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s: got %d, want %d", method, path, w.Code, status)
		}
		if dest != nil {
			if err := json.Unmarshal(w.Body.Bytes(), dest); err != nil {
				t.Fatal(err)
			}
		}
	}
	login := func(email string) string {
		t.Helper()
		data := fmt.Sprintf(`{"email":"%s","password":"integration-test-only"}`, email)
		request("", "POST", "/auth/register", data, 201, nil)
		var token auth.AccessToken
		request("", "POST", "/auth/login", data, 200, &token)
		return token.AccessToken
	}
	owner, other := login("owner@example.test"), login("other@example.test")
	return request, owner, other
}

func TestEC2Lifecycle(t *testing.T) {
	pool, connect := newDatabase(t)
	ctx := t.Context()
	repo := postgres.NewVMRepository(pool)
	request, owner, other := testAPI(t, pool, repo)
	var machine vm.VirtualMachine
	const create = `{"name":"lab"}`
	request(owner, "POST", "/vms", create, 202, &machine)
	sim := vm.Executor{Provider: simulated.Provider{State: repo}, Store: repo}
	tick := func() {
		t.Helper()
		if _, err := pool.Exec(ctx, "UPDATE provisioning_operations SET next_attempt=now()"); err != nil {
			t.Fatal(err)
		}
		if err := sim.Step(ctx); err != nil {
			t.Fatal(err)
		}
	}
	tick()
	request(owner, "POST", "/vms/"+machine.ID+"/stop", "", 202, nil)
	tick()
	tick()
	path := "/vms/" + machine.ID
	get := func() vm.VirtualMachine {
		t.Helper()
		var result vm.VirtualMachine
		request(owner, "GET", path, "", 200, &result)
		return result
	}
	link := vm.Binding{VMID: machine.ID, InstanceID: instanceID, Region: vm.EC2Region, Profile: profile(t), Account: account}
	fake := &ec2Transport{shape: profile(t), tag: machine.ID, state: "stopped"}
	client := aws.NewClient(sdk.Config{
		Region: vm.EC2Region, Credentials: sdk.AnonymousCredentials{}, HTTPClient: fake,
	})
	lock := func(conn *pgx.Conn) *postgres.EC2Store {
		t.Helper()
		store, err := postgres.LockEC2(ctx, conn, link)
		if err != nil {
			t.Fatal(err)
		}
		return store
	}
	conn := connect()
	store := lock(conn)
	worker := vm.EC2Worker{Provider: client, Store: store}
	poll := func(want string) {
		t.Helper()
		plan, err := worker.Sync(ctx)
		if err != nil || plan.Status != want || get().Status != want {
			t.Fatalf("sync: got %+v, %v; want %s", plan, err, want)
		}
	}
	poll("stopped")
	if _, err := postgres.LockEC2(ctx, connect(), link); !errors.Is(err, vm.ErrConflict) {
		t.Fatal("concurrent worker acquired the same VM")
	}
	request(owner, "POST", path+"/start", "", 409, nil)
	request(owner, "DELETE", path, "", 409, nil)
	request(owner, "POST", path+"/terminate", fmt.Sprintf(`{"confirm":"%s"}`, machine.ID), 409, nil)
	worker.Control = true
	poll("stopped")
	request("", "POST", path+"/start", "", 401, nil)
	request(other, "POST", path+"/start", "", 404, nil)
	request(other, "GET", path, "", 404, nil)
	request(owner, "POST", path+"/start", "", 202, nil)
	request(owner, "POST", path+"/start", "", 409, nil)
	if op, err := repo.Claim(ctx, vm.Simulated, ""); err != nil || op != nil {
		t.Fatal("simulator claimed EC2")
	}
	t.Log("Owner start accepted. Simulation, cross-owner access and duplicate start prevented.")
	fake.tag = "different-vm"
	if _, err := worker.Sync(ctx); !errors.Is(err, aws.ErrBinding) || len(fake.writes) != 0 {
		t.Fatal("binding mismatch should prevent all writes")
	}
	fake.tag = machine.ID
	poll("starting")
	poll("starting")
	if err := conn.Close(ctx); err != nil {
		t.Fatal(err)
	}
	store = lock(connect())
	worker.Store = store
	fake.state = "pending"
	poll("starting")
	actual := get()
	if actual.EC2State == nil || *actual.EC2State != "pending" || actual.EC2Target == nil || *actual.EC2Target != "running" {
		t.Fatalf("lost desired or observed state: %+v", actual)
	}
	fake.state = "running"
	poll("running")
	poll("running")
	t.Log("Restarted worker observed pending, then running. One start was sent.")
	request(owner, "POST", path+"/stop", "", 202, nil)
	poll("stopping")
	fake.state = "stopping"
	poll("stopping")
	fake.state = "stopped"
	poll("stopped")
	if !slices.Equal(fake.writes, []string{"StartInstances", "StopInstances"}) {
		t.Fatalf("unexpected writes: %v", fake.writes)
	}
	var events []vm.Event
	request(owner, "GET", path+"/events", "", 200, &events)
	if len(events) != 7 || events[4].Source == nil || *events[4].Source != "ec2" || events[6].ToStatus != "stopped" {
		t.Fatalf("unexpected history: %+v", events)
	}
	t.Log("Start and stop confirmed. Four power transitions after provisioning and stop, no duplicates.")
	if err := store.DisableControl(ctx); err != nil {
		t.Fatal(err)
	}
	request(owner, "POST", path+"/start", "", 409, nil)
	worker.Control = false
	fake.state = "running"
	poll("running")
	fake.state = "shutting-down"
	poll("terminating")
	fake.state = "terminated"
	poll("terminated")
	if err := store.Unlink(ctx); err != nil {
		t.Fatal(err)
	}
	if v := get(); v.EC2InstanceID != nil || v.Status != "stopped" {
		t.Fatal("unlink did not restore simulation")
	}
	request(owner, "POST", path+"/start", "", 202, nil)
	tick()
	tick()
	if get().Status != vm.StatusRunning {
		t.Fatal("simulation did not resume")
	}
	t.Log("Observed external changes. Local unlink restored the simulator.")
}
