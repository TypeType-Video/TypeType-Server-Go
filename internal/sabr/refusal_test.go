package sabr

import (
	"errors"
	"testing"
)

func TestTokenErrorReadsTheRefusalFromEitherTokenService(t *testing.T) {
	cases := map[string]Refusal{
		`{"error":"YouTube MWEB player response is LOGIN_REQUIRED: Sign in to confirm your age"}`: {Status: "LOGIN_REQUIRED", Reason: "Sign in to confirm your age"},
		`{"error":"x","playability":{"status":"UNPLAYABLE","reason":"Video unavailable","subreason":"This video has been removed"}}`: {
			Status: "UNPLAYABLE", Reason: "Video unavailable", Subreason: "This video has been removed"},
	}
	for raw, want := range cases {
		var ref *Refusal
		if err := error(tokenError(500, []byte(raw))); !errors.As(err, &ref) || *ref != want {
			t.Fatalf("%s: got %+v, want %+v", raw, ref, want)
		}
	}
	for _, raw := range []string{`{"error":"Cannot reach www.youtube.com"}`, `not json`} {
		var ref *Refusal
		if err := error(tokenError(500, []byte(raw))); errors.As(err, &ref) {
			t.Fatalf("%s: got a refusal %+v", raw, ref)
		}
	}
	if got := tokenError(500, []byte(`{"error":"YouTube MWEB player response is LOGIN_REQUIRED: x"}`)).Error(); got !=
		`token session HTTP 500: {"error":"YouTube MWEB player response is LOGIN_REQUIRED: x"}` {
		t.Fatalf("error text changed: %s", got)
	}
}
