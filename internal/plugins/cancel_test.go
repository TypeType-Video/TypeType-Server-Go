package plugins

import (
	"context"
	"testing"
	"time"
)

func TestViewerCancellingSearchesNeverPausesThePlugin(t *testing.T) {
	mod := loadFixture(t, testRuntime(Limits{CallTime: 3 * time.Second}), "good", nil)
	p := newPlugin(FirstServiceID, mod, nil, quiet)
	for i := range breakerFailures + 2 {
		ctx, cancel := context.WithCancel(context.Background())
		time.AfterFunc(100*time.Millisecond, cancel)
		_, err := p.Search(ctx, "loop", "")
		if err == nil || err.Source != SourceCaller {
			t.Fatalf("call %d: got %+v, want a caller cancellation", i, err)
		}
	}
	if state, _ := p.breaker.snapshot(time.Now()); state != CircuitClosed {
		t.Fatalf("breaker %s after cancelled searches, want closed", state)
	}
	if page, err := p.Search(context.Background(), "hello", ""); err != nil || len(page.Items) != 2 {
		t.Fatalf("search after cancellations: %v", err)
	}
}

func TestAbandonedCallKeepsTheBreakerCount(t *testing.T) {
	b := newBreaker()
	now := time.Now()
	for range breakerFailures - 1 {
		b.done(now, true)
	}
	b.abandon()
	b.done(now, true)
	if state, _ := b.snapshot(now); state != CircuitOpen {
		t.Fatalf("breaker %s, want open: an abandoned call must not reset the failures", state)
	}
}

func TestAbandonedProbeLetsTheNextOneRun(t *testing.T) {
	b := newBreaker()
	now := time.Now()
	for range breakerFailures {
		b.done(now, true)
	}
	later := now.Add(breakerCooldown)
	if !b.allow(later) {
		t.Fatal("no probe after the cooldown")
	}
	b.abandon()
	if state, _ := b.snapshot(later); state != CircuitHalfOpen {
		t.Fatalf("breaker %s, want half open: an abandoned probe proves nothing", state)
	}
	if !b.allow(later) {
		t.Fatal("an abandoned probe blocks the next one")
	}
}
