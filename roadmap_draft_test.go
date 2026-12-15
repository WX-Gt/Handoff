package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRoadmapDraft(t *testing.T) {
	a, _ := accessFixture(t)
	p, err := a.saveProject("owner", Project{Name: "路线分析", Private: true, Members: []string{"bob"}, Memory: "private-memory", Goal: "跨设备接续", Now: "原计划"})
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range []Task{
		{ID: "one", ProjectID: p.ID, Title: "已验收样本", Status: "delivered", Owner: "private-name", Criteria: "private-criteria"},
		{ID: "two", ProjectID: p.ID, Title: "待验收样本", Status: "review", Phase: "next"},
		{ID: "three", ProjectID: p.ID, Title: "等待合入", Status: "delivered", WorkMode: "develop"},
		{ID: "other", ProjectID: defaultProject, Title: "private-other", Status: "open"},
	} {
		if _, err = a.save(row); err != nil {
			t.Fatal(err)
		}
	}
	q := map[string]any{"projectID": p.ID, "engine": "preview", "revision": p.Revision}
	call := func(who string, want int, bind bool) string {
		t.Helper()
		const origin = "http://127.0.0.1:8768"
		r := httptest.NewRequest("POST", origin+"/api/roadmap-draft", strings.NewReader(asJSON(q)))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", origin)
		if bind {
			r.Header.Set("X-Handoff-Session", digest("handoff-tab:"+who))
		}
		r.AddCookie(&http.Cookie{Name: a.cookieName(), Value: who})
		w := httptest.NewRecorder()
		a.teamHandler().ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("expected %d got %d %s", want, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	call("owner", 403, false)
	call("bob", 403, true)
	call("eve", 403, true)
	raw := call("owner", 200, true)
	var view struct {
		Base, Prompt string
		Evidence     roadmapEvidence
	}
	if err = json.Unmarshal([]byte(raw), &view); err != nil || view.Base == "" || strings.Contains(raw, "private-") || !strings.Contains(view.Prompt, "已验收样本") || !strings.Contains(view.Prompt, "待验收样本") || view.Evidence.Counts["merge"] != 1 {
		t.Fatal(raw)
	}
	q["engine"] = "external"
	q["base"] = view.Base
	good := roadmapReply{view.Base, []roadmapEdit{{"now", "- 新方向", "依据"}}}
	q["reply"] = asJSON(good)
	call("owner", 200, true)
	current, err := a.project(p.ID)
	if err != nil || current.Revision != p.Revision || current.Now != p.Now {
		t.Fatal("draft changed plan")
	}
	for _, bad := range []roadmapReply{
		{"wrong", good.Changes}, {view.Base, []roadmapEdit{{"goal", "目标", "理由"}}},
		{view.Base, []roadmapEdit{good.Changes[0], good.Changes[0]}},
		{view.Base, []roadmapEdit{{"next", "password=supersecret", "依据"}}},
		{view.Base, []roadmapEdit{{"now", strings.Repeat("字", 8001), "依据"}}},
	} {
		q["reply"] = asJSON(bad)
		call("owner", 400, true)
	}
	q["reply"] = asJSON(good)
	if _, err = a.save(Task{ID: "two", ProjectID: p.ID, Title: "待验收样本", Status: "delivered", Phase: "next"}); err != nil {
		t.Fatal(err)
	}
	call("owner", 409, true)
	q["revision"] = p.Revision + 1
	call("owner", 409, true)
	q["revision"] = p.Revision
	if _, err = a.save(Task{ID: "sensitive", ProjectID: p.ID, Title: "password=supersecret", Status: "open"}); err != nil {
		t.Fatal(err)
	}
	call("owner", 400, true)
}
