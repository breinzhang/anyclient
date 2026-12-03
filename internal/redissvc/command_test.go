package redissvc_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/brein/awstool/internal/redissvc"
)

func TestExecCommandParsingAndReplies(t *testing.T) {
	store, name, _ := newStandaloneStore(t)
	svc := redissvc.NewService(store)

	// Empty and invalid quotes return Go errors.
	for _, bad := range []string{"", "   ", `SET k "unclosed`, `SET k 'unclosed`} {
		if _, err := svc.ExecCommand(name, bad); err == nil {
			t.Fatalf("ExecCommand(%q) succeeded, want parse error", bad)
		}
	}

	// Blocked streaming commands.
	for _, blocked := range []string{"SUBSCRIBE chan", "monitor", "psubscribe *"} {
		if _, err := svc.ExecCommand(name, blocked); err == nil {
			t.Fatalf("ExecCommand(%q) succeeded, want blocked error", blocked)
		}
	}

	// PING -> status
	res, err := svc.ExecCommand(name, "ping")
	if err != nil {
		t.Fatalf("PING: %v", err)
	}
	if res.Kind != "status" || res.Output != "PONG" || res.IsError || res.Mutated {
		t.Fatalf("PING result = %+v", res)
	}

	// SET with quoted value & empty quoted value
	res, err = svc.ExecCommand(name, `SET greeting "hello \"world\"\nline2"`)
	if err != nil {
		t.Fatalf("SET: %v", err)
	}
	if res.Kind != "status" || res.Output != "OK" || !res.Mutated || res.IsError {
		t.Fatalf("SET result = %+v", res)
	}

	res, err = svc.ExecCommand(name, "GET greeting")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	if res.Kind != "string" || res.Output != "hello \"world\"\nline2" || res.Mutated {
		t.Fatalf("GET result = %+v", res)
	}

	// Preserved empty string argument: SET empty ""
	if _, err := svc.ExecCommand(name, `SET empty ""`); err != nil {
		t.Fatalf("SET empty: %v", err)
	}
	res, err = svc.ExecCommand(name, "GET empty")
	if err != nil {
		t.Fatalf("GET empty: %v", err)
	}
	if res.Kind != "string" || res.Output != "" {
		t.Fatalf("GET empty result = %+v", res)
	}

	// Missing key -> nil, not error
	res, err = svc.ExecCommand(name, "GET does_not_exist")
	if err != nil {
		t.Fatalf("GET missing: %v", err)
	}
	if res.Kind != "nil" || res.Output != "(nil)" || res.IsError {
		t.Fatalf("GET missing result = %+v", res)
	}

	// INCR -> integer
	res, err = svc.ExecCommand(name, "INCR counter")
	if err != nil {
		t.Fatalf("INCR: %v", err)
	}
	if res.Kind != "integer" || res.Output != "1" || !res.Mutated {
		t.Fatalf("INCR result = %+v", res)
	}

	// JSON string extraction
	if _, err := svc.ExecCommand(name, `SET json_key '{"name":"anyclient","count":2}'`); err != nil {
		t.Fatalf("SET json_key: %v", err)
	}
	res, err = svc.ExecCommand(name, "GET json_key")
	if err != nil {
		t.Fatalf("GET json_key: %v", err)
	}
	if res.RawJSON == "" || !json.Valid([]byte(res.RawJSON)) {
		t.Fatalf("expected valid RawJSON for JSON string, got %q", res.RawJSON)
	}

	// RPUSH + LRANGE -> array
	if _, err := svc.ExecCommand(name, "RPUSH items a b c"); err != nil {
		t.Fatalf("RPUSH: %v", err)
	}
	res, err = svc.ExecCommand(name, "LRANGE items 0 -1")
	if err != nil {
		t.Fatalf("LRANGE: %v", err)
	}
	if res.Kind != "array" || !strings.Contains(res.Output, `"a"`) || !strings.Contains(res.Output, `"c"`) || !json.Valid([]byte(res.RawJSON)) {
		t.Fatalf("LRANGE result = %+v", res)
	}

	// HSET + HGETALL -> RESP3 map[any]any handling
	if _, err := svc.ExecCommand(name, "HSET user:1 name alice role admin"); err != nil {
		t.Fatalf("HSET: %v", err)
	}
	res, err = svc.ExecCommand(name, "HGETALL user:1")
	if err != nil {
		t.Fatalf("HGETALL: %v", err)
	}
	if (res.Kind != "map" && res.Kind != "array") || !strings.Contains(res.Output, `"alice"`) || !json.Valid([]byte(res.RawJSON)) {
		t.Fatalf("HGETALL result = %+v", res)
	}

	// WRONGTYPE & unknown command -> IsError=true, nil Go error
	res, err = svc.ExecCommand(name, "HGET greeting field")
	if err != nil {
		t.Fatalf("WRONGTYPE returned Go err: %v", err)
	}
	if !res.IsError || res.Kind != "error" || res.Mutated || !strings.Contains(res.Output, "WRONGTYPE") {
		t.Fatalf("WRONGTYPE result = %+v", res)
	}

	res, err = svc.ExecCommand(name, "NOTACOMMAND foo")
	if err != nil {
		t.Fatalf("unknown cmd returned Go err: %v", err)
	}
	if !res.IsError || res.Kind != "error" {
		t.Fatalf("unknown cmd result = %+v", res)
	}
}

func TestExecCommandCluster(t *testing.T) {
	store, name, _ := newClusterStore(t)
	svc := redissvc.NewService(store)

	if res, err := svc.ExecCommand(name, "SET ck1 hello"); err != nil || res.Output != "OK" || !res.Mutated {
		t.Fatalf("cluster SET = %+v, %v", res, err)
	}
	if res, err := svc.ExecCommand(name, "GET ck1"); err != nil || res.Output != "hello" || res.Mutated {
		t.Fatalf("cluster GET = %+v, %v", res, err)
	}
}
