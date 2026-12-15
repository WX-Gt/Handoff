package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDelivery(t *testing.T) {
	dir := t.TempDir()
	a, e := newApp(dir)
	if e != nil {
		t.Fatal(e)
	}
	t.Setenv("HANDOFF_API_KEY", "")
	t.Setenv("HANDOFF_MODEL", "")
	call := func(r Request, ok bool) Task {
		x, e := a.action(r)
		if (e == nil) != ok {
			t.Fatalf("%s: %v", r.Action, e)
		}
		return x
	}
	r := Request{Action: "create", Title: "订单导出", Criteria: "权限和异步"}
	x := call(r, true)
	r.ID = x.ID
	r.Action = "approve"
	call(r, false)
	r.Owner = "测试"
	r.Action = "claim"
	call(r, true)
	r.Action = "run"
	call(r, true)
	r.Action = "reject"
	r.Version = 1
	r.Feedback = "补撤权"
	call(r, true)
	r.Action = "run"
	call(r, true)
	a.db.Close()
	a, e = newApp(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer a.db.Close()
	r.Action = "approve"
	call(r, false)
	r.Version = 2
	x = call(r, true)
	b, e := os.ReadFile(filepath.Join(dir, x.File))
	if e != nil || !strings.Contains(string(b), "补撤权") {
		t.Fatal("wrong artifact", e)
	}
	r.Action = "reject"
	call(r, false)
}
func TestRealAdapter(t *testing.T) {
	var calls int
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		var p map[string]any
		json.NewDecoder(r.Body).Decode(&p)
		raw, _ := json.Marshal(p)
		if r.Header.Get("Authorization") != "Bearer test" || !strings.Contains(string(raw), "临时要求") {
			t.Error("missing inputs")
		}
		fmt.Fprint(w, `{"choices":[{"message":{"content":"模型返回"}}]}`)
	}))
	defer s.Close()
	t.Setenv("HANDOFF_BASE_URL", s.URL)
	t.Setenv("HANDOFF_MODEL", "test")
	t.Setenv("HANDOFF_API_KEY", "test")
	d, e := generate(Task{Title: "临时要求"})
	if e != nil || calls != 2 || d.Mode != "live" {
		t.Fatal(e, calls, d)
	}
}
