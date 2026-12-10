package plugins

import (
	"sync"
	"time"
)

const (
	// stopAfter matches the presence TTL: an app that stopped reporting for that long is no longer playing.
	stopAfter  = 2 * time.Minute
	sweepEvery = 30 * time.Second
)

// playing remembers when each user last reported playback, so a user whose app vanished gets a stopped event.
type playing struct {
	mu   sync.Mutex
	last map[string]time.Time
}

func (p *playing) seen(user string, state string, now time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.last == nil {
		p.last = map[string]time.Time{}
	}
	if state == StateStopped {
		delete(p.last, user)
		return
	}
	p.last[user] = now
}

func (p *playing) stale(now time.Time) []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	var out []string
	for u, at := range p.last {
		if now.Sub(at) > stopAfter {
			out = append(out, u)
			delete(p.last, u)
		}
	}
	return out
}

func (p *playing) forget(users []string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, u := range users {
		delete(p.last, u)
	}
}

// Playback hands what user plays now to every plugin they turned on and the admin allowed to receive it. It never
// waits on a plugin: each one gets the newest state in its own time.
func (m *Manager) Playback(user string, ev PlaybackEvent) {
	if m == nil || !m.On() {
		return
	}
	now := time.Now()
	if ev.At == 0 {
		ev.At = now.UnixMilli()
	}
	m.playing.seen(user, ev.State, now)
	for _, p := range m.Active() {
		id := p.Manifest().ID
		if p.Manifest().ForAccounts() && p.Policy().Playback && m.links.has(id, user) {
			m.sessions.get(sessKey{plugin: id, user: user}).setPlayback(ev)
		}
	}
}

func (m *Manager) sweep(stop <-chan struct{}) {
	t := time.NewTicker(sweepEvery)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case now := <-t.C:
			for _, u := range m.playing.stale(now) {
				m.Playback(u, PlaybackEvent{State: StateStopped})
			}
		}
	}
}

// ForgetUsers drops what the server holds in memory for deleted users; their rows went with the account.
func (m *Manager) ForgetUsers(users []string) {
	if m == nil {
		return
	}
	gone := map[string]bool{}
	for _, u := range users {
		gone[u] = true
	}
	m.links.dropUsers(users)
	m.playing.forget(users)
	m.sessions.endWhere(func(k sessKey) bool { return gone[k.user] })
}
