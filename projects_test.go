package main

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestProjectBoundaryAndHistory(t *testing.T) {
	a := offlineApp(t)
	p, err := a.saveProject("planner", Project{Name: "一号", Goal: "要点甲", Architecture: "服务边界", Next: "试点", Now: "不要带入"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.saveProject("other", p); err == nil {
		t.Fatal("noncreator edited project")
	}
	if _, err = a.saveProject("other", Project{Name: " 一号 "}); err == nil {
		t.Fatal("duplicate name")
	}
	old := claimed(t, a, "document", "")
	q := Request{Action: "create", Title: "评估", Lane: "document", Criteria: "范围", ProjectID: p.ID, Phase: "next", Parent: old.ID}
	if _, err = a.teamAction("planner", q); err == nil {
		t.Fatal("cross-project child")
	}
	q.Parent = ""
	q.ProjectID = "invalid"
	if _, err = a.teamAction("planner", q); err == nil {
		t.Fatal("unknown project")
	}
	q.ProjectID = p.ID
	x := mustAct(t, a, q)
	x = mustAct(t, a, Request{Action: "claim", ID: x.ID})
	if x.ProjectID != p.ID || x.Phase != "next" {
		t.Fatal(x)
	}
	pack := handoffMarkdown(x, 0)
	for _, s := range []string{"要点甲", "服务边界", "试点"} {
		if !strings.Contains(pack, s) {
			t.Fatal(s)
		}
	}
	if strings.Contains(pack, "不要带入") {
		t.Fatal("wrong phase")
	}
	p.Goal = "新目标"
	if _, err = a.saveProject("planner", p); err != nil {
		t.Fatal(err)
	}
	if _, err = a.saveProject("planner", p); err == nil {
		t.Fatal("stale revision")
	}
	before, _ := a.get(x.ID)
	if before.returnMarker() != x.returnMarker() || strings.Contains(handoffMarkdown(before, 0), p.Goal) {
		t.Fatal("snapshot changed implicitly")
	}
	after := mustAct(t, a, Request{Action: "refresh-kit", ID: x.ID})
	if after.returnMarker() == x.returnMarker() || !strings.Contains(handoffMarkdown(after, 0), p.Goal) {
		t.Fatal("refresh")
	}
	var b struct{ Tasks []taskSummary }
	if err = json.Unmarshal(a.board.snapshot(), &b); err != nil || b.Tasks[0].ProjectID != p.ID || b.Tasks[1].ProjectID != defaultProject {
		t.Fatal(b, err)
	}
}

func TestLegacyProjectRestart(t *testing.T) {
	dir := t.TempDir()
	a, err := newApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	_, err = a.db.query("INSERT INTO tasks VALUES(?,?)", "old", `{"id":"old","title":"旧任务","status":"review","versions":[{"body":"原内容"}]}`)
	if err != nil {
		t.Fatal(err)
	}
	p, err := a.saveProject("owner", Project{Name: "保留", Architecture: "持久化"})
	if err != nil {
		t.Fatal(err)
	}
	a.db.Close()
	a, err = newApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	old, err := a.get("old")
	if err != nil || old.ProjectID != defaultProject || old.Versions[0].Body != "原内容" {
		t.Fatal(old, err)
	}
	read, err := a.project(p.ID)
	if err != nil || !reflect.DeepEqual(read, p) {
		t.Fatal(read, err)
	}
	if !strings.Contains(string(a.board.snapshot()), `"projectId":"default"`) {
		t.Fatal("legacy board")
	}
}
