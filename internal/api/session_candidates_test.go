package api

import (
	"slices"
	"testing"
	"time"
)

func TestOnlyTheFirstAcceptedCandidateIsPromoted(t *testing.T) {
	f := &fakeChecks{verdicts: []map[string]bool{{}, {}, {}, {"bbb@120000": true}, {"bbb@120000": true}}}
	a := testAcceptance(f, "bbb")
	a.tries = 6

	a.recover("sabr_attestation_pending", "bbb", refusedAt{})

	if f.built != 3 || !slices.Equal(f.promoted, []string{"c3"}) {
		t.Fatalf("built %d candidates and promoted %v, want three built and c3 alone", f.built, f.promoted)
	}
}

func TestDueRenewalKeepsTheSessionInUseWhenNoCandidatePasses(t *testing.T) {
	f := &fakeChecks{verdicts: []map[string]bool{{"bbb@120000": true}, {}}}
	a := testAcceptance(f, "bbb")
	a.tries = 3

	a.renewDue("bbb")
	waitIdle(t, a)

	if f.built != 3 || len(f.promoted) != 0 {
		t.Fatalf("built %d, promoted %v; want three candidates checked and none promoted", f.built, f.promoted)
	}
	if time.Now().UnixMilli() >= a.dueUntil.Load() || a.restUntil.Load() != 0 {
		t.Fatal("a failed renewal must wait before the next one, and leave recoveries from refusals free")
	}
	a.renewDue("bbb")
	waitIdle(t, a)
	if f.built != 3 {
		t.Fatalf("a renewal started during the rest: %d candidates", f.built)
	}
}

func TestDueRenewalPromotesAnAcceptedCandidateAndMarksItChecked(t *testing.T) {
	f := &fakeChecks{verdicts: []map[string]bool{{"bbb@120000": true}, {"bbb@120000": true}}}
	a := testAcceptance(f, "bbb")

	a.renewDue("bbb")
	waitIdle(t, a)

	if !slices.Equal(f.promoted, []string{"c1"}) || a.checked != "c1" {
		t.Fatalf("promoted %v, checked %q; want c1 promoted and not checked again", f.promoted, a.checked)
	}
}
