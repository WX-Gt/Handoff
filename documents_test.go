package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParentDocumentHandoff(t *testing.T) {
	a, e := newApp(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer a.db.Close()
	if e = a.teamInit(); e != nil {
		t.Fatal(e)
	}
	a.db.query("INSERT INTO users VALUES(?,?,?)", "reader", "x", "x")
	t.Setenv("HANDOFF_MEMORY", "local")
	dir := t.TempDir()
	t.Setenv("HANDOFF_WRITEBACK_DIR", dir)
	act := func(name string, q Request) Task {
		t.Helper()
		v, e := a.teamAction(name, q)
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	create := func(parent string) Task {
		return act("p", Request{Action: "create", Title: "订单导出", Criteria: "撤权验收", Lane: "document", Parent: parent, Recipient: "reader"})
	}
	claim := func(x Task) Task { return act("owner", Request{Action: "claim", ID: x.ID}) }
	draft := func(x Task, body string) {
		x.Status = "review"
		x.Versions = append(x.Versions, Draft{Mode: "codex-document", Body: body})
		if _, e := a.save(x); e != nil {
			t.Fatal(e)
		}
	}
	approve := func(x Task) Task { return act("owner", Request{Action: "approve", ID: x.ID, Version: 1}) }
	p := claim(create(""))
	draft(p, "联合验收")
	c := claim(create(p.ID))
	draft(c, "新决策 ABC-7")
	if _, e = a.teamAction("owner", Request{Action: "approve", ID: p.ID, Version: 1}); e == nil {
		t.Fatal("approved parent early")
	}
	c = approve(c)
	b, e := os.ReadFile(filepath.Join(dir, c.Published))
	if e != nil || !strings.Contains(string(b), "ABC-7") {
		t.Fatal(e)
	}
	if _, e = a.teamAction("owner", Request{Action: "read", ID: c.ID}); e == nil {
		t.Fatal("wrong recipient marked read")
	}
	c = act("reader", Request{Action: "read", ID: c.ID})
	if c.ReadAt == "" {
		t.Fatal("no receipt")
	}
	c2 := claim(create(p.ID))
	hit := false
	for _, m := range c2.Kit {
		if m.ID == c.ID+"-v1" && m.Body == "新决策 ABC-7" {
			hit = true
		}
	}
	if !hit {
		t.Fatal(c2.Kit)
	}
	draft(c2, "后续评估")
	approve(c2)
	approve(p)
}
func TestWritebackFailureDoesNotNotify(t *testing.T) {
	a, e := newApp(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer a.db.Close()
	block := filepath.Join(t.TempDir(), "not-a-directory")
	if e = os.WriteFile(block, []byte("occupied"), 0600); e != nil {
		t.Fatal(e)
	}
	t.Setenv("HANDOFF_WRITEBACK_DIR", block)
	task := Task{ID: "fixture", Lane: "document", Owner: "owner", Recipient: "reader", Title: "评估", Status: "review", Versions: []Draft{{Mode: "codex-document", Body: "v1"}}}
	if _, e = a.save(task); e != nil {
		t.Fatal(e)
	}
	req := Request{Action: "approve", ID: task.ID, Version: 1}
	if _, e = a.teamAction("owner", req); e == nil {
		t.Fatal("writeback failure hidden")
	}
	x, _ := a.get(task.ID)
	if x.Status != "review" || x.Published != "" {
		t.Fatal(x)
	}
	t.Setenv("HANDOFF_WRITEBACK_DIR", t.TempDir())
	x, e = a.teamAction("owner", req)
	if e != nil || x.Status != "delivered" || len(x.Versions) != 1 {
		t.Fatal(x, e)
	}
}
