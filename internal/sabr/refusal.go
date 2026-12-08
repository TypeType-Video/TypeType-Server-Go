package sabr

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// Refusal is the playability status YouTube answered the token service instead of a session: the token service
// reports it as `{"error": "YouTube MWEB player response is STATUS: reason", "playability": {...}}`; older token
// services send only the error text.
type Refusal struct {
	Status    string `json:"status"`
	Reason    string `json:"reason"`
	Subreason string `json:"subreason"`
}

// TokenError is a token service answer other than 200; it keeps the text the logs and needsSignedIn read.
type TokenError struct {
	HTTP    int
	Body    string
	Refusal *Refusal
}

func (e *TokenError) Error() string {
	return fmt.Sprintf("token session HTTP %d: %.200s", e.HTTP, e.Body)
}

func (e *TokenError) Unwrap() error {
	if e.Refusal == nil {
		return nil
	}
	return e.Refusal
}

func (r *Refusal) Error() string { return "YouTube refused the video: " + r.Status + ": " + r.Reason }

var refusalText = regexp.MustCompile(`player response is ([A-Z_]+): (.*)$`)

func tokenError(status int, raw []byte) *TokenError {
	e := &TokenError{HTTP: status, Body: string(raw)}
	var body struct {
		Error       string   `json:"error"`
		Playability *Refusal `json:"playability"`
	}
	if json.Unmarshal(raw, &body) != nil {
		return e
	}
	if p := body.Playability; p != nil && p.Status != "" {
		e.Refusal = p
		return e
	}
	if m := refusalText.FindStringSubmatch(strings.TrimSpace(body.Error)); m != nil && m[1] != "missing" {
		e.Refusal = &Refusal{Status: m[1], Reason: strings.TrimSpace(m[2])}
		if e.Refusal.Reason == "no reason" {
			e.Refusal.Reason = ""
		}
	}
	return e
}

// PlayabilityStatus is the refusal as YouTube's playabilityStatus object, for youtube.CheckPlayability.
func (r *Refusal) PlayabilityStatus() map[string]any {
	ps := map[string]any{"status": r.Status, "reason": r.Reason}
	if r.Subreason != "" {
		ps["errorScreen"] = map[string]any{"playerErrorMessageRenderer": map[string]any{
			"subreason": map[string]any{"simpleText": r.Subreason}}}
	}
	return ps
}
