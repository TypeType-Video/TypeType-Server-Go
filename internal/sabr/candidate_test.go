package sabr

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

// candidateToken is a token service with one current session, "g1", and candidates built on demand.
type candidateToken struct {
	mu       sync.Mutex
	current  string
	built    int
	sessions []string
}

func (c *candidateToken) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	c.mu.Lock()
	defer c.mu.Unlock()
	switch r.URL.Path {
	case "/potoken":
		fmt.Fprintf(w, `{"generation":%q,"renewalDue":true}`, c.current)
	case "/potoken/candidate":
		c.built++
		fmt.Fprintf(w, `{"generation":"c%d"}`, c.built)
	case "/potoken/promote":
		var body struct{ Generation string }
		json.NewDecoder(r.Body).Decode(&body)
		if body.Generation != fmt.Sprintf("c%d", c.built) {
			http.Error(w, `{"error":"no such candidate session"}`, http.StatusConflict)
			return
		}
		c.current = body.Generation
	case "/youtube/sabr/session":
		from := c.current
		if g := r.URL.Query().Get("candidate"); g != "" {
			from = g
		}
		c.sessions = append(c.sessions, from)
		fmt.Fprintf(w, `{"serverAbrStreamingUrl":"https://rr1.googlevideo.com/videoplayback?expire=%d"}`,
			time.Now().Add(6*time.Hour).Unix())
	}
}

func TestCandidateIsCheckedFreshAndPromotedOnlyWhenItIsTheLastBuilt(t *testing.T) {
	ct := &candidateToken{current: "g1"}
	srv := httptest.NewServer(ct)
	defer srv.Close()
	tk := NewToken(srv.URL)
	ctx := context.Background()

	if st, err := tk.State(ctx, "v", false); err != nil || st.Generation != "g1" || !st.RenewalDue {
		t.Fatalf("state %+v, err %v", st, err)
	}
	if _, err := tk.Info(ctx, "v"); err != nil {
		t.Fatal(err)
	}
	g, err := tk.Candidate(ctx)
	if err != nil || g != "c1" {
		t.Fatalf("candidate %q, err %v", g, err)
	}
	if _, err := tk.Fresh(ctx, "v", g); err != nil {
		t.Fatal(err)
	}
	if _, err := tk.Candidate(ctx); err != nil {
		t.Fatal(err)
	}
	if err := tk.Promote(ctx, g); err == nil {
		t.Fatal("a candidate replaced by a newer one must not be promoted")
	}
	if err := tk.Promote(ctx, "c2"); err != nil {
		t.Fatal(err)
	}
	if _, err := tk.Info(ctx, "v"); err != nil {
		t.Fatal(err)
	}
	if want := []string{"g1", "c1", "c2"}; fmt.Sprint(ct.sessions) != fmt.Sprint(want) {
		t.Fatalf("sessions minted from %v, want %v: the check past the cache, then a new one after the promotion",
			ct.sessions, want)
	}
}
