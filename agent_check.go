package main

import (
	"context"
	"encoding/json"
	"handoff.local/demo/internal/agentcli"
	"io"
	"net/http"
	"sync"
	"time"
)

type probeGuard struct {
	mu       sync.Mutex
	running  map[string]bool
	nextLive map[string]time.Time
}

type agentCheck agentcli.Check

func probeAgent(ctx context.Context, agent string, live bool) agentCheck {
	return agentCheck(agentcli.Probe(ctx, agent, live, agentSpecs[agent].Args))
}
func (r *agentCheck) testReply(ctx context.Context, dir, agent string) {
	(*agentcli.Check)(r).TestReply(ctx, dir, agent, agentSpecs[agent].Args)
}
func (r *agentCheck) claudeReply(data []byte) string { return (*agentcli.Check)(r).ClaudeReply(data) }
func (a *App) checkAgent(w http.ResponseWriter, r *http.Request) {
	var q struct{ Agent, Mode string }
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
	d.DisallowUnknownFields()
	if d.Decode(&q) != nil || d.Decode(new(any)) != io.EOF || (q.Agent != "codex" && q.Agent != "claude") || (q.Mode != "status" && q.Mode != "live") {
		jsonOut(w, 400, map[string]string{"error": "请选择本机 Agent 和检测方式"})
		return
	}
	g := &a.probes
	g.mu.Lock()
	if g.running == nil {
		g.running = map[string]bool{}
		g.nextLive = map[string]time.Time{}
	}
	if g.running[q.Agent] || (q.Mode == "live" && time.Now().Before(g.nextLive[q.Agent])) {
		g.mu.Unlock()
		jsonOut(w, 429, map[string]string{"error": "该 Agent 正在检测或刚完成测试，请稍后再试。"})
		return
	}
	g.running[q.Agent] = true
	if q.Mode == "live" {
		g.nextLive[q.Agent] = time.Now().Add(20 * time.Second)
	}
	g.mu.Unlock()
	defer func() { g.mu.Lock(); delete(g.running, q.Agent); g.mu.Unlock() }()

	result := probeAgent(r.Context(), q.Agent, q.Mode == "live")
	result.CheckedAt = time.Now().UTC().Format(time.RFC3339)
	jsonOut(w, 200, result)
}
