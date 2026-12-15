package main

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
	"unicode/utf8"
)

//go:embed handoff-project.json
var handoffTemplate []byte

const defaultProject = "default"

type Project struct {
	Execution    *executionProfile `json:"execution,omitempty"`
	Private      bool              `json:"private"`
	Members      []string          `json:"members,omitempty"`
	ID           string            `json:"id"`
	Name         string            `json:"name"`
	Goal         string            `json:"goal"`
	Architecture string            `json:"architecture"`
	Memory       string            `json:"memory"`
	Manager      string            `json:"manager,omitempty"`
	Pending      map[string]int    `json:"pending,omitempty"`
	Now          string            `json:"now"`
	Next         string            `json:"next"`
	Later        string            `json:"later"`
	Creator      string            `json:"creator"`
	Editor       string            `json:"editor"`
	UpdatedAt    string            `json:"updatedAt"`
	Revision     int               `json:"revision"`
}

func projectID(id string) string {
	if id == "" {
		return defaultProject
	}
	return id
}

func (a *App) initProjects() error {
	if _, err := a.db.query("CREATE TABLE IF NOT EXISTS projects(id TEXT PRIMARY KEY, name TEXT UNIQUE COLLATE NOCASE, payload TEXT NOT NULL)"); err != nil {
		return err
	}
	p := Project{ID: defaultProject, Name: "默认项目", Revision: 1}
	if os.Getenv("HANDOFF_PROJECT_TEMPLATE") == "handoff" {
		if err := json.Unmarshal(handoffTemplate, &p); err != nil {
			return err
		}
		p.Editor = "Handoff"
		p.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	}
	b, _ := json.Marshal(p)
	_, err := a.db.query("INSERT OR IGNORE INTO projects VALUES(?,?,?)", p.ID, p.Name, string(b))
	if err != nil {
		return err
	}
	a.access = make(map[string]Project)
	if err := a.initChanges(); err != nil {
		return err
	}
	if err := a.initExecution(); err != nil {
		return err
	}
	rows, err := a.db.query("SELECT payload FROM projects")
	if err != nil {
		return err
	}
	for _, row := range rows {
		var item Project
		if err := json.Unmarshal(row, &item); err != nil {
			return err
		}
		a.access[item.ID] = item.policy()
		s := snapshot(item, "初始快照", "")
		if _, err := a.db.query(s.sql+" ON CONFLICT(project,revision) DO NOTHING", s.args...); err != nil {
			return err
		}
	}
	return nil
}
func (p Project) policy() Project {
	return Project{ID: p.ID, Private: p.Private, Creator: p.Creator, Members: append([]string(nil), p.Members...)}
}
func (a *App) project(id string) (Project, error) {
	var p Project
	rows, err := a.db.query("SELECT payload FROM projects WHERE id=?", projectID(id))
	if err != nil {
		return p, err
	}
	if len(rows) != 1 {
		return p, errors.New("项目不存在，请重新选择")
	}
	err = json.Unmarshal(rows[0], &p)
	return p, err
}

func (a *App) saveProject(user string, p Project) (Project, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.saveProjectLocked(user, p, "手动保存", "")
}

func (a *App) saveProjectLocked(user string, p Project, note, changeID string, extra ...statement) (Project, error) {
	initial := p.Execution
	p.Manager, p.Pending = "", nil
	p.Execution = nil
	for _, v := range []*string{&p.Name, &p.Goal, &p.Architecture, &p.Now, &p.Next, &p.Later, &p.Memory} {
		*v = strings.TrimSpace(*v)
	}
	if user == "" || p.Name == "" || utf8.RuneCountInString(p.Name) > 60 || strings.ContainsAny(p.Name, "\r\n\x00") {
		return p, errors.New("项目名称需为 1 至 60 字")
	}
	for _, v := range []string{p.Goal, p.Architecture, p.Now, p.Next, p.Later, p.Memory} {
		if utf8.RuneCountInString(v) > 8000 {
			return p, errors.New("各段规划内容最多 8000 字")
		}
	}
	var old Project
	if p.ID == "" {
		p.ID = token()[:32]
		p.Creator = user
		p.Revision = 1
		if initial != nil {
			_, writes, err := a.executionWrites(p, *initial, nil)
			if err != nil {
				return p, err
			}
			extra = append(extra, writes...)
		}
	} else {
		prev, err := a.project(p.ID)
		if err != nil {
			return p, err
		}
		if a.manager(prev) != user {
			return p, errors.New("仅项目负责人可以修改规划")
		}
		if p.Revision != prev.Revision {
			return p, errors.New("规划已更新，请复制未保存内容，关闭后重新打开编辑")
		}
		old = prev
		p.Creator = prev.Creator
		p.Revision++
	}
	if err := a.validateAccess(&p, old); err != nil {
		return p, err
	}
	p.Editor = user
	p.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	b, _ := json.Marshal(p)
	save := statement{"INSERT INTO projects VALUES(?,?,?) ON CONFLICT(id) DO UPDATE SET name=excluded.name,payload=excluded.payload", []string{p.ID, p.Name, string(b)}}
	if err := a.db.batch(append([]statement{save, snapshot(p, note, changeID)}, extra...)...); err != nil {
		return p, errors.New("无法保存，请检查项目名称是否重复")
	}
	a.access[p.ID] = p.policy()
	a.notifyProject()
	return p, nil
}

func (a *App) projectAPI(w http.ResponseWriter, r *http.Request, u string) {
	w.Header().Set("Cache-Control", "no-store")
	switch r.Method {
	case "GET":
		items, err := a.projectsFor(u)
		if err != nil {
			jsonOut(w, 500, map[string]string{"error": "项目读取失败"})
			return
		}
		jsonOut(w, 200, items)
	case "POST":
		var p Project
		b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 256<<10))
		if err != nil || json.Unmarshal(b, &p) != nil {
			jsonOut(w, 400, map[string]string{"error": "规划格式有误或内容过长"})
			return
		}
		p, err = a.saveProject(u, p)
		if err != nil {
			jsonOut(w, 409, map[string]string{"error": err.Error()})
			return
		}
		p.Manager = a.manager(p)
		if c, e := a.execution(p); e == nil {
			p.Execution = &c
		}
		jsonOut(w, 200, p)
	default:
		w.WriteHeader(405)
	}
}

func (p Project) context(phase string) Source {
	var b strings.Builder
	fmt.Fprintf(&b, "项目名称：%s\n", p.Name)
	add := func(label, body string, limit int) {
		if body == "" {
			return
		}
		runes := []rune(body)
		if len(runes) > limit {
			body = string(runes[:limit]) + "…（节选）"
		}
		fmt.Fprintf(&b, "\n### %s\n\n%s\n", label, body)
	}
	add("项目目标", p.Goal, 600)
	add("总体架构", p.Architecture, 1400)
	add("项目记忆", p.Memory, 1400)
	switch phase {
	case "next":
		add("下一阶段", p.Next, 600)
	case "later":
		add("长期方向", p.Later, 600)
	default:
		add("当前重点", p.Now, 600)
	}
	return Source{fmt.Sprintf("PROJECT-%s-v%d", p.ID, p.Revision), "项目", "项目规划 · " + p.Name, b.String()}
}
