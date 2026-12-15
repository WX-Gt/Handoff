package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"handoff.local/demo/internal/wire"
	"net/http"
	"os"
	"strings"
	"time"
)

// Pairing secrets are held in memory only. A restart keeps the checkpoint
// and its single-writer flag until the owner explicitly takes it back.
type syncHub struct {
	address, pin string
	sessions     map[string]*syncSession
}
type syncSession struct {
	hash, run, owner string
	paired           bool
	expires, seen    time.Time
	last             string
	reply            wire.SyncReply
}

func (h *syncHub) invite(t Task) string {
	code := token()[:32]
	h.sessions[t.ID] = &syncSession{hash: digest(code), run: t.FileRun, owner: t.Owner, expires: time.Now().Add(5 * time.Minute)}
	return code
}
func (h *syncHub) state(id string) string {
	s := h.sessions[id]
	switch {
	case s == nil || time.Now().After(s.expires):
		return "会话已失效，请收回本机"
	case !s.paired:
		return "等待设备配对"
	case time.Since(s.seen) > 30*time.Second:
		return "设备暂时离线"
	default:
		return "设备已连接"
	}
}
func (a *App) startSync() {
	addr := os.Getenv("HANDOFF_SYNC_ADDR")
	if addr == "" {
		return
	}
	l, pin, e := privateTLS(addr)
	if e != nil {
		fmt.Println("自动同步未启动", e)
		return
	}
	a.links = syncHub{l.Addr().String(), pin, make(map[string]*syncSession)}
	srv := http.Server{Handler: http.HandlerFunc(a.syncAPI), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: time.Minute, IdleTimeout: 45 * time.Second, MaxHeaderBytes: 8192}
	go func() {
		if e := srv.Serve(l); e != nil {
			fmt.Println("自动同步已停止", e)
		}
	}()
}
func (a *App) syncAPI(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.TLS == nil || r.URL.Path != "/sync" || r.Method != "POST" || r.Header.Get("Origin") != "" || r.Header.Get("Content-Type") != "application/json" {
		http.NotFound(w, r)
		return
	}
	deny := func() {
		jsonOut(w, 403, wire.SyncReply{Error: "配对码或会话已失效，请在原机检查并重新配对"})
	}
	key, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || len(key) != 32 && len(key) != 64 {
		deny()
		return
	}
	hash := digest(key)
	a.mu.Lock()
	var id string
	for k, s := range a.links.sessions {
		if !time.Now().Before(s.expires) {
			delete(a.links.sessions, k)
			continue
		}
		if s.hash == hash {
			id = k
		}
	}
	a.mu.Unlock()
	if id == "" {
		deny()
		return
	}
	var q wire.SyncRequest
	limit := int64(1024)
	if len(key) == 64 {
		limit = 32 << 20
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, limit)).Decode(&q) != nil {
		jsonOut(w, 400, wire.SyncReply{Error: "同步数据无效"})
		return
	}
	a.mu.Lock()
	reply, e := a.exchangeFiles(id, hash, q)
	a.mu.Unlock()
	if e != nil {
		if errors.Is(e, staleRun) {
			deny()
			return
		}
		jsonOut(w, 409, wire.SyncReply{Error: e.Error()})
		return
	}
	jsonOut(w, 200, reply)
}
func syncNames(t Task) []string {
	names := []string{"RESULT.md", "PROGRESS.md", "DRAFT.md"}
	if t.Execution != nil {
		for _, r := range t.Execution.Resources {
			if r.Hash != "" && r.Kind == "source" && r.Write && validResourcePath(r.Path) {
				names = append(names, "source/"+r.Path)
			}
		}
	}
	return names
}
func (a *App) exchangeFiles(id, hash string, q wire.SyncRequest) (wire.SyncReply, error) {
	s := a.links.sessions[id]
	var out wire.SyncReply
	if s == nil || s.hash != hash || !time.Now().Before(s.expires) {
		return out, staleRun
	}
	t, e := a.get(id)
	if e != nil || t.Owner != s.owner || !a.accessible(t.ProjectID, s.owner) || t.FileRun != s.run || t.Remote || a.busy[id] {
		return out, staleRun
	}
	p, e := a.project(t.ProjectID)
	if e != nil {
		return out, staleRun
	}
	cfg, e := a.execution(p)
	if e != nil || staleProfile(t, cfg) {
		delete(a.links.sessions, id)
		return out, staleRun
	}
	requestHash := digest(asJSON(q))
	if s.paired && q.Action == "push" && s.last == requestHash {
		return s.reply, nil
	}
	if !t.SyncRun || t.Status != "ready" {
		return out, staleRun
	}
	c, e := a.point(t)
	if e != nil {
		return out, staleRun
	}
	out.Seq = c.Seq
	if !s.paired {
		if q.Action != "pair" {
			return out, staleRun
		}
		packet, e := a.assemblePacket(t, len(t.Versions), p, "zip", true)
		if e != nil {
			return out, errors.New("资料已变化，请收回本机后核对")
		}
		out.Files = map[string]string{}
		for _, f := range packet.Files {
			out.Files[f.Name] = f.Text
		}
		out.Writable = syncNames(t)
		out.Token = token()
		s.hash = digest(out.Token)
		s.paired = true
		s.expires = time.Now().Add(12 * time.Hour)
		s.seen = time.Now()
		return out, nil
	}
	s.seen = time.Now()
	if q.Action == "ping" {
		return out, nil
	}
	if q.Action != "push" || q.Seq != c.Seq || len(q.Files) != len(syncNames(t)) {
		return out, staleRun
	}
	read := func(name string, limit int64) (string, error) {
		v, ok := q.Files[name]
		if !ok {
			return "", staleRun
		}
		return handoffText(strings.NewReader(v), limit)
	}
	c, e = a.receiveFiles(t, c, read)
	if e != nil {
		return out, e
	}
	out.Seq = c.Seq
	out.Done = strings.HasSuffix(strings.TrimRight(q.Files["RESULT.md"], "\r\n"), "\n"+doneLine)
	// A lost response may be retried with the exact same request.
	s.last = requestHash
	s.reply = out
	if out.Done {
		s.expires = time.Now().Add(2 * time.Minute)
	}
	return out, nil
}
