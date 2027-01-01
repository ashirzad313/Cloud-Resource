package vm

import (
	"context"
	"log/slog"
	"time"
)

// Run polls only this provider's partition. The caller owns cancellation.
func (w Executor) Run(ctx context.Context) {
	slog.Info("provisioning worker ready", "provider", w.Provider.Name())
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for ctx.Err() == nil {
		step, cancel := context.WithTimeout(ctx, 75*time.Second)
		err := w.Step(step)
		cancel()
		if err != nil && ctx.Err() == nil {
			slog.Warn("operation interrupted, retrying after lease recovery", "provider", w.Provider.Name())
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
