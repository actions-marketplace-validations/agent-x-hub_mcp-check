package main

import (
	"fmt"
	check "github.com/agent-x-hub/mcp-check"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestGates(t *testing.T) {
	for file, code := range map[string]int{"base": 0, "compatible": 0, "breaking": 1, "missing": 2} {
		got, _ := run([]string{"check", "-base", "../../testdata/base.json", "../../testdata/" + file + ".json"})
		if got != code {
			t.Fatal(file, got)
		}
	}
	for _, flag := range []string{"-strict", "-max-tokens=1"} {
		got, _ := run([]string{"check", "-base", "../../testdata/base.json", flag, "../../testdata/compatible.json"})
		if got != 1 {
			t.Fatal(flag, got)
		}
	}
}

func TestPairs(t *testing.T) {
	r := runResult{}
	r.count([2]trial{{Outcome: "A", Input: true}, {Outcome: "invalid:multiple"}}, false)
	r.count([2]trial{{Outcome: "A", Input: true}, {Outcome: "B"}}, false)
	r.count([2]trial{{Outcome: "abstain"}, {Outcome: "B"}}, true)
	if r.Valid != 2 || r.NegativeValid != 2 || r.Invalid != 1 || r.Picks != [2]int{1, 1} || r.Inputs != [2]int{1, 0} || r.FalseCalls != 1 || r.Switches != 1 || r.DroppedPairs != 1 {
		t.Fatal(r)
	}
}

func TestReverseOrderAndIdentity(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"model":"local","choices":[{"finish_reason":"tool_calls","message":{"tool_calls":[{"type":"function","function":{"name":"m0_lookup","arguments":"{\"key\":\"value\"}"}}]}}]}`)
	}))
	defer server.Close()
	group := [2]check.Tool{{Name: "lookup"}, {Name: "lookup"}}
	candidates := []candidate{{Argument: "key"}, {Argument: "key"}}
	got, input := choose(server.URL, "local", "query", candidates, group, 1)
	if got != "B" || !input {
		t.Fatal(got, input)
	}
	if status, _ := choose(server.URL, "other", "query", candidates, group, 1); status != "invalid:identity_or_format" {
		t.Fatal(status)
	}
}
