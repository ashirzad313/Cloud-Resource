package vm

import (
	"context"
	"log"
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
	pollInterval           = time.Second
	simulationSeconds int32 = 8
)

// Run processes pending operations independently of HTTP requests.
// The caller owns the worker's context.
func (w *Worker) Run(ctx context.Context) {
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()

	log.Println("VM lifecycle worker started")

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
	queryCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	completed, err := w.repository.CompletePending(queryCtx, simulationSeconds)
	if err != nil {
		if ctx.Err() == nil {
			log.Printf("VM lifecycle worker: %v", err)
		}
		return
	}

	for _, transition := range completed {
		log.Printf("VM %s: %s -> %s", transition.ID, transition.From, transition.To)
	}
}
