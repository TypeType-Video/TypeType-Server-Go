package plugins

import (
	"context"
	"encoding/json"
	"strings"
	"time"
)

const (
	maxSocketFrame = 256 << 10
	// maxAccountInput lets a socket frame through to the plugin with its account around it.
	maxAccountInput = maxSocketFrame + 16<<10
	redacted        = "[secret]"
)

// accountCall is what the host knows of a call made for one user: whose it is, and the secrets that must stay out
// of the logs, the cache and the errors.
type accountCall struct {
	plugin  string
	user    string
	secrets []string
}

func newAccountCall(plugin, user string, acct AccountRef) *accountCall {
	a := &accountCall{plugin: plugin, user: user}
	for _, v := range acct.Secrets {
		if v != "" {
			a.secrets = append(a.secrets, v)
		}
	}
	return a
}

func (a *accountCall) mentions(s string) bool {
	for _, v := range a.secrets {
		if strings.Contains(s, v) {
			return true
		}
	}
	return false
}

func (a *accountCall) redact(s string) string {
	for _, v := range a.secrets {
		s = strings.ReplaceAll(s, v, redacted)
	}
	return s
}

// runFor calls fn for one user, behind the same breaker as every other call. The plugin only learns the opaque
// account id; failures are recorded under that id with the user's secrets taken out.
func (p *Plugin) runFor(ctx context.Context, fn, user string, acct AccountRef, in any) (json.RawMessage, *Error) {
	m := p.module()
	now := time.Now()
	if !p.breaker.allow(now) {
		state, _ := p.breaker.snapshot(now)
		return nil, pluginErr(m.ref, fn, CodeDisabled, "breaker "+state)
	}
	st := &callState{m: m, account: newAccountCall(m.ref.ID, user, acct)}
	var out json.RawMessage
	err := m.callWith(ctx, fn, in, &out, st)
	if err != nil {
		err.Detail = st.account.redact(err.Detail)
	}
	p.record(ctx, m, fn, acct.ID, time.Since(now), err)
	return out, err
}
