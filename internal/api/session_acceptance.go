package api

import (
	"context"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"typetype.dev/server/internal/sabr"
)

// acceptance is TokenSessionAcceptance with TokenSessionWatch: YouTube rates the exit when a token session is
// minted and the verdict sticks to the session. A session on hold is checked, replaced until one is accepted, and
// only then is the egress moved; every new session is checked with the last video played before a viewer meets it.
type acceptance struct {
	s        *Server
	rotation *egressRotation
	tries    int
	// probe and renew are accepts and Token().Renew; tests replace them.
	probe     func(ctx context.Context, videoID string, atMs int64) bool
	renew     func(ctx context.Context, videoID string)
	running   atomic.Bool
	restUntil atomic.Int64
	mu        sync.Mutex
	lastVideo string
	checked   string
}

// refusedAt is the video and position YouTube refused, checked with the last video played.
type refusedAt struct {
	videoID string
	atMs    int64
}

const (
	acceptanceRest = 2 * time.Minute
	// checkAtMs is two minutes in: YouTube serves the start of a video even to a session on hold. A refusal before
	// minRefusedAtMs is checked there too.
	checkAtMs      = 120_000
	minRefusedAtMs = 10_000
)

func (s *Server) startAcceptance() {
	a := &acceptance{s: s, rotation: newEgressRotation(s), tries: 6}
	a.probe = a.accepts
	a.renew = func(ctx context.Context, videoID string) { s.Sabr.Token().Renew(ctx, videoID) }
	if v := os.Getenv("YOUTUBE_SESSION_REPLACEMENTS"); v != "" {
		if n, ok := atoiBounded(v, 0, 20); ok {
			a.tries = n
		}
	}
	s.acceptance = a
	s.Sabr.SetOnHold(func(reason, videoID string, atMs int64) {
		if reason == "sabr_"+sabr.FailUpstreamRefused {
			s.refusals.refused(videoID, time.Now())
		}
		a.onHold(reason, refusedAt{videoID, atMs})
	})
	go func() {
		for range time.Tick(time.Minute) {
			a.watchOnce()
		}
	}()
}

func atoiBounded(v string, lo, hi int) (int, bool) {
	n := 0
	for _, c := range strings.TrimSpace(v) {
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int(c-'0')
	}
	return min(max(n, lo), hi), true
}

func (a *acceptance) played(videoID string) {
	a.mu.Lock()
	a.lastVideo = videoID
	a.mu.Unlock()
}

// onHold starts one recovery; signals during one are dropped, and so are those within two minutes after a session
// was replaced or the exit moved. After a session was kept they are not: a refusal right after means the check
// was wrong, as when the exit goes on hold one video after another.
func (a *acceptance) onHold(reason string, refused refusedAt) {
	if time.Now().UnixMilli() < a.restUntil.Load() || !a.running.CompareAndSwap(false, true) {
		return
	}
	a.mu.Lock()
	last := a.lastVideo
	a.mu.Unlock()
	if last == "" {
		last = refused.videoID
	}
	go func() {
		defer a.running.Store(false)
		if !a.recover(reason, last, refused) {
			a.restUntil.Store(time.Now().Add(acceptanceRest).UnixMilli())
		}
	}()
}

// passes checks the last video played, which tells the exit from a video unplayable for its own reasons, and the
// refused video where it was refused, which tells a session already on hold for some videos and not yet for others.
func (a *acceptance) passes(ctx context.Context, last string, refused refusedAt) bool {
	if !a.probe(ctx, last, checkAtMs) {
		return false
	}
	if refused.videoID == "" || refused.videoID == last && refused.atMs < minRefusedAtMs {
		return true
	}
	at := refused.atMs
	if at < minRefusedAtMs {
		at = checkAtMs
	}
	return a.probe(ctx, refused.videoID, at)
}

// recover reports whether the session was kept.
func (a *acceptance) recover(reason, last string, refused refusedAt) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	if a.passes(ctx, last, refused) {
		a.s.Log.Info("youtube_session kept", "reason", reason, "refusedVideo", refused.videoID, "atMs", refused.atMs)
		a.s.refusals.accepted()
		return true
	}
	for attempt := 1; attempt <= a.tries; attempt++ {
		a.renew(ctx, last)
		ok := a.passes(ctx, last, refused)
		a.s.Log.Warn("youtube_session replaced", "reason", reason, "attempt", attempt, "accepted", ok)
		if ok {
			a.s.refusals.accepted()
			return false
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(20 * time.Second):
		}
	}
	if a.rotation != nil {
		ok := a.rotation.rotate(ctx, reason, last)
		a.s.Log.Warn("youtube_session exit asked", "reason", reason, "accepted", ok)
		if ok {
			a.s.refusals.accepted()
		}
	}
	return false
}

// accepts is SabrEgressExitCheck: a session opened two minutes into the video, with the lightest H.264 video, is
// accepted (protection 1 with a request answered) or not (on hold, refused, or nothing within 10 s). YouTube
// serves the start of a video even to a session on hold, so only a start away from zero tells.
func (a *acceptance) accepts(ctx context.Context, videoID string, atMs int64) bool {
	info, err := a.s.Sabr.Token().Info(ctx, videoID)
	if err != nil {
		return false
	}
	audio := info.SelectAudio(0, "")
	var video *sabr.Format
	for i := range info.Formats {
		f := &info.Formats[i]
		if f.IsVideo() && strings.Contains(f.MimeType, "avc1") && (video == nil || f.Height < video.Height ||
			f.Height == video.Height && f.Bitrate < video.Bitrate) {
			video = f
		}
	}
	if audio == nil || video == nil {
		return false
	}
	ss := a.s.Sabr.Create(info, videoID, sabr.ProbeUser, video, audio, atMs, false, 0)
	defer a.s.Sabr.Release(ss)
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) && ctx.Err() == nil {
		if kind, _ := ss.Failure(); kind != "" {
			return false
		}
		switch p := ss.Protection(); {
		case p >= 2:
			return false
		case p == 1 && ss.Requests() > 0:
			return true
		}
		time.Sleep(250 * time.Millisecond)
	}
	return false
}

// watchOnce checks a token session the first time it is seen, with the last video played.
func (a *acceptance) watchOnce() {
	a.mu.Lock()
	video, checked := a.lastVideo, a.checked
	a.mu.Unlock()
	if video == "" || a.running.Load() {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	g, err := a.s.Sabr.Token().Generation(ctx, video, false)
	if err != nil || g == "" || g == checked {
		return
	}
	a.mu.Lock()
	a.checked = g
	a.mu.Unlock()
	ok := a.probe(ctx, video, checkAtMs)
	a.s.Log.Info("youtube_session checked", "generation", g, "accepted", ok)
	if !ok {
		a.onHold("session_check", refusedAt{})
		return
	}
	a.s.refusals.accepted()
}
