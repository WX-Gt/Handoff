package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

type agentFixture struct {
	t   *testing.T
	app *App
	dir string
	id  string
	key string
	h   http.Handler
}

func makeAgent(t *testing.T, lane string) *agentFixture {
	t.Helper()
	t.Setenv("HANDOFF_MEMORY", "local")
	t.Setenv("HANDOFF_REVIEW_BY_CREATOR", "1")
	f := &agentFixture{t: t, dir: t.TempDir()}
	f.open()
	t.Cleanup(func() { f.app.db.Close() })
	if _, err := f.app.db.query("INSERT INTO sessions VALUES('session-owner','dev',unixepoch()+300)"); err != nil {
		t.Fatal(err)
	}
	task, err := f.app.teamAction("lead", Request{Action: "create", Lane: lane, Title: "会议室预约", Criteria: "支持相邻时段"})
	if err != nil {
		t.Fatal(err)
	}
	task, err = f.app.teamAction("dev", Request{Action: "claim", ID: task.ID})
	if err != nil {
		t.Fatal(err)
	}
	f.id = task.ID
	f.key = f.call("/api/grant", asJSON(map[string]string{"action": "issue", "id": f.id}), 200)["token"].(string)
	return f
}
func (f *agentFixture) open() {
	var err error
	f.app, err = newApp(f.dir)
	if err != nil {
		f.t.Fatal(err)
	}
	if err = f.app.teamInit(); err != nil {
		f.t.Fatal(err)
	}
	f.h = f.app.teamHandler()
}

func (f *agentFixture) send(path, body string) *httptest.ResponseRecorder {
	method := "GET"
	if body != "" {
		method = "POST"
	}
	member := strings.HasPrefix(path, "/api/")
	if !member {
		path = "/api/agent/" + f.id + path
	}
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	if member {
		r.AddCookie(&http.Cookie{Name: f.app.cookieName(), Value: "session-owner"})
	} else {
		r.Header.Set("Authorization", "Bearer "+f.key)
	}
	w := httptest.NewRecorder()
	f.h.ServeHTTP(w, r)
	return w
}
func (f *agentFixture) call(path, body string, want int) map[string]any {
	f.t.Helper()
	w := f.send(path, body)
	if w.Code != want {
		f.t.Fatalf("%s got %d want %d: %.250s", path, w.Code, want, w.Body.String())
	}
	var out map[string]any
	if e := json.Unmarshal(w.Body.Bytes(), &out); e != nil {
		f.t.Fatal(e)
	}
	return out
}

func TestAgentDirectCycle(t *testing.T) {
	for _, lane := range []string{"backend", "frontend", "document"} {
		t.Run(lane, func(t *testing.T) {
			f := makeAgent(t, lane)
			ctx := f.call("", "", 200)
			if !strings.Contains(asJSON(ctx["operations"]), "submit") || !strings.Contains(asJSON(ctx["sources"]), "任务发布人负责") {
				t.Fatal("wrong permissions")
			}
			first := `{"base":0,"seq":0,"key":"check-001","text":"完成解析","draft":"private scratch"}`
			f.call("/checkpoint", first, 200)
			if f.call("/checkpoint", first, 200)["duplicate"] != true {
				t.Fatal("retry not deduplicated")
			}
			f.call("/checkpoint", strings.Replace(first, "scratch", "different", 1), 409)
			f.call("/progress", `{"base":0,"seq":0,"key":"update-1","text":"旧记录"}`, 409)
			f.call("/progress", `{"base":0,"seq":1,"key":"update-2","text":"测试完成"}`, 200)
			f.app.db.Close()
			f.open()
			c := f.call("/checkpoint", "", 200)["checkpoint"].(map[string]any)
			if c["draft"] != "private scratch" || c["progress"] != "测试完成" || c["seq"] != float64(2) {
				t.Fatal(c)
			}
			for _, path := range []string{"/api/board", "/api/board?summary=1", "/api/tasks/" + f.id, "", "/feedback"} {
				got := f.send(path, "")
				if got.Code != 200 || strings.Contains(got.Body.String(), "private scratch") {
					t.Fatalf("draft exposure %s", path)
				}
			}
			log := f.send("/api/file-handoff", asJSON(map[string]string{"id": f.id, "action": "history"}))
			if log.Code != 200 || strings.Count(log.Body.String(), "Agent API") != 2 || strings.Contains(log.Body.String(), "private scratch") {
				t.Fatal(log.Body.String())
			}
			body := map[string]string{"backend": "package demo\n", "frontend": "export default function Page(){return null}\n", "document": "# 报告\n"}[lane]
			payload := asJSON(map[string]any{"base": 0, "seq": 2, "text": body, "summary": "完成交付", "tests": "回归通过", "key": "release-1"})
			d := f.call("/submit", payload, 200)
			if d["status"] != "review" || d["version"] != float64(1) {
				t.Fatal(d)
			}
			f.call("/submit", strings.Replace(payload, "回归通过", "changed", 1), 409)
			if f.call("/submit", payload, 200)["duplicate"] != true {
				t.Fatal("lost receipt")
			}
			if strings.Contains(asJSON(f.call("/checkpoint", "", 200)), "private scratch") {
				t.Fatal("stale checkpoint")
			}
			if _, e := f.app.teamAction("dev", Request{Action: "approve", ID: f.id, Version: 1}); e == nil {
				t.Fatal("self review")
			}
			if _, e := f.app.teamAction("lead", Request{Action: "reject", ID: f.id, Version: 1, Feedback: "增加回归"}); e != nil {
				t.Fatal(e)
			}
			fb := f.call("/feedback", "", 200)
			if fb["baseVersion"] != float64(1) || fb["status"] != "ready" || !strings.Contains(asJSON(fb["feedback"]), "增加回归") {
				t.Fatal(fb)
			}
			f.call("/submit", strings.Replace(payload, "release-1", "release-2", 1), 409)
			f.call("/submit", asJSON(map[string]any{"base": 1, "seq": 0, "key": "release-2", "text": body, "tests": "新记录"}), 200)
			task, e := f.app.teamAction("lead", Request{Action: "approve", ID: f.id, Version: 2})
			if e != nil {
				t.Fatal(e)
			}
			data, e := os.ReadFile(filepath.Join(f.dir, task.File))
			if e != nil || lane != "document" && string(data) != body || lane == "document" && !strings.Contains(string(data), body) {
				t.Fatal(e, string(data))
			}
			if len(task.Versions) != 2 || task.Versions[1].Tests != "新记录" || task.Events[2].Source != "agent-api" {
				t.Fatal("version mismatch")
			}
			f.call("/progress", `{"base":2,"key":"update-3","text":"已完成"}`, 409)
		})
	}
}

func TestAgentInputAndIsolation(t *testing.T) {
	f := makeAgent(t, "backend")
	msg := `{"base":0,"key":"example-1","text":"ok"}`
	f.call("/feedback", msg, 405)
	f.call("/submit", "", 405)
	f.call("/approve", msg, 404)
	f.call("/submit", msg+msg, 400)
	f.call("/submit", strings.Replace(msg, "ok", "~~~go", 1), 400)
	f.call("/submit", strings.Replace(msg, "ok", f.key, 1), 400)
	f.call("/progress", strings.Replace(msg, "ok", strings.Repeat("a", 32769), 1), 400)
	f.call("/submit", strings.Replace(msg, "ok", strings.Repeat("a", 512*1024+1), 1), 400)
	f.call("/checkpoint", `{"base":0,"key":"example-1","text":"ok","draft":"password=notpublic"}`, 400)
	f.call("/submit", `{"base":0,"key":"example-1","text":"ok","kitRevision":99}`, 409)
	f.call("/submit", `{"action":"approve","base":0,"key":"example-1","text":"ok"}`, 400)
	f.call("/submit", `{"base":0,"key":"example-1","text":"ok","status":"delivered"}`, 400)
	f.call("", `{"base":0,"action":"document-draft","key":"example-1","text":"ok"}`, 409)
	task, _ := f.app.get(f.id)
	task.FileRun = "active"
	if _, e := f.app.save(task); e != nil {
		t.Fatal(e)
	}
	for _, op := range []string{"/submit", "/progress", "/checkpoint"} {
		f.call(op, msg, 409)
	}
	task.FileRun = ""
	task.SyncRun = true
	if _, e := f.app.save(task); e != nil {
		t.Fatal(e)
	}
	f.call("/submit", msg, 409)
}

func TestAgentHTTPContract(t *testing.T) {
	f := makeAgent(t, "document")
	for _, tc := range []struct {
		content, origin string
		status          int
	}{
		{"text/plain", "", 403},
		{"application/json; charset=utf-16", "", 403},
		{"application/json; charset=UTF-8", "https://other.example", 403},
		{"application/json; charset=utf-8", "", 200},
	} {
		r := httptest.NewRequest("POST", "/api/agent/"+f.id+"/progress", strings.NewReader(`{"base":0,"text":"检查中","key":"request-0001"}`))
		r.Header.Set("Content-Type", tc.content)
		r.Header.Set("Origin", tc.origin)
		r.Header.Set("Authorization", "Bearer "+f.key)
		w := httptest.NewRecorder()
		f.h.ServeHTTP(w, r)
		if w.Code != tc.status {
			t.Fatalf("%s: expected %d, got %d", tc.content, tc.status, w.Code)
		}
	}
	if f.call("/feedback", "", 200)["seq"] != float64(1) {
		t.Fatal("expected exactly one update")
	}
}

func TestAgentCommitAtomic(t *testing.T) {
	f := makeAgent(t, "document")
	if _, e := f.app.db.query("CREATE TRIGGER break_log BEFORE INSERT ON work_log BEGIN SELECT RAISE(ABORT,'failed'); END"); e != nil {
		t.Fatal(e)
	}
	msg := `{"base":0,"key":"example-1","text":"ok","draft":"abc"}`
	f.call("/checkpoint", msg, 500)
	rows, e := f.app.db.query("SELECT task FROM agent_drafts")
	if e != nil || len(rows) != 0 {
		t.Fatal("partial save")
	}
	if _, e = f.app.db.query("DROP TRIGGER break_log"); e != nil {
		t.Fatal(e)
	}
	f.call("/checkpoint", msg, 200)
	var wg sync.WaitGroup
	result := make(chan int, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			result <- f.send("/submit", fmt.Sprintf(`{"base":0,"key":"submit-%d","text":"ok"}`, i)).Code
		}()
	}
	wg.Wait()
	close(result)
	count := 0
	for status := range result {
		if status == 200 {
			count++
		} else if status != 409 {
			t.Fatal(status)
		}
	}
	if count != 1 {
		t.Fatal(count)
	}
}
