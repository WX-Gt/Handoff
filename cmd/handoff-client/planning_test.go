package main

import (
	"context"
	"encoding/json"
	"handoff.local/demo/internal/agentcli"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestDevicePlannerUsesVerifiedPreview(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "planner-test.exe")
	if data, err := exec.Command("go", "build", "-o", exe, "../../testdata/fakecli").CombinedOutput(); err != nil {
		t.Fatalf("test double: %v %s", err, data)
	}
	t.Setenv("HANDOFF_CODEX_EXE", exe)
	t.Setenv("HANDOFF_CLAUDE_EXE", exe)
	const origin = "http://127.0.0.1:8771"
	const base = "123456789012345678901234"
	calls := 0
	svc := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		var q struct {
			Action, ProjectID, Prompt, Root string
			UseProxy                        *bool
		}
		if json.NewDecoder(r.Body).Decode(&q) != nil || q.Prompt != "" || q.Root != "" || q.Action != "preview" && q.Action != "state" || r.URL.Path != "/api/planning" || r.Header.Get("Origin") != origin || r.Header.Get("Cookie") != cookieName+"=owner" || r.Header.Get("X-Handoff-Session") != "session" {
			t.Error("unexpected request at coordinator")
		}
		if q.ProjectID != "p" {
			w.WriteHeader(403)
			return
		}
		if q.UseProxy != nil {
			t.Error("network preference left the device")
		}
		json.NewEncoder(w).Encode(map[string]string{"base": base, "prompt": `规划演练 {"base":"123456789012345678901234"}`})
	}))
	defer svc.Close()
	probes := 0
	pass := true
	h := plannerWithCheck(svc.Client().Transport, svc.URL, func(_ context.Context, agent string, enabled bool) (agentcli.Network, agentcli.Connection) {
		probes++
		if enabled {
			t.Error("direct preference was lost")
		}
		return agentcli.Network{}, agentcli.Connection{OK: pass, Route: "直连", Message: "连接失败"}
	})
	send := func(originHeader, id, action, engine, stamp string, status int) string {
		t.Helper()
		b, _ := json.Marshal(map[string]any{"projectId": id, "action": action, "base": stamp, "engine": engine, "useProxy": false, "prompt": "browser-supplied", "root": "C:/private"})
		r := httptest.NewRequest("POST", origin+"/api/local/planning", strings.NewReader(string(b)))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", originHeader)
		r.Header.Set("X-Handoff-Session", "session")
		r.AddCookie(&http.Cookie{Name: cookieName, Value: "owner"})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("want %d, got %d %s", status, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	send("https://example.com", "p", "generate", "device-codex", base, 403)
	if calls != 0 {
		t.Fatal("cross-origin request")
	}
	send(origin, "other", "generate", "device-codex", base, 403)
	send(origin, "p", "generate", "device-codex", "stale", 409)
	list := send(origin, "p", "state", "", "", 200)
	send(origin, "other", "check", "device-codex", "", 403)
	if probes != 0 {
		t.Fatal("probe ran without permission or for a stale preview")
	}
	pass = false
	if body := send(origin, "p", "generate", "device-codex", base, 409); !strings.Contains(body, "未调用模型") {
		t.Fatal(body)
	}
	pass = true
	send(origin, "p", "check", "device-codex", "", 200)
	send(origin, "p", "generate", "device-codex", base, 200)
	if probes != 2 {
		t.Fatal("did not reuse successful check")
	}
	for kind, want := range map[string]string{"timeout": "超时", "login": "codex login", "quota": "额度", "empty": "空结果"} {
		t.Run(kind, func(t *testing.T) {
			t.Setenv("FAKE_PLANNER_FAILURE", kind)
			msg := send(origin, "p", "generate", "device-codex", base, 409)
			if !strings.Contains(msg, want) || strings.Contains(msg, "private-sentinel") || strings.Contains(msg, "版本和额度") {
				t.Errorf("expected sanitized %s diagnosis, got %s", kind, msg)
			}
		})
	}
	t.Setenv("FAKE_PLANNER_FAILURE", "recover")
	for _, engine := range []string{"device-codex", "device-claude"} {
		if !strings.Contains(list, engine) {
			t.Fatal(list)
		}
		if out := send(origin, "p", "generate", engine, base, 200); !strings.Contains(out, "借阅合同") {
			t.Fatal(out)
		}
	}
}
