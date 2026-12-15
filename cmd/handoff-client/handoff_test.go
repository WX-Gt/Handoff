package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLocalHandoff(t *testing.T) {
	results := make(chan string, 3)
	seq := 0
	proof := ""
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Action, Device, ID string
			Seq                int
			Files              map[string]string
		}
		if json.NewDecoder(r.Body).Decode(&q) != nil || q.ID != "task" || r.Header.Get("Cookie") != "handoff_cluster=session" || r.Header.Get("X-Handoff-Session") != "tag" || q.Device == "" && q.Action != "status" || proof != "" && q.Device != proof {
			http.Error(w, "denied", 403)
			return
		}
		proof = q.Device
		switch q.Action {
		case "status":
			json.NewEncoder(w).Encode(deviceReply{})
		case "mount":
			json.NewEncoder(w).Encode(deviceReply{Files: map[string]string{"TASK.md": "本机任务", ".handoff/memory.md": "记忆", "PROGRESS.md": "progress", "RESULT.md": "result", "DRAFT.md": ""}, Writable: []string{"RESULT.md", "PROGRESS.md", "DRAFT.md"}})
		case "publish-device":
			if q.Seq != seq || len(q.Files) != 3 {
				t.Error("invalid payload")
			}
			seq++
			results <- q.Files["DRAFT.md"] + " " + q.Files["RESULT.md"]
			json.NewEncoder(w).Encode(deviceReply{Seq: seq, Done: strings.Contains(q.Files["RESULT.md"], "done")})
		case "check-device":
			json.NewEncoder(w).Encode(deviceReply{Seq: seq})
		default:
			t.Error("unexpected operation")
		}
	}))
	defer server.Close()
	handler := deviceHandoff(http.DefaultTransport, server.URL, t.TempDir())
	call := func(tag string, status int) string {
		t.Helper()
		r := httptest.NewRequest("POST", "/api/local/handoff", strings.NewReader(`{"action":"open","id":"task","run":"12345678901234567890","path":"C:/ignored"}`))
		r.Header.Set("Origin", "http://"+r.Host)
		r.Header.Set("Content-Type", "application/json")
		r.AddCookie(&http.Cookie{Name: cookieName, Value: "session"})
		r.Header.Set("X-Handoff-Session", tag)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatal(w.Code, w.Body.String())
		}
		var reply struct{ Path string }
		json.Unmarshal(w.Body.Bytes(), &reply)
		return reply.Path
	}
	call("", 403)
	p := call("tag", 200)
	if b, err := os.ReadFile(p); err != nil || string(b) != "本机任务" || !filepath.IsAbs(p) {
		t.Fatal("not materialized")
	}
	dir := filepath.Dir(p)
	if _, err := os.Stat(filepath.Join(dir, ".handoff", "memory.md")); err != nil {
		t.Fatal(err)
	}
	if e := os.WriteFile(filepath.Join(dir, "DRAFT.md"), []byte("草稿"), 0600); e != nil {
		t.Fatal(e)
	}
	if call("bad", 409) != "" {
		t.Fatal("unauthorized path")
	}
	if call("tag", 200) != p {
		t.Fatal("lost batch")
	}
	select {
	case v := <-results:
		if v != "草稿 result" {
			t.Fatal(v)
		}
	case <-time.After(time.Second):
		t.Fatal("draft not received")
	}
	if e := os.WriteFile(filepath.Join(dir, "RESULT.md"), []byte("done"), 0600); e != nil {
		t.Fatal(e)
	}
	select {
	case v := <-results:
		if v != "草稿 done" {
			t.Fatal(v)
		}
	case <-time.After(7 * time.Second):
		t.Fatal("result not received")
	}
}
