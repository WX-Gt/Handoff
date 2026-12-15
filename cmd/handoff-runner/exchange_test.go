package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"handoff.local/demo/internal/agentcli"
	"handoff.local/demo/internal/wire"
)

// This protocol fixture never starts an agent. The only file it can edit
// is the exact synthetic sample in the disposable runner-demo project.
var exchangeFile = flag.String("exchange", "", "runner-demo disposable JSON file")

func TestExchange(t *testing.T) {
	if *exchangeFile == "" {
		t.Skip("run through runner-demo.mjs --transport")
	}
	data, e := os.ReadFile(*exchangeFile)
	if e != nil {
		t.Fatal(e)
	}
	var info struct{ Address, Pin, Code, Device, ID, Other, Member, Agent string }
	if json.Unmarshal(data, &info) != nil {
		t.Fatal("invalid fixture")
	}
	c, e := connect(info.Address, info.Pin)
	if e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Minute)
	defer cancel()
	call := func(q wire.Request) wire.Reply {
		t.Helper()
		r, err := c.call(ctx, q)
		if err != nil {
			t.Fatal(q.Action, err)
		}
		return r
	}
	reject := func(q wire.Request) {
		t.Helper()
		res, err := c.call(ctx, q)
		if err == nil || res.Error == "" || res.Prompt != "" {
			t.Fatal("expected rejection", q.Action, err)
		}
	}
	c.token = info.Code
	login := wire.Request{Action: "login", Device: info.Device}
	signed := call(login)
	if signed.Member != info.Member || signed.Project != "default" {
		t.Fatal("wrong account")
	}
	reject(login)
	c.token = signed.Token
	defer c.call(ctx, wire.Request{Action: "logout"})
	call(wire.Request{Action: "heartbeat", Agents: map[string]agentcli.Check{info.Agent: {CLI: "ok", Login: "yes", Quota: "unknown"}}})
	jobs := call(wire.Request{Action: "list"})
	found := false
	for _, j := range jobs.Jobs {
		if j.ID == info.ID && j.State == "open" && j.Agent == info.Agent && strings.Contains(j.Title, "Runner 验收") {
			found = true
		}
	}
	if !found {
		t.Fatal("task missing")
	}
	claim := wire.Request{Action: "claim", ID: info.ID}
	call(claim)
	reject(claim)
	reject(wire.Request{Action: "start", ID: info.Other})
	start := wire.Request{Action: "start", ID: info.ID}
	var ticket wire.Reply
	for {
		r, err := c.call(ctx, start)
		if err == nil {
			ticket = r
			break
		}
		if !strings.HasPrefix(r.Error, "等待宿主机授权") {
			t.Fatal(err)
		}
		time.Sleep(time.Second)
	}
	reject(start)
	var payload struct {
		Title, Criteria string
		Sources         []struct{ ID, Body string }
		Files           []struct {
			Path, Text string
			Write      bool
		}
	}
	parts := strings.SplitN(ticket.Prompt, "\n", 4)
	if len(parts) != 4 || json.Unmarshal([]byte(parts[3]), &payload) != nil || len(payload.Files) != 1 || ticket.Agent != info.Agent {
		t.Fatal("invalid packet")
	}
	goal, policy := false, false
	for _, s := range payload.Sources {
		if strings.HasPrefix(s.ID, "GOAL-") && strings.Contains(s.Body, "Runner 验收") {
			goal = true
		}
		if s.ID == "TEAM-01" && strings.Contains(s.Body, "发布人") {
			policy = true
		}
	}
	if !goal || !policy || payload.Criteria == "" {
		t.Fatal("missing goal or project policy")
	}
	path, source, before, after := "quota.go", "package demo\nfunc Quota() int { return -1 }\n", "return -1", "return 7"
	if info.Agent == "claude" {
		path, source, before, after = "Status.tsx", "export function Status(){return <span>待接入</span>}\n", "待接入", "可使用"
	}
	if f := payload.Files[0]; f.Path != path || !f.Write || f.Text != source {
		t.Fatal("unexpected file or mismatched contents")
	}
	sum := fmt.Sprintf("%x", sha256.Sum256([]byte(source)))
	t.Log("received", info.ID, path, "sha256", sum, "sources", len(payload.Sources))
	body, _ := json.Marshal(map[string]any{"report": "transfer-ok " + sum, "edits": []map[string]string{{"path": path, "before": before, "after": after}}})
	upload := wire.Request{ID: info.ID, Action: "finish", Output: string(body), Lease: "wrong"}
	reject(upload)
	upload.Lease = ticket.Lease
	if r := call(upload); r.State != "review" {
		t.Fatal("missing review")
	}
	reject(upload)
	t.Log("accepted once, rejected reused login, duplicate claim/start, other task, wrong lease and replay")
}
