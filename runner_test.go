package main

import (
	"handoff.local/demo/internal/agentcli"
	"handoff.local/demo/internal/wire"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRunnerLifecycle(t *testing.T) {
	a, q := dispatchFixture(t, false)
	if l, e := a.runnerListener("0.0.0.0:0"); e == nil {
		l.Close()
		t.Fatal("wildcard listener")
	}
	l, e := a.runnerListener("127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	root := t.TempDir()
	file := filepath.Join(root, "demo.go")
	write := func(s string) {
		if err := os.WriteFile(file, []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("package demo\n")
	p, _ := a.project("default")
	c, e := a.saveExecution(p, executionProfile{Root: root, Resources: []executionResource{{Kind: "source", Path: "demo.go", Write: true}}}, nil)
	if e != nil {
		t.Fatal(e)
	}
	q.ExecutionVersion = c.Version
	q.Steps = q.Steps[1:]
	q.Steps[0].Mode = developMode
	q.Steps[0].Resources = []string{"source:demo.go"}
	rootID, e := a.publishGoal("owner", q)
	if e != nil {
		t.Fatal(e)
	}
	all, _ := a.list()
	id := ""
	for _, x := range all {
		if x.Parent == rootID {
			id = x.ID
		}
	}
	key := token()
	a.runners.codes[key] = invitation{"dev", p.ID, time.Now().Add(time.Minute)}
	call := func(req wire.Request, allowed bool) wire.Reply {
		t.Helper()
		a.mu.Lock()
		defer a.mu.Unlock()
		r, e := a.deviceAction(key, req)
		if (e == nil) != allowed {
			t.Fatal(req.Action, "expected allowed", allowed, e)
		}
		return r
	}
	r := call(wire.Request{Action: "login", Device: "vm"}, true)
	key = digest(r.Token)
	call(wire.Request{Action: "heartbeat", Agents: map[string]agentcli.Check{"codex": {CLI: "ok", Login: "yes"}}}, true)
	call(wire.Request{Action: "claim", ID: id}, true)
	start := wire.Request{Action: "start", ID: id}
	call(start, false)
	x, _ := a.get(id)
	if _, e = a.teamAction("dev", Request{Action: "queue", ID: id}); e == nil {
		t.Fatal("local queue accepted remote task")
	}
	x.Remote = false
	grantFixture(t, a, x, true)
	call(start, false)
	x.Remote = true
	grantFixture(t, a, x, true)
	ticket := call(start, true)
	if !strings.Contains(ticket.Prompt, "package demo") {
		t.Fatal("missing source")
	}
	finish := wire.Request{Action: "finish", ID: id, Lease: ticket.Lease, Output: `{"report":"ok","edits":[{"path":"demo.go","before":"package demo","after":"package changed"}]}`}
	write("package different\n")
	call(finish, false)
	x, _ = a.get(id)
	if x.Status != "failed" || len(x.Versions) != 0 {
		t.Fatal("stale source accepted")
	}
	ticket = call(start, true)
	a.mu.Lock()
	a.sweepRunners(time.Now().Add(2 * time.Minute))
	a.mu.Unlock()
	finish.Lease = ticket.Lease
	call(finish, false)
	x, _ = a.get(id)
	if x.Status != "failed" {
		t.Fatal("orphaned execution")
	}
	ticket = call(start, true)
	finish.Lease = ticket.Lease
	if e = os.Remove(filepath.Join(a.dir, "workspace-access", id+".json")); e != nil {
		t.Fatal(e)
	}
	call(finish, false)
	grantFixture(t, a, x, true)
	ticket = call(start, true)
	finish.Lease = ticket.Lease
	finish.Output = strings.ReplaceAll(finish.Output, "package demo", "package different")
	call(finish, true)
	if _, e = a.teamAction("dev", Request{Action: "approve", ID: id, Version: 1}); e == nil {
		t.Fatal("self approved")
	}
	result := mustAct(t, a, Request{Action: "approve", ID: id, Version: 1})
	parent, _ := a.get(rootID)
	if _, e = a.teamAction("owner", Request{Action: "approve", ID: rootID, Version: len(parent.Versions)}); e == nil {
		t.Fatal("premature summary")
	}
	mustAct(t, a, Request{Action: "merge", ID: id, Version: 1, Baseline: result.Versions[0].Work.Baseline})
	parent, _ = a.get(rootID)
	mustAct(t, a, Request{Action: "approve", ID: rootID, Version: len(parent.Versions)})
	call(wire.Request{Action: "logout"}, true)
	call(wire.Request{Action: "list"}, false)
}
