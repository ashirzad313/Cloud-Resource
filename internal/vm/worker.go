package vm

import (
	"context"
	"log/slog"
	"time"
)

// Completion describes one committed simulated lifecycle transition.
type Completion struct {
	ID   string
	From string
	To   string
}

// PendingCompleter is the small storage contract needed by the worker.
type PendingCompleter interface {
	CompletePending(context.Context, int32) ([]Completion, error)
}

type Worker struct {
	repository PendingCompleter
}

func NewWorker(repository PendingCompleter) *Worker {
	return &Worker{repository: repository}
}

const (
	pollInterval            = time.Second
	simulationSeconds int32 = 8
)

// Run processes pending operations independently of HTTP requests.
// The caller owns the worker's context.
func (w *Worker) Run(ctx context.Context) {
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()

	slog.Info("VM lifecycle worker started", "component", "vm_worker")
	defer slog.Info("VM lifecycle worker stopped", "component", "vm_worker")

	// Also recover eligible work immediately after startup.
	w.process(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.process(ctx)
		}
	}
}

func (w *Worker) process(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}

	queryCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	completed, err := w.repository.CompletePending(queryCtx, simulationSeconds)
	if err != nil {
		if ctx.Err() == nil {
			reason := "storage_error"
			if queryCtx.Err() == context.DeadlineExceeded {
				reason = "query_timeout"
			}
			// Do not log raw storage errors, which may contain sensitive SQL details.
			slog.Error("VM lifecycle worker failed", "component", "vm_worker", "reason", reason)
		}
		return
	}

	for _, transition := range completed {
		slog.Info("VM lifecycle transition completed",
			"component", "vm_worker",
			"vm_id", transition.ID,
			"from_status", transition.From,
			"to_status", transition.To,
		)
	}
}
