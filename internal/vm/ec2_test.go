package vm

import (
	"testing"
	"time"
)

func TestPlanLifecycle(t *testing.T) {
	tests := []struct {
		name, state, target string
		age, since          time.Duration
		attempts            int
		control             bool
		want                LifecyclePlan
	}{
		{"external start", "pending", "", 0, 0, 0, false, LifecyclePlan{Status: StatusStarting}},
		{"external stop", "stopping", "", 0, 0, 0, false, LifecyclePlan{Status: StatusStopping}},
		{"start", "stopped", "running", 0, 0, 0, true, LifecyclePlan{Status: StatusStarting, Target: StatusRunning, Dispatch: true}},
		{"stop", "running", "stopped", 0, 0, 0, true, LifecyclePlan{Status: StatusStopping, Target: StatusStopped, Dispatch: true}},
		{"read only", "running", "stopped", 0, 0, 0, false, LifecyclePlan{Status: StatusStopping, Target: StatusStopped}},
		{"slow start", "pending", "running", time.Minute, time.Minute, 1, true, LifecyclePlan{Status: StatusStarting, Target: StatusRunning}},
		{"stale read", "stopped", "running", time.Second, time.Second, 1, true, LifecyclePlan{Status: StatusStarting, Target: StatusRunning}},
		{"retry", "stopped", "running", time.Minute, time.Minute, 1, true, LifecyclePlan{Status: StatusStarting, Target: StatusRunning, Dispatch: true}},
		{"limit", "stopped", "running", 2 * time.Minute, time.Minute, 3, true, LifecyclePlan{Status: StatusStarting, Target: StatusRunning}},
		{"expired", "stopped", "running", 5 * time.Minute, time.Minute, 1, true, LifecyclePlan{Status: StatusStopped, Issue: "request_expired"}},
		{"recovered", "running", "running", time.Hour, time.Hour, 1, true, LifecyclePlan{Status: StatusRunning}},
		{"terminating", "shutting-down", "running", 0, 0, 0, true, LifecyclePlan{Status: StatusTerminating, Issue: "instance_terminating"}},
		{"terminal", "terminated", "", 0, 0, 0, true, LifecyclePlan{Status: StatusTerminated}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := PlanLifecycle(tc.state, tc.target, tc.age, tc.since, tc.attempts, tc.control)
			if err != nil || got != tc.want {
				t.Fatalf("got %+v (%v), want %+v", got, err, tc.want)
			}
		})
	}
	if _, err := PlanLifecycle("unavailable", StatusRunning, 0, 0, 0, true); err == nil {
		t.Fatal("unknown observations must fail closed")
	}
}
