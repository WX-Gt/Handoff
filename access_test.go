package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func accessFixture(t *testing.T) (*App, func(string, string, string, int) string) {
	a := offlineApp(t)
	for _, user := range []string{"owner", "bob", "eve"} {
		if _, err := a.db.query("INSERT INTO users VALUES(?, 'salt','hash')", user); err != nil {
			t.Fatal(err)
		}
		if _, err := a.db.query("INSERT INTO sessions VALUES(?,?,unixepoch()+600)", user, user); err != nil {
			t.Fatal(err)
		}
	}
	h := a.teamHandler()
	return a, func(user, path, body string, status int) string {
		t.Helper()
		method := "GET"
		if body != "" {
			method = "POST"
		}
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.AddCookie(&http.Cookie{Name: a.cookieName(), Value: user})
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s got %d expected %d", user, path, w.Code, status)
		}
		return w.Body.String()
	}
}

func TestPrivateVisibility(t *testing.T) {
	a, req := accessFixture(t)
	var p Project
	raw := req("owner", "/api/projects", `{"name":"hidden-project","private":true,"members":["bob"]}`, 200)
	if json.Unmarshal([]byte(raw), &p) != nil {
		t.Fatal(raw)
	}
	x := mustAct(t, a, Request{Action: "create", Title: "hidden-task", Criteria: "ok", Lane: "document", ProjectID: p.ID})
	for _, path := range []string{"/api/projects", "/api/board?summary=1", "/api/board"} {
		if !strings.Contains(req("bob", path, "", 200), "hidden-") {
			t.Fatal("member missing", path)
		}
		if strings.Contains(req("eve", path, "", 200), "hidden-") {
			t.Fatal("private data visible", path)
		}
	}
	for _, q := range []Request{{Action: "claim", ID: x.ID, Actor: "bob"}, {Action: "create", ProjectID: p.ID, Title: "test", Criteria: "x"}} {
		if _, err := a.teamAction("eve", q); err == nil {
			t.Fatal("unauthorized action", q)
		}
	}
	if _, err := a.teamAction("owner", Request{Action: "create", ProjectID: p.ID, Title: "test", Criteria: "x", Recipient: "eve"}); err == nil {
		t.Fatal("nonmember recipient")
	}
	x = mustAct(t, a, Request{Action: "claim", ID: x.ID})
	x = mustAct(t, a, Request{Action: "import-result", ID: x.ID, Report: x.returnMarker() + "\nsecret"})
	x = mustAct(t, a, Request{Action: "approve", ID: x.ID, Version: 1})
	if x.Published != "" {
		t.Fatal("private document published to shared folder")
	}
	for _, path := range []string{"/api/tasks/", "/handoff/", "/delivery/"} {
		req("bob", path+x.ID, "", 200)
		req("eve", path+x.ID, "", 404)
	}
	req("eve", "/api/grant", `{"action":"issue","id":"`+x.ID+`"}`, 403)
	req("owner", "/api/projects", `{"name":"hidden-project","id":"`+p.ID+`","private":true,"revision":1}`, 200)
	req("bob", "/delivery/"+x.ID, "", 404)
	if strings.Contains(req("bob", "/api/board?summary=1", "", 200), "hidden-task") {
		t.Fatal("stale summary")
	}
	req("owner", "/api/projects", `{"name":"bad","private":true,"members":["unknown"]}`, 409)
}

func TestMoveIndependentTask(t *testing.T) {
	a, _ := accessFixture(t)
	p, err := a.saveProject("owner", Project{Name: "目标项目", Goal: "新资料"})
	if err != nil {
		t.Fatal(err)
	}
	x := claimed(t, a, "document", "")
	q := Request{Action: "move", ID: x.ID, ProjectID: p.ID, Phase: "later"}
	if _, err := a.teamAction("eve", q); err == nil {
		t.Fatal("not creator")
	}
	y := mustAct(t, a, q)
	if y.ProjectID != p.ID || y.Phase != "later" || y.ID != x.ID || y.returnMarker() == x.returnMarker() || !strings.Contains(handoffMarkdown(y, 0), "新资料") {
		t.Fatal(y)
	}
	q.ProjectID = defaultProject
	mustAct(t, a, Request{Action: "import-result", ID: y.ID, Report: y.returnMarker() + "\nnew"})
	if _, err := a.teamAction("owner", q); err == nil {
		t.Fatal("moved review")
	}
	parent := claimed(t, a, "document", "")
	child := claimed(t, a, "document", parent.ID)
	for _, task := range []Task{parent, child} {
		q.ID = task.ID
		q.ProjectID = p.ID
		if _, err := a.teamAction("owner", q); err == nil {
			t.Fatal("split task tree")
		}
	}
}

func TestStaleTabGuard(t *testing.T) {
	a, req := accessFixture(t)
	var me struct{ SessionTag string }
	if err := json.Unmarshal([]byte(req("owner", "/api/me", "", 200)), &me); err != nil || me.SessionTag == "" {
		t.Fatal("missing tab binding")
	}
	h := a.teamHandler()
	for _, path := range []string{"/api/projects", "/api/action", "/api/grant", "/api/logout", "/api/board", "/api/events", "/delivery/demo", "/handoff/demo"} {
		method := "POST"
		if path == "/api/board" || path == "/api/events" || strings.HasPrefix(path, "/delivery/") || strings.HasPrefix(path, "/handoff/") {
			method = "GET"
		}
		r := httptest.NewRequest(method, path, strings.NewReader(`{"action":"create","name":"old","title":"old","criteria":"old"}`))
		r.Header.Set("Content-Type", "application/json")
		r.AddCookie(&http.Cookie{Name: a.cookieName(), Value: "bob"})
		if method == "GET" {
			r.URL.RawQuery = "sessionTag=" + me.SessionTag
		} else {
			r.Header.Set("X-Handoff-Session", me.SessionTag)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 401 {
			t.Fatalf("stale %s got %d", path, w.Code)
		}
	}
	req("bob", "/api/board", "", 200)
	if _, err := a.db.query("UPDATE sessions SET expires=0 WHERE id='owner'"); err != nil {
		t.Fatal(err)
	}
	req("owner", "/api/board", "", 401)
}

func TestProjectAccessChange(t *testing.T) {
	a, req := accessFixture(t)
	p, err := a.saveProject("owner", Project{Name: "原共享项目"})
	if err != nil {
		t.Fatal(err)
	}
	x := mustAct(t, a, Request{Action: "create", Title: "评估", Criteria: "评估", Lane: "document", ProjectID: p.ID})
	x = mustAct(t, a, Request{Action: "claim", ID: x.ID})
	issue := func() string {
		var res struct{ Token string }
		body := req("owner", "/api/grant", `{"id":"`+x.ID+`","action":"issue"}`, 200)
		if json.Unmarshal([]byte(body), &res) != nil || res.Token == "" {
			t.Fatal("no grant")
		}
		return res.Token
	}
	check := func(token string, code int) {
		r := httptest.NewRequest("GET", "/api/agent/"+x.ID, nil)
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		a.teamHandler().ServeHTTP(w, r)
		if w.Code != code {
			t.Fatalf("expected %d, got %d", code, w.Code)
		}
	}
	k := issue()
	if _, err = a.teamAction("owner", Request{Action: "move", ID: x.ID, ProjectID: defaultProject, Phase: "now"}); err == nil {
		t.Fatal("moved while token active")
	}
	p.Private = true
	p.Members = []string{"bob"}
	p, err = a.saveProject("owner", p)
	if err != nil {
		t.Fatal(err)
	}
	check(k, 403)
	k = issue()
	check(k, 200)
	p.Members = nil
	p, err = a.saveProject("owner", p)
	if err != nil {
		t.Fatal(err)
	}
	check(k, 403)
	p.Private = false
	if _, err = a.saveProject("owner", p); err == nil {
		t.Fatal("exposed private history")
	}
	if _, err = a.saveProject("owner", Project{ID: defaultProject, Name: "默认", Revision: 1, Private: true}); err == nil {
		t.Fatal("hid shared workspace")
	}
}

func TestPrivateAccessAfterRestart(t *testing.T) {
	dir := t.TempDir()
	a, err := newApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err = a.teamInit(); err != nil {
		t.Fatal(err)
	}
	p, err := a.saveProject("owner", Project{Name: "保密项目", Private: true})
	if err != nil {
		t.Fatal(err)
	}
	mustAct(t, a, Request{Action: "create", Title: "内部任务", Criteria: "内部", ProjectID: p.ID})
	if _, err = a.db.query("INSERT INTO sessions VALUES('other','other',unixepoch()+120)"); err != nil {
		t.Fatal(err)
	}
	a.db.Close()
	a, err = newApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	for _, path := range []string{"/api/projects", "/api/board", "/api/board?summary=1"} {
		r := httptest.NewRequest("GET", path, nil)
		r.AddCookie(&http.Cookie{Name: a.cookieName(), Value: "other"})
		w := httptest.NewRecorder()
		a.teamHandler().ServeHTTP(w, r)
		if w.Code != 200 || strings.Contains(w.Body.String(), p.ID) {
			t.Fatal("unexpected visibility after restart", path)
		}
	}
}
