package main

import (
	"testing"
	"time"
)

func TestPlanGate(t *testing.T) {
	now := time.Now()
	p := plan{Type: "FREE", Status: "ACTIVE", Expires: now.Add(24 * time.Hour)}
	p.Credits.Amount = 20
	if !p.allowed(now) {
		t.Fatal("expected valid Free plan")
	}
	for _, alter := range []func(*plan){
		func(p *plan) { p.Type = "PAID" },
		func(p *plan) { p.Status = "EXPIRED" },
		func(p *plan) { p.Expires = now.Add(time.Minute) },
		func(p *plan) { p.Credits.Amount = 0 },
		func(p *plan) { *p = plan{} },
	} {
		test := p
		alter(&test)
		if test.allowed(now) {
			t.Fatal("unsafe or unverifiable plan admitted")
		}
	}
}
