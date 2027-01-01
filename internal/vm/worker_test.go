package vm

import (
	"context"
	"testing"
	"time"
)

type blockingStore struct {
	Operations
	entered chan struct{}
}

func (b blockingStore) Claim(ctx context.Context, _, _ string) (*Operation, error) {
	close(b.entered)
	<-ctx.Done()
	return nil, ctx.Err()
}

type testProvider struct{ Provisioner }

func (testProvider) Name() string { return Simulated }

func TestWorkerStopsWhileProcessing(t *testing.T) {
	entered := make(chan struct{})
	worker := Executor{Store: blockingStore{entered: entered}, Provider: testProvider{}}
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
