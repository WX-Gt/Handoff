package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"handoff.local/demo/internal/agentcli"
)

// Only run a coordinator-built preview for the signed-in project manager.
// The browser cannot supply a command, flags, working directory or free-form prompt.
func devicePlanner(tr http.RoundTripper, server string) http.Handler {
	return plannerWithCheck(tr, server, agentcli.CheckNetwork)
}

func plannerWithCheck(tr http.RoundTripper, server string, probe func(context.Context, string, bool) (agentcli.Network, agentcli.Connection)) http.Handler {
	client := &http.Client{Transport: tr, Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	var slot sync.Mutex
	type checkKey struct {
		session, project, engine string
		proxy                    bool
	}
	var last checkKey
	var until time.Time
	var route agentcli.Network
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		fail := func(n int, msg string) { w.WriteHeader(n); json.NewEncoder(w).Encode(map[string]string{"error": msg}) }
		cookie, err := r.Cookie(cookieName)
		tag := r.Header.Get("X-Handoff-Session")
		if err != nil || r.Method != "POST" || tag == "" || r.Header.Get("Origin") != "http://"+r.Host || r.Header.Get("Content-Type") != "application/json" {
			fail(403, "请在本机工作台打开规划")
			return
		}
		type plannerQuery struct {
			Action, ProjectID, Engine, Base, Instructions string
			Memory                                        bool
			Files                                         []string
			Revision                                      int
		}
		var in struct {
			plannerQuery
			UseProxy *bool
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&in) != nil || in.ProjectID == "" || (in.Action != "generate" && in.Action != "state" && in.Action != "check") {
			fail(400, "请检查本机规划请求")
			return
		}
		state, checking := in.Action == "state", in.Action == "check"
		q := plannerQuery{Action: "state", ProjectID: in.ProjectID}
		if !state && !checking {
			q = in.plannerQuery
			q.Action = "preview"
		}
		data, _ := json.Marshal(q)
		req, e := http.NewRequestWithContext(r.Context(), "POST", server+"/api/planning", bytes.NewReader(data))
		if e != nil {
			fail(500, "协调服务地址无效")
			return
		}
		req.Host = r.Host
		req.AddCookie(cookie)
		for _, k := range []string{"Content-Type", "Origin", "X-Handoff-Session"} {
			req.Header.Set(k, r.Header.Get(k))
		}
		res, e := client.Do(req)
		if e != nil {
			fail(502, "无法核对项目权限")
			return
		}
		defer res.Body.Close()
		if res.StatusCode != 200 {
			w.WriteHeader(res.StatusCode)
			io.Copy(w, io.LimitReader(res.Body, 4096))
			return
		}
		if state {
			var engines []string
			for _, name := range []string{"codex", "claude"} {
				if agentcli.Installed(name) {
					engines = append(engines, "device-"+name)
				}
			}
			json.NewEncoder(w).Encode(map[string]any{"engines": engines, "networkCheck": true})
			return
		}
		if in.Engine != "device-codex" && in.Engine != "device-claude" {
			fail(400, "未知本机模型")
			return
		}
		if !slot.TryLock() {
			fail(409, "本机正在生成规划")
			return
		}
		defer slot.Unlock()
		key := checkKey{tag, in.ProjectID, in.Engine, in.UseProxy == nil || *in.UseProxy}
		check := func() agentcli.Connection {
			var result agentcli.Connection
			until = time.Time{}
			route, result = probe(r.Context(), strings.TrimPrefix(in.Engine, "device-"), key.proxy)
			if result.OK {
				last = key
				until = time.Now().Add(30 * time.Second)
			}
			return result
		}
		if checking {
			json.NewEncoder(w).Encode(check())
			return
		}
		var preview struct{ Prompt, Base string }
		if json.NewDecoder(io.LimitReader(res.Body, 768<<10)).Decode(&preview) != nil || q.Base == "" || q.Base != preview.Base || preview.Prompt == "" {
			fail(409, "规划依据已变化，请重新预览")
			return
		}
		if last != key || !time.Now().Before(until) {
			if result := check(); !result.OK {
				fail(409, result.Message+"，未调用模型")
				return
			}
		}
		until = time.Time{}
		dir, e := os.MkdirTemp("", "handoff-planner-")
		if e != nil {
			fail(500, "无法准备规划临时目录")
			return
		}
		defer os.RemoveAll(dir)
		ctx, cancel := context.WithTimeout(route.Context(r.Context()), 165*time.Second)
		defer cancel()
		input := strings.NewReader("HANDOFF_PROJECT_PLAN\n" + preview.Prompt)
		var out []byte
		if q.Engine == "device-codex" {
			args := []string{"exec", "--ignore-user-config", "--disable", "shell_tool", "--disable", "apps", "-c", `web_search="disabled"`, "-c", `model_reasoning_effort="low"`, "--json", "--skip-git-repo-check", "--ephemeral", "--sandbox", "read-only", "-o"}
			out, e = agentcli.RunCodex(ctx, dir, args, input, func(string) {})
		} else {
			args := []string{"-p", "--tools", "", "--no-session-persistence", "--output-format", "text", "--strict-mcp-config", "--setting-sources", "user", "--disable-slash-commands", "--settings", `{"disableAllHooks":true}`}
			out, e = agentcli.RunClaude(ctx, dir, args, input, func(string) {})
		}
		if e != nil {
			if q.Engine == "device-codex" {
				fail(409, agentcli.PlanningFailure(e))
			} else if ctx.Err() == context.DeadlineExceeded {
				fail(409, "Claude Code 请求超时，请检查网络和代理后重试")
			} else {
				fail(409, "Claude Code 规划失败，请检查本机 CLI 状态")
			}
			return
		}
		if len(bytes.TrimSpace(out)) == 0 {
			fail(409, "本机模型返回空结果，请重试或切换主 Agent")
			return
		}
		if len(out) > 384<<10 {
			fail(409, "规划结果超过 384 KiB，请缩小规划范围后重试")
			return
		}
		json.NewEncoder(w).Encode(map[string]string{"reply": string(out)})
	})
}
