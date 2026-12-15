package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func dispatchFixture(t *testing.T, solo bool) (*App, dispatchRequest) {
	t.Helper()
	a := offlineApp(t)
	a.solo = solo
	p, err := a.project("default")
	if err != nil {
		t.Fatal(err)
	}
	c, err := a.execution(p)
	if err != nil {
		t.Fatal(err)
	}
	q := dispatchRequest{ProjectID: p.ID, Key: token(), Revision: p.Revision, ExecutionVersion: c.Version, Goal: "完善页面和接口", Steps: []dispatchStep{
		{Title: "前端", Lane: "frontend", Criteria: "修改页面", Agent: "claude"},
		{Title: "后端", Lane: "backend", Criteria: "实现接口", Agent: "codex"},
	}}
	return a, q
}

func TestDispatchAtomic(t *testing.T) {
	a, q := dispatchFixture(t, true)
	q.Steps[1].Agent = "unconfigured"
	if _, err := a.publishGoal("owner", q); err == nil {
		t.Fatal("bad agent")
	}
	q.Steps[1].Agent = "codex"
	q.Revision++
	if _, err := a.publishGoal("owner", q); err == nil {
		t.Fatal("stale project")
	}
	q.Revision--
	if _, err := a.db.query("CREATE TRIGGER no_backend BEFORE INSERT ON tasks WHEN NEW.payload LIKE '%实现接口%' BEGIN SELECT RAISE(ABORT, 'test'); END"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.publishGoal("owner", q); err == nil {
		t.Fatal("database failure ignored")
	}
	rows, _ := a.list()
	if len(rows) != 0 {
		t.Fatal("partially published")
	}
	if _, err := a.db.query("DROP TRIGGER no_backend"); err != nil {
		t.Fatal(err)
	}
	id, err := a.publishGoal("owner", q)
	if err != nil {
		t.Fatal(err)
	}
	if again, err := a.publishGoal("owner", q); err != nil || id != again {
		t.Fatal("retry duplicated")
	}
	rows, _ = a.list()
	if len(rows) != 3 {
		t.Fatal("wrong task count")
	}
	q.ID = id
	for _, x := range rows {
		if x.Status != "ready" || x.Owner != "owner" || x.DispatchID != id {
			t.Fatal(x.Title, x.Status)
		}
		if x.ID == id {
			continue
		}
		if !strings.Contains(x.Kit[len(x.Kit)-1].Body, q.Goal) {
			t.Fatal("missing goal")
		}
		q.Jobs = append(q.Jobs, struct {
			ID, KitUpdated string
			Version        int
		}{x.ID, x.KitUpdated, 0})
	}
	if _, err = a.startGroup("other", q); err == nil {
		t.Fatal("another user started tasks")
	}
	q.Jobs[1].KitUpdated = "stale"
	if _, err = a.startGroup("owner", q); err == nil {
		t.Fatal("stale batch")
	}
	item, _ := a.get(q.Jobs[0].ID)
	if item.Status != "ready" {
		t.Fatal("partially queued")
	}
	second, _ := a.get(q.Jobs[1].ID)
	q.Jobs[1].KitUpdated = second.KitUpdated
	if n, err := a.startGroup("owner", q); err != nil || n != 2 {
		t.Fatal(n, err)
	}
	if _, err = a.startGroup("owner", q); err == nil {
		t.Fatal("repeated start")
	}
}
func TestDispatchTeamReview(t *testing.T) {
	a, q := dispatchFixture(t, false)
	for i := range q.Steps {
		q.Steps[i].Agent = "external"
		q.Steps[i].Lane = "document"
	}
	id, err := a.publishGoal("owner", q)
	if err != nil {
		t.Fatal(err)
	}
	root, _ := a.get(id)
	if _, err = a.teamAction("owner", Request{Action: "import-result", ID: id, Report: root.returnMarker() + "\nearly"}); err == nil {
		t.Fatal("root bypass")
	}
	tasks, _ := a.list()
	for _, x := range tasks {
		if x.Parent == "" {
			continue
		}
		if x.Status != "open" {
			t.Fatal("must claim")
		}
		child, err := a.teamAction("member", Request{Action: "claim", ID: x.ID})
		if err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(child.Kit)
		if !strings.Contains(string(b), "GOAL-"+id) {
			t.Fatal("missing goal")
		}
		if _, err = a.teamAction("member", Request{Action: "import-result", ID: x.ID, Report: child.returnMarker() + "\n已核对 " + x.Title}); err != nil {
			t.Fatal(err)
		}
		if _, err = a.teamAction("owner", Request{Action: "approve", ID: x.ID, Version: 1}); err == nil {
			t.Fatal("wrong approver")
		}
		if _, err = a.teamAction("member", Request{Action: "approve", ID: x.ID, Version: 1}); err != nil {
			t.Fatal(err)
		}
	}
	root, _ = a.get(id)
	if root.Status != "review" || len(root.Versions) != 1 || strings.Count(root.Versions[0].Body, "已核对") != 2 || root.KitRevision != 2 {
		t.Fatal(root.Status, len(root.Versions), root.KitRevision)
	}
	if _, err = a.rollup(id, "member", "unsafe"); err == nil {
		t.Fatal("wrong summary owner")
	}
	if _, err = a.rollup(id, "owner", "已完成联调"); err != nil {
		t.Fatal(err)
	}
	if _, err = a.teamAction("owner", Request{Action: "approve", ID: id, Version: 1}); err == nil {
		t.Fatal("old version")
	}
	final := mustAct(t, a, Request{Action: "approve", ID: id, Version: 2})
	if final.Status != "delivered" || !strings.Contains(final.Versions[1].Body, "已完成联调") {
		t.Fatal("final summary")
	}
}
func TestDispatchWorkspace(t *testing.T) {
	a, q := dispatchFixture(t, true)
	p, _ := a.project("default")
	c, err := a.saveExecution(p, executionProfile{Root: t.TempDir(), Resources: []executionResource{{Kind: "source", Path: "a.go", Write: true}, {Kind: "source", Path: "b.go", Write: true}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	q.ExecutionVersion = c.Version
	for i := range q.Steps {
		q.Steps[i].Mode = developMode
		q.Steps[i].Resources = []string{"source:a.go"}
	}
	if _, err = a.publishGoal("owner", q); err == nil {
		t.Fatal("overlapping writes")
	}
	q.Steps[1].Resources = []string{"source:b.go"}
	q.ID, err = a.publishGoal("owner", q)
	if err != nil {
		t.Fatal(err)
	}
	tasks, _ := a.list()
	for _, x := range tasks {
		if x.Parent != "" {
			if len(workFiles(x)) != 1 {
				t.Fatal("resources expanded")
			}
			grantFixture(t, a, x, true)
			q.Jobs = append(q.Jobs, struct {
				ID, KitUpdated string
				Version        int
			}{x.ID, x.KitUpdated, 0})
		}
	}
	if err := os.Remove(filepath.Join(a.dir, "workspace-access", q.Jobs[1].ID+".json")); err != nil {
		t.Fatal(err)
	}
	if _, err = a.startGroup("owner", q); err == nil {
		t.Fatal("missing grant")
	}
	item, _ := a.get(q.Jobs[0].ID)
	if item.Status != "ready" {
		t.Fatal("partial start")
	}
}
func TestLocalPlan(t *testing.T) {
	a, q := dispatchFixture(t, true)
	p, _ := a.project("default")
	v, err := a.planGoal(context.Background(), "owner", p, q)
	if err != nil {
		t.Fatal(err)
	}
	steps := v.(map[string]any)["steps"].([]dispatchStep)
	if len(steps) != 2 || steps[0].Agent != "external" || steps[1].Agent != "external" {
		t.Fatal(steps)
	}
}
