package main

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

//go:embed USER_GUIDE.md
var guide []byte

//go:embed handoff-agent.mjs
var agentClient []byte

func token() string { b := make([]byte, 32); rand.Read(b); return hex.EncodeToString(b) }
func pw(s, p string) string {
	k, _ := pbkdf2.Key(sha256.New, p, []byte(s), 600000, 32)
	return hex.EncodeToString(k)
}
func (a *App) teamInit() error {
	for _, s := range []string{"CREATE TABLE IF NOT EXISTS member_profiles(project TEXT,name TEXT,profile TEXT NOT NULL,PRIMARY KEY(project,name))", "CREATE TABLE IF NOT EXISTS agent_tokens(task TEXT PRIMARY KEY,digest TEXT NOT NULL,expires INTEGER NOT NULL)", "CREATE TABLE IF NOT EXISTS users(name TEXT PRIMARY KEY,salt TEXT NOT NULL,hash TEXT NOT NULL)", "CREATE TABLE IF NOT EXISTS sessions(id TEXT PRIMARY KEY,name TEXT NOT NULL,expires INTEGER NOT NULL)"} {
		if _, e := a.db.query(s); e != nil {
			return e
		}
	}
	if a.solo {
		_, err := a.db.query("CREATE UNIQUE INDEX IF NOT EXISTS solo_owner ON users((1))")
		return err
	}
	return nil
}
func (a *App) cookieName() string {
	if a.solo {
		return "handoff_solo"
	}
	if os.Getenv("HANDOFF_TEAM_TLS_DIR") != "" {
		return "handoff_cluster"
	}
	return "handoff_team"
}
func (a *App) user(r *http.Request) string {
	c, e := r.Cookie(a.cookieName())
	if e != nil {
		return ""
	}
	x, e := a.db.query("SELECT name FROM sessions WHERE id=? AND expires>unixepoch()", c.Value)
	if e != nil || len(x) == 0 {
		return ""
	}
	return string(x[0])
}
func (a *App) teamAction(name string, q Request) (Task, error) {
	q.member = name
	q.Actor = name
	if q.Action == "move" {
		return a.action(q)
	}
	if q.Action == "create" {
		if a.solo {
			q.Recipient = name
		}
		q.Owner = ""
		return a.action(q)
	}
	if q.Action == "read" {
		return a.action(q)
	}
	if q.Action == "claim" {
		q.Owner = name
		return a.action(q)
	}
	t, e := a.get(q.ID)
	operator := t.Owner
	review := q.Action == "approve" || q.Action == "reject"
	if (review && (t.Remote || a.creatorReview())) || (t.Remote && q.Action == "merge") {
		operator = t.Creator
	}
	if e != nil || name == "" || operator != name {
		if t.Remote {
			return Task{}, errors.New("成员设备任务仅限发布人验收与合入")
		}
		if review && a.creatorReview() {
			return Task{}, errors.New("仅任务发布人可以验收或退回")
		}
		return Task{}, errors.New("仅任务负责人可执行此操作")
	}
	switch q.Action {
	case "queue", "approve", "reject", "sync", "import-result", "refresh-kit", "prepare-manual", "merge":
		out, err := a.action(q)
		if err == nil && out.DispatchID != "" && out.Parent != "" && (q.Action == "approve" || q.Action == "merge") {
			// A child is durably saved. A failed rollup can be retried independently.
			_, _ = a.rollup(out.DispatchID, "", "")
		}
		return out, err
	}
	return Task{}, errors.New("未知操作")
}

// Old CLI clients must be explicitly enabled by the host.
func legacyCLI() bool              { return os.Getenv("HANDOFF_LEGACY_CLI") == "1" }
func (a *App) creatorReview() bool { return !a.solo && os.Getenv("HANDOFF_REVIEW_BY_CREATOR") == "1" }

func (a *App) gitAccess(id, user, tag string) (string, string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if id == "" || id != projectID(id) || !a.accessible(id, user) {
		return "", ""
	}
	return user, tag
}

func (a *App) teamHandler() http.Handler {
	m := http.NewServeMux()
	fail := func(w http.ResponseWriter, n int, s string) { jsonOut(w, n, map[string]string{"error": s}) }
	m.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		contentType := r.Header.Get("Content-Type")
		if r.Method == "POST" && strings.HasPrefix(r.URL.Path, "/api/agent/") {
			media, params, err := mime.ParseMediaType(contentType)
			if err == nil && (params["charset"] == "" || strings.EqualFold(params["charset"], "utf-8")) {
				contentType = media
			}
		}
		if r.Method == "POST" && (contentType != "application/json" || (r.Header.Get("Origin") != "" && r.Header.Get("Origin") != "http://"+r.Host)) {
			fail(w, 403, "请求来源不符")
			return
		}
		p := r.URL.Path
		w.Header().Set("Cache-Control", "no-store")
		if strings.HasPrefix(p, "/api/agent/") {
			a.agentAccess(w, r)
			return
		}
		u := a.user(r)
		tag := ""
		if u != "" {
			cookie, _ := r.Cookie(a.cookieName())
			tag = digest("handoff-tab:" + cookie.Value)
		}
		expected := r.Header.Get("X-Handoff-Session")
		if expected == "" {
			expected = r.URL.Query().Get("sessionTag")
		}
		if expected != "" && expected != tag {
			fail(w, 401, "会话已过期或账号已切换")
			return
		}
		if p == "/api/grant" {
			a.grant(w, r, u)
			return
		}
		switch p {
		case "/", "/team.js", "/style.css", "/favicon.ico", "/handoff.svg":
			if r.Method != "GET" {
				http.NotFound(w, r)
				return
			}
			if p == "/" {
				p = "/team.html"
			}
			b, e := assets.ReadFile("public" + p)
			if e != nil {
				http.NotFound(w, r)
				return
			}
			switch p {
			case "/team.html":
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
			case "/favicon.ico":
				w.Header().Set("Content-Type", "image/x-icon")
			case "/handoff.svg":
				w.Header().Set("Content-Type", "image/svg+xml")
			case "/team.js":
				w.Header().Set("Content-Type", "application/javascript")
			default:
				w.Header().Set("Content-Type", "text/css")
			}
			w.Write(b)
			return
		case "/guide.md":
			markdownDownload(w, "Handoff", "-使用手册", "Handoff-Guide")
			w.Header().Set("Cache-Control", "no-cache")
			w.Write(guide)
			return
		case "/api/me":
			mode := "team"
			if a.solo {
				mode = "solo"
			}
			jsonOut(w, 200, map[string]string{"user": u, "mode": mode, "sessionTag": tag, "legacyCLI": os.Getenv("HANDOFF_LEGACY_CLI"), "creatorReview": fmt.Sprint(a.creatorReview())})
			return
		case "/api/login", "/api/register":
			if r.Method != "POST" {
				fail(w, 405, "需要 POST")
				return
			}
			var in struct{ Name, Password string }
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in) != nil {
				fail(w, 400, "错误请求")
				return
			}
			n := strings.TrimSpace(in.Name)
			if n == "" || len(n) > 96 || len(in.Password) < 8 || len(in.Password) > 256 {
				fail(w, 400, "请输入用户名和至少八位的密码")
				return
			}
			if p == "/api/register" {
				salt := token()
				if _, e := a.db.query("INSERT INTO users VALUES(?,?,?)", n, salt, pw(salt, in.Password)); e != nil {
					fail(w, 409, "账户不可注册")
					return
				}
			} else {
				x, _ := a.db.query("SELECT salt||':'||hash FROM users WHERE name=?", n)
				if len(x) != 1 {
					fail(w, 401, "用户名或密码错误")
					return
				}
				v := strings.SplitN(string(x[0]), ":", 2)
				if subtle.ConstantTimeCompare([]byte(v[1]), []byte(pw(v[0], in.Password))) != 1 {
					fail(w, 401, "用户名或密码错误")
					return
				}
			}
			id := token()
			if _, e := a.db.query("INSERT INTO sessions VALUES(?,?,unixepoch()+43200)", id, n); e != nil {
				fail(w, 500, "登录失败")
				return
			}
			http.SetCookie(w, &http.Cookie{Name: a.cookieName(), Value: id, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: 43200})
			jsonOut(w, 200, map[string]string{"user": n})
			return
		}
		if u == "" {
			fail(w, 401, "请登录")
			return
		}
		switch {
		case p == "/api/planning" && r.Method == "POST":
			a.planningAPI(w, r, u, tag)
		case p == "/api/roadmap-draft" && r.Method == "POST":
			a.roadmapDraftAPI(w, r, u, tag)
		case p == "/api/task-draft" && r.Method == "POST":
			a.taskDraftAPI(w, r, u, tag)
		case p == "/api/local/workspace" && r.Method == "POST":
			a.workspace.Serve(w, r, func(id string) (string, string) { return a.gitAccess(id, u, tag) })
		case p == "/api/git" && r.Method == "POST":
			a.gitDesk.Serve(w, r, func(id string) (string, string) { return a.gitAccess(id, u, tag) })
		case p == "/api/git/access" && r.Method == "GET":
			id := r.URL.Query().Get("project")
			if name, _ := a.gitAccess(id, u, tag); name == "" || r.Header.Get("X-Handoff-Session") != tag {
				fail(w, 403, "无项目访问权")
				return
			}
			jsonOut(w, 200, map[string]string{"user": u, "project": id, "sessionTag": tag})
		case p == "/api/file-handoff" && r.Method == "POST":
			a.fileHandoffAPI(w, r, u)
		case p == "/api/workbench" && r.Method == "GET":
			a.workbenchAPI(w, r, u)
		case p == "/handoff-agent.mjs" && r.Method == "GET":
			w.Header().Set("Content-Disposition", "attachment; filename=handoff-agent.mjs")
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Write(agentClient)
		case p == "/api/experience" && r.Method == "POST":
			a.experienceAPI(w, r, u)
		case p == "/api/members" && !a.solo:
			a.membersAPI(w, r, u)
		case legacyCLI() && p == "/api/agent-check" && r.Method == "POST":
			a.checkAgent(w, r)
		case p == "/api/logout" && r.Method == "POST":
			c, _ := r.Cookie(a.cookieName())
			a.db.query("DELETE FROM sessions WHERE id=?", c.Value)
			http.SetCookie(w, &http.Cookie{Name: a.cookieName(), Path: "/", MaxAge: -1})
			jsonOut(w, 200, map[string]string{})
		case p == "/api/projects":
			a.projectAPI(w, r, u)
		case p == "/api/dispatch":
			a.dispatchAPI(w, r, u)
		case p == "/api/execution":
			a.executionAPI(w, r, u)
		case legacyCLI() && p == "/api/architecture-draft":
			a.architectureDraft(w, r, u)
		case p == "/api/changes":
			a.changesAPI(w, r, u)
		case p == "/api/events" && r.Method == "GET":
			a.events(w, r)
		case strings.HasPrefix(p, "/api/tasks/") && r.Method == "GET":
			t, err := a.get(strings.TrimPrefix(p, "/api/tasks/"))
			if err != nil || !a.accessible(t.ProjectID, u) {
				fail(w, 404, "任务不存在")
				return
			}
			t.Receipts = nil
			jsonOut(w, 200, t)
		case p == "/api/board" && r.Method == "GET":
			a.mu.Lock()
			allowed := make(map[string]bool, len(a.access))
			for id, project := range a.access {
				if project.allows(u) {
					allowed[id] = true
				}
			}
			if r.URL.Query().Get("summary") == "1" {
				if len(allowed) == len(a.access) {
					allowed = nil
				}
				data := a.board.visibleSnapshot(allowed)
				a.mu.Unlock()
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				w.Write(data)
				return
			}
			ts, e := a.matchingTasks(func(row taskSummary) bool { return allowed[row.ProjectID] })
			a.mu.Unlock()
			if ts == nil {
				ts = []Task{}
			}
			if e != nil {
				fail(w, 500, "读取失败")
				return
			}
			for i := range ts {
				ts[i].Receipts = nil
			}
			jsonOut(w, 200, map[string]any{"tasks": ts, "counts": boardCounts(ts), "memory": os.Getenv("HANDOFF_MEMORY")})
		case p == "/api/action" && r.Method == "POST":
			var q Request
			data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4<<20))
			if err != nil || json.Unmarshal(data, &q) != nil || (q.Action != "import-result" && len(data) > 32768) {
				fail(w, 400, "请求格式有误或内容过长")
				return
			}
			if !legacyCLI() && (q.Action == "queue" || q.Action == "create" && (q.Agent == "codex" || q.Agent == "claude")) {
				fail(w, 409, "本机执行器已停用，请使用文件交接")
				return
			}
			t, e := a.teamAction(u, q)
			if e != nil {
				fail(w, 409, e.Error())
				return
			}
			t.Receipts = nil
			jsonOut(w, 200, t)
		case strings.HasPrefix(p, "/handoff/") && r.Method == "GET":
			a.exportHandoff(w, r, u)
		case strings.HasPrefix(p, "/delivery/") && r.Method == "GET":
			t, e := a.get(strings.TrimPrefix(p, "/delivery/"))
			if e != nil || !a.accessible(t.ProjectID, u) || t.Status != "delivered" {
				http.NotFound(w, r)
				return
			}
			deliveryDownload(w, t)
			http.ServeFile(w, r, filepath.Join(a.dir, t.File))
		default:
			http.NotFound(w, r)
		}
	})
	return m
}
func (a *App) serveTeam() {
	if e := a.teamInit(); e != nil {
		panic(e)
	}
	if !a.solo {
		a.startRunners()
	}
	go a.worker()
	a.startSync()
	go a.watchHandoffs()
	port := os.Getenv("HANDOFF_PORT")
	if port == "" {
		port = "8768"
		if a.solo {
			port = "8769"
		}
	}
	s := http.Server{Addr: "127.0.0.1:" + port, Handler: a.teamHandler(), ReadHeaderTimeout: 5 * time.Second}
	if dir := os.Getenv("HANDOFF_TEAM_TLS_DIR"); dir != "" && !a.solo {
		panic(serveCluster(&s, dir, port))
	}
	panic(s.ListenAndServe())
}
