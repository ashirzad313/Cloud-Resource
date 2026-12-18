package vm

import (
	"context"
	"testing"
	"time"
)

type blockingCompleter struct {
	entered chan struct{}
}

func (b blockingCompleter) CompletePending(ctx context.Context, _ int32) ([]Completion, error) {
	close(b.entered)
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestWorkerStopsWhileProcessing(t *testing.T) {
	entered := make(chan struct{})
	worker := NewWorker(blockingCompleter{entered: entered})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		worker.Run(ctx)
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("worker did not begin pending operation")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("worker did not stop after cancellation")
	}
}
