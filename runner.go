package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode"

	"handoff.local/demo/internal/wire"
)

func (t Task) reviewer() string {
	if t.Remote {
		return t.Creator
	}
	return t.Owner
}

func (a *App) runnerAPI(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if a.solo || r.TLS == nil || r.URL.Path != "/runner" || r.Method != "POST" || r.Header.Get("Origin") != "" || r.Header.Get("Content-Type") != "application/json" {
		http.NotFound(w, r)
		return
	}
	key, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	var q wire.Request
	if !ok || len(key) != 32 && len(key) != 64 || json.NewDecoder(http.MaxBytesReader(w, r.Body, 3<<20)).Decode(&q) != nil {
		jsonOut(w, 400, wire.Reply{Error: "请求格式错误"})
		return
	}
	a.mu.Lock()
	result, e := a.deviceAction(digest(key), q)
	a.mu.Unlock()
	if e != nil {
		jsonOut(w, 409, wire.Reply{Error: e.Error()})
		return
	}
	jsonOut(w, 200, result)
}
func (a *App) sweepRunners(now time.Time) {
	h := &a.runners
	for k, c := range h.codes {
		if !now.Before(c.expires) {
			delete(h.codes, k)
		}
	}
	for k, d := range h.devices {
		if !now.Before(d.expires) || !a.accessible(d.project, d.user) {
			delete(h.devices, k)
		}
	}
	for id, l := range h.runs {
		if l.checking {
			continue
		}
		if d := h.devices[l.device]; d == nil || now.Sub(d.Seen) > 60*time.Second || !now.Before(l.until) {
			t, e := a.get(id)
			if e != nil {
				continue
			}
			if t.Status == "running" && t.Remote {
				t.Status = "failed"
				t.Progress = ""
				t.Error = "设备已断开或执行超时，请成员重新连接后重试"
				t.record("interrupted", "系统", "runner", len(t.Versions)+1)
				if _, e = a.save(t); e != nil {
					continue
				}
			}
			delete(h.runs, id)
		}
	}
}
func (a *App) deviceAction(key string, q wire.Request) (wire.Reply, error) {
	var out wire.Reply
	h := &a.runners
	now := time.Now()
	denied := errors.New("登录码或设备会话无效，请在成员与设备中重新连接")
	invalid := errors.New("任务不可用或执行状态已变化，请刷新列表")
	if q.Action == "login" {
		c, ok := h.codes[key]
		if !ok || !now.Before(c.expires) || !a.accessible(c.project, c.user) {
			return out, denied
		}
		if strings.TrimSpace(q.Device) == "" || len(q.Device) > 128 || strings.IndexFunc(q.Device, unicode.IsControl) >= 0 {
			return out, errors.New("设备名称无效")
		}
		delete(h.codes, key)
		for k, d := range h.devices {
			if d.user == c.user && d.project == c.project {
				delete(h.devices, k)
			}
		}
		a.sweepRunners(now)
		c.expires = now.Add(12 * time.Hour)
		out.Token = token()
		h.devices[digest(out.Token)] = &device{invitation: c, Name: q.Device, Seen: now}
		out.Member, out.Project = c.user, c.project
		return out, nil
	}
	d := h.devices[key]
	if d == nil || !now.Before(d.expires) || !a.accessible(d.project, d.user) {
		return out, denied
	}
	d.Seen = now
	switch q.Action {
	case "logout":
		delete(h.devices, key)
		a.sweepRunners(now)
		return out, nil
	case "heartbeat":
		if q.Agents != nil {
			for id, s := range q.Agents {
				if id != "codex" && id != "claude" || len(s.Windows) > 6 || len(s.Version) > 32 || len(s.Login) > 16 || len(s.Quota) > 24 || len(s.CLI) > 16 {
					return out, invalid
				}
				for _, w := range s.Windows {
					if w.Used == nil || *w.Used < 0 || *w.Used > 100 || w.Minutes <= 0 {
						return out, invalid
					}
				}
				s.CheckedAt = now.UTC().Format(time.RFC3339)
				s.Model = "untested"
				q.Agents[id] = s
			}
			d.Agents = q.Agents
		}
		if q.Profile != nil {
			return out, a.profile(d.project, d.user, *q.Profile)
		}
		return out, nil
	case "list":
		a.board.RLock()
		defer a.board.RUnlock()
		for i := len(a.board.order) - 1; i >= 0; i-- {
			row := a.board.rows[a.board.order[i]]
			if row.ProjectID != d.project || row.PlannedMode == "" || row.Creator == d.user || !(row.Status == "open" || row.Remote && row.Owner == d.user && row.Status != "delivered") {
				continue
			}
			out.Jobs = append(out.Jobs, wire.Job{ID: row.ID, Title: row.Title, Agent: row.Agent, Mode: row.PlannedMode, State: row.Status, Owner: row.Owner, Creator: row.Creator})
		}
		return out, nil
	}
	t, e := a.get(q.ID)
	if e != nil || t.ProjectID != d.project || t.Parent == "" || t.DispatchID != t.Parent || t.PlannedMode == "" || !t.usesLocalCLI() || t.Creator == d.user || !a.accessible(t.ProjectID, t.Creator) || a.busy[t.ID] {
		return out, invalid
	}
	if q.Action == "claim" {
		if t.Status != "open" || t.Owner != "" {
			return out, invalid
		}
		t.Remote = true
		t.Device = d.Name
		t.WorkMode = t.PlannedMode
		t, e = a.prepareAssignment(t, d.user, Request{Action: "claim", member: d.user, Actor: d.user}, false)
		if e != nil {
			return out, e
		}
		if h.devices[key] != d {
			return out, denied
		}
		t.Account = t.agentID() + " · " + d.Name
		_, e = a.save(t)
		out.State = t.Status
		return out, e
	}
	if !t.Remote || t.Owner != d.user {
		return out, invalid
	}
	if q.Action == "start" {
		if t.Status != "ready" && t.Status != "failed" {
			return out, invalid
		}
		for _, l := range h.runs {
			if l.device == key {
				return out, errors.New("此设备已有执行中的任务")
			}
		}
		check := d.Agents[t.agentID()]
		if check.CLI != "ok" || check.Login != "yes" || check.Quota == "limited" {
			return out, errors.New("请先在成员设备安装并登录指定 Agent，检查额度后刷新")
		}
		if _, e = a.workspaceAccess(t); e != nil {
			return out, errors.New("等待宿主机授权，请发布人核对文件和项目配置")
		}
		t.Device = d.Name
		t.Account = t.agentID() + " · " + d.Name
		out.Agent = t.agentID()
		// Capture precisely the prompt that will be reconstructed at validation.
		var signature string
		a.busy[t.ID] = true
		a.mu.Unlock()
		_, e = a.runWorkspace(t, func(string) {}, func(input io.Reader) ([]byte, error) {
			data, err := io.ReadAll(input)
			if err != nil || len(data) > 3<<20 || likelySecret.Match(data) {
				return nil, errors.New("任务快照过大或疑似包含凭证")
			}
			out.Prompt = string(data)
			signature = digest(out.Prompt)
			return nil, errCaptured
		})
		a.mu.Lock()
		delete(a.busy, t.ID)
		if e != errCaptured {
			return wire.Reply{}, e
		}
		if h.devices[key] != d || !a.accessible(t.ProjectID, t.Creator) {
			return wire.Reply{}, denied
		}
		if _, e = a.workspaceAccess(t); e != nil {
			return wire.Reply{}, invalid
		}
		for _, l := range h.runs {
			if l.device == key {
				return wire.Reply{}, invalid
			}
		}
		out.Lease = token()
		t.Status = "running"
		t.QueuedAt = time.Now().UTC().Format(time.RFC3339Nano)
		t.StartedAt = t.QueuedAt
		t.Progress = d.Name + " · 已接收项目记忆和授权文件"
		t.Error = ""
		t.record("queued", d.user, "runner", len(t.Versions)+1)
		if _, e = a.save(t); e != nil {
			return wire.Reply{}, e
		}
		h.runs[t.ID] = &lease{key: digest(out.Lease), device: key, signature: signature, until: time.Now().Add(15 * time.Minute)}
		out.State = t.Status
		return out, nil
	}
	l := h.runs[t.ID]
	if l == nil || l.checking || t.Status != "running" || l.device != key || l.key != digest(q.Lease) || !now.Before(l.until) {
		return out, invalid
	}
	if q.Action == "progress" {
		stage := map[string]string{"generating": "正在调用 " + agentSpecs[t.agentID()].Executor, "returning": "正在回传候选"}[q.Stage]
		if stage == "" {
			return out, invalid
		}
		t.Progress = d.Name + " · " + stage
		_, e = a.save(t)
		return out, e
	}
	if q.Action != "finish" || len(q.Output) > 1<<20 {
		return out, invalid
	}
	var draft Draft
	if q.Failed {
		e = errors.New("设备上的 Agent 执行失败，请检查本机登录与额度")
	} else {
		t.Progress = "宿主机正在校验快照、文件范围和候选"
		if _, e = a.save(t); e != nil {
			return out, e
		}
		l.checking = true
		a.mu.Unlock()
		draft, e = a.runWorkspace(t, func(string) {}, func(input io.Reader) ([]byte, error) {
			b, err := io.ReadAll(input)
			if err != nil || digest(string(b)) != l.signature {
				return nil, errors.New("任务或项目文件已变化，请重新执行")
			}
			return []byte(q.Output), nil
		})
		a.mu.Lock()
		l.checking = false
		if h.devices[key] != d || !a.accessible(t.ProjectID, t.Creator) {
			e = denied
		}
	}
	t.Progress = ""
	if e != nil {
		t.Status = "failed"
		t.Error = e.Error()
		t.record("failed", d.Name, "runner", len(t.Versions)+1)
	} else {
		t.Status = "review"
		t.Versions = append(t.Versions, draft)
		t.record("generated", agentSpecs[t.agentID()].Executor+" · "+d.Name, "runner", len(t.Versions))
	}
	if _, err := a.save(t); err != nil {
		return out, err
	}
	delete(h.runs, t.ID)
	out.State = t.Status
	return out, e
}

var errCaptured = errors.New("snapshot captured")
