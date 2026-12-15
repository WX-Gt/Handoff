package main

import (
	"encoding/json"
	"fmt"
	"mime"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMarkdownNames(t *testing.T) {
	w := httptest.NewRecorder()
	markdownDownload(w, "  用户/导出:校验 + 100% \r\n\U0001F30E\u202e", "-任务交接-v2", "handoff-v2")
	raw := w.Header().Get("Content-Disposition")
	typ, params, err := mime.ParseMediaType(raw)
	if err != nil || typ != "attachment" || params["filename"] != "用户-导出-校验 + 100% 🌎-任务交接-v2.md" || strings.ContainsAny(raw, "\r\n") || !strings.Contains(raw, "filename=\"handoff-v2.md\"") {
		t.Fatal(raw, params, err)
	}
	deliveryDownload(w, Task{Title: strings.Repeat("界", 120), File: "deliveries/x.md", Versions: []Draft{{}}})
	_, params, err = mime.ParseMediaType(w.Header().Get("Content-Disposition"))
	if err != nil || params["filename"] != strings.Repeat("界", 79)+"-交付物-v1.md" {
		t.Fatal(params, err)
	}
}

func TestApprovalAndPlanningSeparate(t *testing.T) {
	a, req := accessFixture(t)
	path := "/api/changes?projectId=default"
	x := claimed(t, a, "document", "")
	body := "已核验\n```handoff-change\n" + `{"field":"memory","content":"草稿约定","reason":"已验收"}` + "\n```"
	x = mustAct(t, a, Request{Action: "import-result", ID: x.ID, Report: x.returnMarker() + "\n" + body})
	var log struct {
		Changes  []projectChange
		Versions []versionInfo
	}
	read := func() {
		t.Helper()
		if err := json.Unmarshal([]byte(req("owner", path, "", 200)), &log); err != nil {
			t.Fatal(err)
		}
	}
	read()
	if len(log.Changes) > 0 {
		t.Fatal("unapproved proposal")
	}
	req("owner", path, fmt.Sprintf(`{"action":"propose","task":%q,"field":"goal","content":"x","reason":"y","revision":1}`, x.ID), 409)
	x = mustAct(t, a, Request{Action: "approve", ID: x.ID, Version: 1})
	read()
	if len(log.Changes) != 1 || len(log.Versions) != 1 {
		t.Fatal(log)
	}
	c := log.Changes[0]
	if c.State != "pending" || c.Task != x.ID || c.Version != 1 || c.Content != "草稿约定" {
		t.Fatal(c)
	}
	p, _ := a.project(defaultProject)
	if p.Memory != "" {
		t.Fatal("changed without approval")
	}
	q := fmt.Sprintf(`{"action":"accept","id":%q,"revision":1,"final":"已确认的记忆"}`, c.ID)
	req("bob", path, q, 409)
	req("bob", "/api/projects", `{"id":"default","revision":1,"name":"越权","manager":"bob"}`, 409)
	req("owner", path, q, 200)
	req("owner", path, q, 409)
	after := claimed(t, a, "document", "")
	if !strings.Contains(handoffMarkdown(after, 0), "已确认的记忆") || strings.Contains(handoffMarkdown(x, 1), "已确认的记忆") {
		t.Fatal("memory snapshot")
	}
	req("bob", path, `{"action":"rollback","revision":2,"target":1}`, 409)
	req("owner", path, `{"action":"rollback","revision":2,"target":1}`, 200)
	read()
	p, _ = a.project(defaultProject)
	if p.Memory != "" || p.Revision != 3 || len(log.Versions) != 3 || log.Changes[0].State != "accepted" || log.Versions[1].ChangeID != c.ID {
		t.Fatal(log, p)
	}
	if !strings.Contains(req("owner", path+"&revision=2", "", 200), "已确认的记忆") {
		t.Fatal("lost snapshot")
	}
	stored, _ := a.get(x.ID)
	if stored.Status != "delivered" || stored.Versions[0].Body != body {
		t.Fatal("delivery changed")
	}
}

func TestChangeAccessAndConflict(t *testing.T) {
	a, req := accessFixture(t)
	p, err := a.saveProject("owner", Project{Name: "保密", Private: true, Members: []string{"bob"}, Architecture: "原架构"})
	if err != nil {
		t.Fatal(err)
	}
	path := "/api/changes?projectId=" + p.ID
	req("eve", path, "", 404)
	req("eve", path+"&revision=1", "", 404)
	x := mustAct(t, a, Request{Action: "create", ProjectID: p.ID, Lane: "document", Title: "设计", Criteria: "验收"})
	act := func(q Request) Task {
		q.ID = x.ID
		y, err := a.teamAction("bob", q)
		if err != nil {
			t.Fatal(err)
		}
		return y
	}
	x = act(Request{Action: "claim"})
	act(Request{Action: "import-result", Report: x.returnMarker() + "\n文档"})
	act(Request{Action: "approve", Version: 1})
	q := fmt.Sprintf(`{"action":"propose","task":%q,"field":"architecture","revision":1,"content":"增补","reason":"说明"}`, x.ID)
	req("owner", "/api/changes?projectId=default", q, 409)
	var c projectChange
	if err = json.Unmarshal([]byte(req("bob", path, q, 200)), &c); err != nil {
		t.Fatal(err)
	}
	req("bob", path, fmt.Sprintf(`{"action":"reject","id":%q}`, c.ID), 409)
	p.Architecture = "新内容"
	p.Members = nil
	p, err = a.saveProject("owner", p)
	if err != nil {
		t.Fatal(err)
	}
	req("bob", path, "", 404)
	req("owner", path, fmt.Sprintf(`{"action":"accept","id":%q,"revision":2,"final":"覆盖"}`, c.ID), 409)
	req("owner", path, fmt.Sprintf(`{"action":"reject","id":%q}`, c.ID), 200)
	req("owner", path, `{"action":"rollback","revision":2,"target":1}`, 200)
	p, _ = a.project(p.ID)
	if !p.Private || p.allows("bob") || p.Architecture != "原架构" || p.Revision != 3 {
		t.Fatal(p)
	}
}

func TestSnapshotAtomic(t *testing.T) {
	a, _ := accessFixture(t)
	p, _ := a.project(defaultProject)
	if _, err := a.db.query("CREATE TRIGGER fail_version BEFORE INSERT ON project_history BEGIN SELECT RAISE(ABORT,'test'); END"); err != nil {
		t.Fatal(err)
	}
	p.Goal = "不可单独保存"
	if _, err := a.saveProject("owner", p); err == nil {
		t.Fatal("missing transaction failure")
	}
	read, _ := a.project(p.ID)
	if read.Goal == p.Goal || read.Revision != p.Revision {
		t.Fatal("partial update")
	}
}
