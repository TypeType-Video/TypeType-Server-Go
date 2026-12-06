package api

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"sync"
	"testing"
	"time"
)

// fakeChecks answers every probe from verdicts keyed "video@ms"; a key missing is a refusal. Renewing the session
// switches to the next verdicts, if any.
type fakeChecks struct {
	mu       sync.Mutex
	verdicts []map[string]bool
	probes   []string
	renewals int
}

func (f *fakeChecks) probe(_ context.Context, videoID string, atMs int64) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	key := fmt.Sprintf("%s@%d", videoID, atMs)
	f.probes = append(f.probes, key)
	return f.verdicts[min(f.renewals, len(f.verdicts)-1)][key]
}

func (f *fakeChecks) renew(context.Context, string) {
	f.mu.Lock()
	f.renewals++
	f.mu.Unlock()
}

func (f *fakeChecks) seen() ([]string, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.probes), f.renewals
}

func testAcceptance(f *fakeChecks, last string) *acceptance {
	s := &Server{Log: slog.New(slog.NewTextHandler(io.Discard, nil)), refusals: newRefusals()}
	a := &acceptance{s: s, tries: 1, probe: f.probe, renew: f.renew, lastVideo: last}
	return a
}

func waitIdle(t *testing.T, a *acceptance) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for a.running.Load() {
		if time.Now().After(deadline) {
			t.Fatal("recovery still running")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestSessionIsKeptOnlyWhenTheRefusedVideoPlaysWhereItWasRefused(t *testing.T) {
	f := &fakeChecks{verdicts: []map[string]bool{
		{"bbb@120000": true},
		{"bbb@120000": true, "mono@100593": true},
	}}
	a := testAcceptance(f, "bbb")

	kept := a.recover("sabr_upstream_refused", "bbb", refusedAt{"mono", 100593})

	probes, renewals := f.seen()
	if kept || renewals != 1 {
		t.Fatalf("kept=%v renewals=%d, want the session replaced once", kept, renewals)
	}
	want := []string{"bbb@120000", "mono@100593", "bbb@120000", "mono@100593"}
	if !slices.Equal(probes, want) {
		t.Fatalf("probes %v, want %v", probes, want)
	}
}

func TestSessionIsKeptWhenBothVideosPlay(t *testing.T) {
	f := &fakeChecks{verdicts: []map[string]bool{{"bbb@120000": true, "mono@100593": true}}}
	a := testAcceptance(f, "bbb")

	if !a.recover("sabr_upstream_refused", "bbb", refusedAt{"mono", 100593}) {
		t.Fatal("session not kept")
	}
	if _, renewals := f.seen(); renewals != 0 {
		t.Fatalf("renewed %d times, want none", renewals)
	}
}

func TestRefusalNearTheStartIsCheckedTwoMinutesIn(t *testing.T) {
	f := &fakeChecks{verdicts: []map[string]bool{{"bbb@120000": true, "mono@120000": true}}}
	a := testAcceptance(f, "bbb")

	a.recover("sabr_upstream_refused", "bbb", refusedAt{"mono", 3000})
	a.recover("sabr_upstream_refused", "bbb", refusedAt{"bbb", 3000})

	probes, _ := f.seen()
	want := []string{"bbb@120000", "mono@120000", "bbb@120000"}
	if !slices.Equal(probes, want) {
		t.Fatalf("probes %v, want %v", probes, want)
	}
}

func TestRefusalRightAfterAKeptSessionStartsAnotherRecovery(t *testing.T) {
	f := &fakeChecks{verdicts: []map[string]bool{{"bbb@120000": true, "mono@100593": true, "other@60000": true}}}
	a := testAcceptance(f, "bbb")

	a.onHold("sabr_upstream_refused", refusedAt{"mono", 100593})
	waitIdle(t, a)
	a.onHold("sabr_upstream_refused", refusedAt{"other", 60000})
	waitIdle(t, a)

	probes, _ := f.seen()
	if !slices.Contains(probes, "other@60000") {
		t.Fatalf("second refusal not checked: %v", probes)
	}
}

func TestRefusalRightAfterAReplacedSessionWaits(t *testing.T) {
	f := &fakeChecks{verdicts: []map[string]bool{
		{"bbb@120000": true},
		{"bbb@120000": true, "mono@100593": true},
	}}
	a := testAcceptance(f, "bbb")

	a.onHold("sabr_upstream_refused", refusedAt{"mono", 100593})
	waitIdle(t, a)
	before, _ := f.seen()
	a.onHold("sabr_upstream_refused", refusedAt{"other", 60000})
	waitIdle(t, a)

	if after, _ := f.seen(); len(after) != len(before) {
		t.Fatalf("a refusal within the rest started a recovery: %v", after[len(before):])
	}
}
