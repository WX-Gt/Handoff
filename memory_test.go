package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTaskScopedMemory(t *testing.T) {
	p := localMemory{}
	for _, c := range []struct{ q, r, id string }{{"校验离职权限", "研发", "E2"}, {"异步队列", "研发", "E1"}, {"界面色彩", "研发", ""}, {"批量导出", "产品", "P1"}} {
		rows, _ := p.Search(Task{Title: c.q}, c.r)
		if c.id == "" && len(rows) != 0 || c.id != "" && (len(rows) != 1 || rows[0].ID != c.id) {
			t.Fatal(c, rows)
		}
	}
}
func TestReceiverGetsSelectedMemory(t *testing.T) {
	var requests []string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var v map[string]any
		json.NewDecoder(r.Body).Decode(&v)
		raw, _ := json.Marshal(v)
		requests = append(requests, string(raw))
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": "产品交接标记"}}}})
	}))
	defer s.Close()
	t.Setenv("HANDOFF_AGENT", "")
	t.Setenv("HANDOFF_MEMORY", "local")
	t.Setenv("HANDOFF_MODEL", "model")
	t.Setenv("HANDOFF_API_KEY", "test")
	t.Setenv("HANDOFF_BASE_URL", s.URL)
	d, e := generate(Task{Title: "离职权限"})
	if e != nil || len(requests) != 2 || strings.Contains(requests[0], "E2") || !strings.Contains(requests[1], "E2") || strings.Contains(requests[1], "E1") || !strings.Contains(requests[1], "产品交接标记") || len(d.Memory["研发"]) != 1 {
		t.Fatal(e, requests, d)
	}
}
