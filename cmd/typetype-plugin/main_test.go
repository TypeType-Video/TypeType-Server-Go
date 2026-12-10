package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func buildFixture(t *testing.T) string {
	return buildPlugin(t, "fixture")
}

func buildPlugin(t *testing.T, name string) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), name+".wasm")
	cmd := exec.Command(filepath.Join(runtime.GOROOT(), "bin", "go"), "build", "-buildvcs=false", "-buildmode=c-shared", "-o", out, ".")
	cmd.Dir = filepath.Join("..", "..", "internal", "plugins", "testdata", name)
	cmd.Env = append(os.Environ(), "GOOS=wasip1", "GOARCH=wasm")
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build fixture: %v: %s", err, b)
	}
	return out
}

func TestCommands(t *testing.T) {
	wasm := buildFixture(t)
	cases := []struct {
		args    []string
		out     string
		failure string
	}{
		{args: []string{"validate", wasm}, out: `"id": "dev.typetype.fixture"`},
		{args: []string{"test", wasm}, out: "1 manifest tests passed"},
		{args: []string{"run", wasm, "search", "hello"}, out: `"url": "https://videos.example.org/w/1"`},
		{args: []string{"run", wasm, "search", "notfound"}, failure: "upstream_not_found (upstream)"},
		{args: []string{"run", wasm, "search", "javascript"}, failure: "plugin_invalid_output (plugin)"},
		{args: []string{"run", wasm, "trending"}, failure: "plugin_unsupported (plugin)"},
		{args: []string{"run", wasm, "upload"}, failure: `unknown function "upload"`},
		{args: []string{"lint", wasm}, failure: `unknown command "lint"`},
		{args: []string{"test", filepath.Join(t.TempDir(), "missing.wasm")}, failure: "no such file"},
	}
	for _, c := range cases {
		var stdout, stderr bytes.Buffer
		err := run(c.args, &stdout, &stderr)
		switch {
		case c.failure == "" && err != nil:
			t.Fatalf("%v: %v", c.args, err)
		case c.failure != "" && (err == nil || !strings.Contains(err.Error(), c.failure)):
			t.Fatalf("%v: got %v, want %q", c.args, err, c.failure)
		case !strings.Contains(stdout.String(), c.out):
			t.Fatalf("%v: output %s", c.args, stdout.String())
		}
	}
}

// TestPlaybackForATestAccount sends a playback event the way the server would, and shows that the tool keeps the
// account's secret out of what it prints, like the server keeps it out of its logs.
func TestPlaybackForATestAccount(t *testing.T) {
	wasm := buildPlugin(t, "account")
	const secret = "tool-witness-secret-0b7e"
	acct := filepath.Join(t.TempDir(), "account.json")
	if err := os.WriteFile(acct, []byte(`{"settings":{"name":"me"},"secrets":{"token":"`+secret+`"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		args    []string
		out     string
		failure string
	}{
		{args: []string{"run", "-v", "-account", acct, wasm, "playback", "playing", "https://videos.example.org/w/1", "echo"}, out: `"token": "[secret]"`},
		{args: []string{"run", "-v", "-account", acct, wasm, "playback", "paused", "", "log"}, out: "{}"},
		{args: []string{"run", "-account", acct, wasm, "playback", "playing", "", "fail"}, failure: "token [secret] refused"},
		{args: []string{"run", "-account", acct, wasm, "playback", "playing", "", "timer"}, out: "no_session"},
		{args: []string{"run", wasm, "playback", "rewinding"}, failure: "playing, paused or stopped"},
		{args: []string{"run", buildFixture(t), "playback", "playing"}, failure: "does not receive playback"},
	}
	for _, c := range cases {
		var stdout, stderr bytes.Buffer
		err := run(c.args, &stdout, &stderr)
		if strings.Contains(stdout.String()+stderr.String(), secret) || err != nil && strings.Contains(err.Error(), secret) {
			t.Fatalf("%v printed the secret", c.args[len(c.args)-1])
		}
		switch {
		case c.failure == "" && err != nil:
			t.Fatalf("%v: %v", c.args, err)
		case c.failure != "" && (err == nil || !strings.Contains(err.Error(), c.failure)):
			t.Fatalf("%v: got %v, want %q", c.args, err, c.failure)
		case !strings.Contains(stdout.String(), c.out):
			t.Fatalf("%v: output %s", c.args, stdout.String())
		}
	}
}
