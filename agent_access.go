package main

import (
	"bytes"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

type Proposal struct {
	Text string `json:"text"`
	Base int    `json:"base"`
	At   string `json:"at"`
	Key  string `json:"key"`
}

func digest(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }
func (a *App) grant(w http.ResponseWriter, r *http.Request, u string) {
	w.Header().Set("Cache-Control", "no-store")
	a.mu.Lock()
	defer a.mu.Unlock()
	var q struct{ ID, Action string }
	if u == "" || r.Method != "POST" || json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(&q) != nil {
		jsonOut(w, 403, map[string]string{"error": "需要负责人登录"})
		return
	}
	t, e := a.get(q.ID)
	if e != nil || t.Remote || t.Owner != u || !a.accessible(t.ProjectID, u) {
		jsonOut(w, 403, map[string]string{"error": "仅任务负责人可授权"})
		return
	}
	if q.Action == "issue" && t.DispatchID == t.ID && len(t.Versions) == 0 {
		jsonOut(w, 409, map[string]string{"error": "调度目标正在自动汇总，请在子任务中授权"})
		return
	}
	if q.Action == "issue" && a.busy[t.ID] {
		jsonOut(w, 409, map[string]string{"error": "交接资料更新中，请稍后签发"})
		return
	}
	switch q.Action {
	case "issue":
		k := token()
		exp := time.Now().Add(time.Hour)
		_, e = a.db.query("INSERT OR REPLACE INTO agent_tokens(task,digest,expires) VALUES(?,?,?)", t.ID, digest(k), fmt.Sprint(exp.Unix()))
		if e == nil {
			jsonOut(w, 200, map[string]string{"token": k, "expires": exp.Format(time.RFC3339)})
			return
		}
	case "revoke":
		_, e = a.db.query("DELETE FROM agent_tokens WHERE task=?", t.ID)
		if e == nil {
			jsonOut(w, 200, map[string]bool{"revoked": true})
			return
		}
	default:
		jsonOut(w, 400, map[string]string{"error": "未知操作"})
		return
	}
	jsonOut(w, 500, map[string]string{"error": "授权未保存"})
}
func (a *App) agentAccess(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	fail := func(n int, s string) { jsonOut(w, n, map[string]string{"error": s}) }
	id, op, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/api/agent/"), "/")
	k, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || len(k) != 64 {
		fail(401, "需要任务凭据")
		return
	}
	switch op {
	case "", "progress", "checkpoint", "submit", "feedback":
	default:
		fail(404, "未知任务接口")
		return
	}
	if r.Method == "GET" && op != "" && op != "feedback" && op != "checkpoint" ||
		r.Method == "POST" && op == "feedback" || r.Method != "GET" && r.Method != "POST" {
		fail(405, "该接口不支持此请求方法")
		return
	}
	// Read the bounded request before locking the task. Recheck the grant inside
	// the same critical section as the write, including on idempotent retries.
	var q agentWrite
	if r.Method == "POST" {
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4<<20))
		if err != nil {
			fail(413, "请求超过 4 MiB 或读取失败")
			return
		}
		dec := json.NewDecoder(bytes.NewReader(body))
		dec.DisallowUnknownFields()
		if !utf8.Valid(body) || dec.Decode(&q) != nil || dec.Decode(new(any)) != io.EOF {
			fail(400, "请提交单个 UTF-8 JSON 对象并核对字段")
			return
		}
		if op != "" {
			if q.Action != "" && q.Action != op {
				fail(400, "操作与路径不一致")
				return
			}
			q.Action = op
		}
	}
	status, result := a.agentRequest(r, id, op, k, q)
	jsonOut(w, status, result)
}

func agentFailure(status int, message string) (int, any) {
	return status, map[string]string{"error": message}
}

// Never hold the application lock while a slow client reads a draft or source file.
func (a *App) agentRequest(r *http.Request, id, op, k string, q agentWrite) (int, any) {
	a.mu.Lock()
	defer a.mu.Unlock()
	rows, e := a.db.query("SELECT digest FROM agent_tokens WHERE task=? AND expires>unixepoch()", id)
	if e != nil || len(rows) != 1 || subtle.ConstantTimeCompare(rows[0], []byte(digest(k))) != 1 {
		return agentFailure(403, "凭据无效、已撤销或已过期")
	}
	t, e := a.get(id)
	if e != nil {
		return agentFailure(404, "任务不存在")
	}
	if a.busy[id] || t.Owner == "" || t.Remote || !a.accessible(t.ProjectID, t.Owner) {
		return agentFailure(409, "任务正在更新或已不可用")
	}
	if r.Method == "GET" {
		return a.readAgent(r, t, op)
	}
	return a.writeAgent(t, q, k)
}

func (a *App) readAgent(r *http.Request, t Task, op string) (int, any) {
	base := len(t.Versions)
	ctx := map[string]any{"id": t.ID, "status": t.Status, "baseVersion": base, "kitRevision": t.KitRevision, "feedback": t.Feedback, "seq": t.agentSeq()}
	if op == "feedback" {
		return 200, ctx
	}
	if op == "checkpoint" {
		c, err := a.agentPoint(t)
		if err != nil {
			return 500, map[string]string{"error": "读取检查点失败"}
		}
		ctx["checkpoint"] = c
		return 200, ctx
	}
	if q := strings.TrimSpace(r.URL.Query().Get("memory")); q != "" {
		hits := []Source{}
		for _, s := range t.Kit {
			if strings.Contains(strings.ToLower(s.ID+" "+s.Name+" "+s.Body), strings.ToLower(q)) {
				hits = append(hits, s)
			}
		}
		return 200, map[string]any{"task": t.ID, "sources": hits}
	}
	var last *Draft
	if base > 0 {
		v := t.Versions[base-1]
		v.Work = nil
		last = &v
	}
	ops := []string{}
	if t.Status == "ready" {
		ops = append(ops, "proposal")
		if t.FileRun == "" && !t.SyncRun && t.WorkMode == "" {
			ops = append(ops, "progress", "checkpoint", "submit")
			if t.Lane == "document" {
				ops = append(ops, "document-draft")
			}
		}
	}
	ctx["projectId"], ctx["phase"], ctx["title"] = projectID(t.ProjectID), t.Phase, t.Title
	ctx["owner"], ctx["lane"], ctx["agent"] = t.Owner, t.Lane, t.agentID()
	ctx["criteria"], ctx["promptPlan"], ctx["sources"] = t.Criteria, t.PromptPlan, t.Kit
	ctx["latest"], ctx["proposal"], ctx["operations"] = last, t.Proposal, ops
	ctx["agentProgress"] = t.AgentProgress
	return 200, ctx
}
