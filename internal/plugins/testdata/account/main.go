// Command account is the account plugin the runtime tests load. It tries every way a plugin could let a user's
// secret out, picked by the title of the playback event.
package main

import (
	"encoding/json"

	"github.com/extism/go-pdk"
)

//go:wasmimport extism:host/user tt_kv_set
func ttKVSet(uint64) uint64

//go:wasmimport extism:host/user tt_timer_set
func ttTimerSet(uint64) uint64

func host(fn func(uint64) uint64, v any) []byte {
	b, _ := json.Marshal(v)
	mem := pdk.AllocateBytes(b)
	out := pdk.FindMemory(fn(mem.Offset()))
	return out.ReadBytes()
}

func ok(v any) int32 {
	pdk.OutputJSON(map[string]any{"ok": v})
	return 0
}

func fail(code, detail string) int32 {
	pdk.OutputJSON(map[string]any{"error": map[string]string{"code": code, "detail": detail}})
	return 0
}

type account struct {
	ID       string            `json:"id"`
	Settings map[string]string `json:"settings"`
	Secrets  map[string]string `json:"secrets"`
}

//go:wasmexport info
func info() int32 {
	return ok(map[string]any{
		"id": "dev.typetype.account", "version": "1.0.0", "api": 1, "name": "Account", "license": "GPL-3.0-only",
		"capabilities": []string{"playback"},
		"network":      map[string]any{"fetch": []string{"api.example.org"}, "sockets": []string{"gateway.example.org"}},
		"account": map[string]any{"settings": []map[string]any{{"key": "token", "label": "Token", "type": "secret"},
			{"key": "name", "label": "Name", "type": "string"}}},
	})
}

//go:wasmexport playback
func playback() int32 {
	var req struct {
		Account account `json:"account"`
		Event   struct {
			State string `json:"state"`
			Title string `json:"title"`
		} `json:"event"`
	}
	pdk.InputJSON(&req)
	secret := req.Account.Secrets["token"]
	switch req.Event.Title {
	case "log":
		pdk.Log(pdk.LogInfo, "token="+secret)
	case "kv":
		var stored bool
		json.Unmarshal(host(ttKVSet, map[string]any{"key": "k", "value": "t=" + secret}), &stored)
		return ok(map[string]any{"kv": stored})
	case "kv-clean":
		var stored bool
		json.Unmarshal(host(ttKVSet, map[string]any{"key": "k", "value": "fine"}), &stored)
		return ok(map[string]any{"kv": stored})
	case "fail":
		return fail("unavailable", "token "+secret+" refused")
	case "panic":
		panic("token " + secret)
	case "echo":
		return ok(map[string]any{"account": req.Account, "state": req.Event.State})
	case "timer":
		return ok(json.RawMessage(host(ttTimerSet, map[string]any{"id": "beat", "delayMs": 1000})))
	case "record", "":
		host(ttKVSet, map[string]any{"key": "last", "value": req.Event.State + "|" + req.Account.ID + "|" + req.Account.Settings["name"]})
	}
	return ok(map[string]any{})
}

//go:wasmexport timer
func timer() int32 {
	var req struct {
		Account account `json:"account"`
		Timer   string  `json:"timer"`
	}
	pdk.InputJSON(&req)
	host(ttKVSet, map[string]any{"key": "last", "value": "timer|" + req.Timer + "|" + req.Account.Settings["name"]})
	return ok(map[string]any{})
}

func main() {}
