package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestAssistantDraft(t *testing.T) {
	a, _ := accessFixture(t)
	p, err := a.saveProject("owner", Project{Name: "test", Private: true, Goal: "project-only-hint"})
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Messages []struct{ Content string } }
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil || len(in.Messages) != 2 {
			t.Error("model payload")
			return
		}
		if strings.Contains(in.Messages[1].Content, "project-only-hint") != (calls == 1) {
			t.Error("context preference")
		}
		calls++
		jsonOut(w, 200, map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": `{"title":"看板搜索","criteria":"验证标题筛选","phase":"now","lane":"frontend","agent":"codex","resourceKeys":["access:KEY"]}`}}}})
	}))
	defer srv.Close()
	t.Setenv("HANDOFF_BASE_URL", srv.URL)
	t.Setenv("HANDOFF_MODEL", "test")
	t.Setenv("HANDOFF_API_KEY", "test")
	t.Setenv("HANDOFF_AGENT", "")
	h := a.teamHandler()
	q := draftRequest{Engine: "api", ProjectID: p.ID, Revision: p.Revision, Instruction: "增加看板搜索", Draft: draftFields{Lane: "frontend", Phase: "now"}}
	run := func(user string, want int) {
		t.Helper()
		const origin = "http://127.0.0.1:8768"
		r := httptest.NewRequest("POST", origin+"/api/task-draft", strings.NewReader(asJSON(q)))
		r.AddCookie(&http.Cookie{Name: a.cookieName(), Value: user})
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", origin)
		r.Header.Set("X-Handoff-Session", digest("handoff-tab:"+user))
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatal(w.Code, w.Body.String())
		}
		if want == 200 && (!strings.Contains(w.Body.String(), "看板搜索") || strings.Contains(w.Body.String(), "agent") || strings.Contains(w.Body.String(), "resourceKeys")) {
			t.Fatal(w.Body.String())
		}
	}
	run("bob", 403)
	run("owner", 200)
	q.Context = true
	run("owner", 200)
	q.Revision++
	run("owner", 409)
	q.Revision--
	q.Instruction = "password=supersecret"
	run("owner", 400)
	if calls != 2 {
		t.Fatal(calls)
	}
	if tasks, e := a.list(); e != nil || len(tasks) != 0 {
		t.Fatal("draft published unexpectedly")
	}
	for _, bad := range []string{"null", "not json", `{"title":"x","criteria":"x","phase":"now","lane":"bad"}`} {
		if _, e := parseTaskDraft(bad); e == nil {
			t.Fatal("accepted malformed output")
		}
	}
}

// Only runs on explicit request. Never send a user task or project information.
func TestAssistantLive(t *testing.T) {
	engine := os.Getenv("HANDOFF_TEST_DRAFT_ENGINE")
	if engine == "" {
		t.Skip("optional live synthetic draft")
	}
	ctx, cancel := context.WithTimeout(context.Background(), draftingTimeout(engine))
	defer cancel()
	raw, e := askTaskDraft(ctx, engine, `{"instruction":"给示例任务看板添加标题搜索，清空关键词后显示全部任务","draft":{"phase":"now"}}`)
	if e != nil {
		t.Fatal(e)
	}
	d, e := parseTaskDraft(raw)
	if e != nil || d.Lane != "frontend" || !strings.Contains(d.Criteria, "搜索") {
		t.Fatal("draft did not pass validation", e)
	}
	t.Log(engine, "valid draft", d.Lane, len([]rune(d.Criteria)))
}
