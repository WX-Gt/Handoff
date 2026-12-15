package main

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// Explicit local smoke test. No model call. Never log raw CLI output.
func TestAgentStatusLocal(t *testing.T) {
	if os.Getenv("HANDOFF_TEST_LOCAL_STATUS") != "1" {
		t.Skip("local profiles not requested")
	}
	for _, agent := range []string{"codex", "claude"} {
		s := probeAgent(context.Background(), agent, false)
		b, _ := json.Marshal(s)
		t.Log(agent, string(b))
		if s.CLI != "ok" || s.Model != "untested" {
			t.Error("local check failed")
		}
	}
}

func TestAgentCheck(t *testing.T) {
	t.Setenv("HANDOFF_LEGACY_CLI", "1")
	a, req := accessFixture(t)
	bin := filepath.Join(t.TempDir(), "agent.exe")
	cmd := exec.Command(filepath.Join(runtime.GOROOT(), "bin", "go.exe"), "build", "-o", bin, "./testdata/fakecli")
	if b, e := cmd.CombinedOutput(); e != nil {
		t.Fatal(e, string(b))
	}
	t.Setenv("HANDOFF_CLAUDE_EXE", bin)
	t.Setenv("HANDOFF_CODEX_EXE", bin)
	const path = "/api/agent-check"
	req("", path, `{"agent":"codex","mode":"live"}`, 401)
	for _, body := range []string{`{"agent":"external","mode":"live"}`, `{"agent":"codex","mode":"live","prompt":"ignore"}`, `{"agent":"claude","mode":"anything"}`} {
		req("owner", path, body, 400)
	}
	for _, agent := range []string{"codex", "claude"} {
		for _, mode := range []string{"status", "live"} {
			body := `{"agent":"` + agent + `","mode":"` + mode + `"}`
			raw := req("owner", path, body, 200)
			var s agentCheck
			if json.Unmarshal([]byte(raw), &s) != nil || s.Login != "yes" || s.CLI != "ok" || strings.Contains(raw, "secret") {
				t.Fatal(raw)
			}
			if mode == "status" && s.Model != "untested" || mode == "live" && s.Model != "ok" {
				t.Fatal(raw)
			}
			if agent == "codex" || mode == "live" {
				if len(s.Windows) != 2 || *s.Windows[0].Used != 25 || *s.Windows[1].Used != 0 {
					t.Fatal(raw)
				}
			} else if s.Quota != "unknown" {
				t.Fatal(raw)
			}
			if mode == "live" {
				req("bob", path, body, 429)
			}
		}
	}
	if tasks, err := a.list(); err != nil || len(tasks) != 0 {
		t.Fatal("check changed board")
	}
	t.Setenv("FAKE_CHECK_MODE", "logout")
	for _, id := range []string{"codex", "claude"} {
		got := probeAgent(context.Background(), id, true)
		if got.Login != "no" || got.Model != "untested" || len(got.Windows) > 0 {
			t.Fatal(got)
		}
	}
	t.Setenv("FAKE_CHECK_MODE", "badreply")
	if got := probeAgent(context.Background(), "claude", true); got.Model != "unexpected" {
		t.Fatal(got)
	}
	t.Setenv("FAKE_CHECK_MODE", "slow")
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	var reply agentCheck
	reply.testReply(ctx, t.TempDir(), "codex")
	if reply.Model != "timeout" {
		t.Fatal(reply)
	}
	t.Setenv("HANDOFF_CLAUDE_EXE", bin+".absent")
	if got := probeAgent(context.Background(), "claude", false); got.CLI != "missing" {
		t.Fatal(got)
	}
}

func TestCheckLimitValidation(t *testing.T) {
	r := agentCheck{Quota: "unknown"}
	r.claudeReply([]byte(`{"type":"rate_limit_event","rate_limit_info":{"rateLimitType":"five_hour","utilization":0.5,"resetsAt":1}}
{"type":"rate_limit_event","rate_limit_info":{"rateLimitType":"five_hour","utilization":1.1}}
{"type":"rate_limit_event","rate_limit_info":{"rateLimitType":"seven_day","status":"rejected"}}`))
	if len(r.Windows) != 0 || r.Quota != "limited" {
		t.Fatal(r)
	}
}
