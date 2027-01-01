package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/ashirzad313/Cloud-Resource/internal/vm"
)

func (h vmHandler) provision(w http.ResponseWriter, r *http.Request) {
	var body vm.CreateInput
	if !readJSON(w, r, &body, 4096, "name", "provider", "region", "cpu_cores", "memory_mb") {
		return
	}
	if len(r.Header.Values("Idempotency-Key")) != 1 {
		writeError(w, 400, codeInvalidInput, "provide one Idempotency-Key")
		return
	}
	h.managedAction(w, r, func(ctx context.Context, owner string) (vm.VirtualMachine, error) {
		return h.service.Provision(ctx, owner, r.Header.Get("Idempotency-Key"), body)
	})
}

func (h vmHandler) terminate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Confirm string `json:"confirm"`
	}
	if !readJSON(w, r, &body, 4096, "confirm") {
		return
	}
	h.managedAction(w, r, func(ctx context.Context, owner string) (vm.VirtualMachine, error) {
		return h.service.Terminate(ctx, owner, r.PathValue("id"), body.Confirm)
	})
}

func (h vmHandler) managedAction(w http.ResponseWriter, r *http.Request, action func(context.Context, string) (vm.VirtualMachine, error)) {
	owner, ok := userIDFromContext(r.Context())
	if !ok {
		writeUnauthorized(w)
		return
	}
	if h.service == nil {
		writeError(w, http.StatusServiceUnavailable, codeUnavailable, "database not configured")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	machine, err := action(ctx, owner)
	if err != nil {
		writeVMError(w, ctx, err)
		return
	}
	w.Header().Set("Location", "/vms/"+machine.ID)
	writeJSON(w, http.StatusAccepted, machine)
}
