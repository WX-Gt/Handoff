package main

import (
	"crypto/rand"
	"handoff.local/demo/internal/gitdesk"
	"handoff.local/demo/internal/localworkspace"

	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"

	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

//go:embed public
var assets embed.FS

type Draft struct {
	Tests      string              `json:"tests,omitempty"`
	Work       *workResult         `json:"work,omitempty"`
	SourceHash string              `json:"sourceHash,omitempty"`
	Memory     map[string][]Source `json:"memory,omitempty"`
	Provider   string              `json:"provider,omitempty"`
	Summary    string              `json:"summary"`
	Body       string              `json:"body"`
	Mode       string              `json:"mode"`
	At         string              `json:"at"`
}
type Task struct {
	PlanPool      string                  `json:"planPool,omitempty"`
	Prerequisites []string                `json:"prerequisites,omitempty"`
	AgentProgress *agentProgress          `json:"agentProgress,omitempty"`
	Recall        string                  `json:"recall,omitempty"`
	SyncRun       bool                    `json:"syncRun,omitempty"`
	FileRun       string                  `json:"fileRun,omitempty"`
	Remote        bool                    `json:"remote,omitempty"`
	Device        string                  `json:"device,omitempty"`
	DispatchNote  string                  `json:"dispatchNote,omitempty"`
	DispatchID    string                  `json:"dispatchId,omitempty"`
	PlannedMode   string                  `json:"plannedMode,omitempty"`
	WorkMode      string                  `json:"workMode,omitempty"`
	MergedAt      string                  `json:"mergedAt,omitempty"`
	Execution     *executionProfile       `json:"execution,omitempty"`
	Events        []DeliveryEvent         `json:"events,omitempty"`
	Agent         string                  `json:"agent,omitempty"`
	ProjectID     string                  `json:"projectId"`
	Phase         string                  `json:"phase"`
	Roadmap       []string                `json:"roadmap,omitempty"`
	KitRevision   int                     `json:"kitRevision,omitempty"`
	KitUpdated    string                  `json:"kitUpdated,omitempty"`
	PromptPlan    *PromptPlan             `json:"promptPlan,omitempty"`
	StartedAt     string                  `json:"startedAt,omitempty"`
	Progress      string                  `json:"progress,omitempty"`
	Proposal      *Proposal               `json:"proposal,omitempty"`
	Receipts      map[string]AgentReceipt `json:"agentReceipts,omitempty"`
	Published     string                  `json:"published,omitempty"`
	Parent        string                  `json:"parent,omitempty"`
	Recipient     string                  `json:"recipient,omitempty"`
	ReadAt        string                  `json:"readAt,omitempty"`
	Lane          string                  `json:"lane"`
	Account       string                  `json:"account"`
	Kit           []Source                `json:"kit"`
	KitProvider   string                  `json:"kitProvider"`
	Creator       string                  `json:"creator"`
	QueuedAt      string                  `json:"queuedAt"`
	Error         string                  `json:"error"`
	Synced        bool                    `json:"synced"`
	ID            string                  `json:"id"`
	Title         string                  `json:"title"`
	Criteria      string                  `json:"criteria"`
	Owner         string                  `json:"owner"`
	Status        string                  `json:"status"`
	Versions      []Draft                 `json:"versions"`
	Feedback      []string                `json:"feedback"`
	File          string                  `json:"file"`
	ApprovedAt    string                  `json:"approvedAt"`
}
type Request struct {
	WorkMode, Baseline                                                                             string
	ResourceKeys                                                                                   []string
	ExecutionVersion                                                                               int
	Roadmap                                                                                        []string
	PlanRevision                                                                                   int
	member                                                                                         string
	Agent                                                                                          string `json:"agent"`
	ProjectID, Phase                                                                               string
	PromptPlan                                                                                     *PromptPlan `json:"promptPlan"`
	Action, ID, Title, Criteria, Owner, Feedback, Executor, Report, Actor, Lane, Parent, Recipient string
	Version                                                                                        int

	KitUpdated string `json:"kitUpdated,omitempty"`
}
type App struct {
	gitDesk   *gitdesk.Desk
	workspace *localworkspace.Manager
	links     syncHub
	memu      memuBridge
	runners   runnerHub
	probes    probeGuard
	access    map[string]Project
	board     boardIndex
	solo      bool
	db        *database
	dir       string
	mu        sync.Mutex
	busy      map[string]bool
	slots     chan struct{}
}

func newApp(dir string) (*App, error) {
	if e := os.MkdirAll(filepath.Join(dir, "deliveries"), 0700); e != nil {
		return nil, e
	}
	// Delivered source files are candidates, not packages in the service module.
	boundary := filepath.Join(dir, "deliveries", "go.mod")
	if _, err := os.Stat(boundary); os.IsNotExist(err) {
		if err = os.WriteFile(boundary, []byte("module handoff.local/candidates\n"), 0600); err != nil {
			return nil, err
		}
	}
	db, e := openDB(filepath.Join(dir, "tasks.db"))
	if e != nil {
		return nil, e
	}
	a := &App{workspace: localworkspace.New("local:" + dir), gitDesk: gitdesk.New("local:" + dir), db: db, dir: dir, busy: map[string]bool{}, slots: make(chan struct{}, 4)}
	if err := a.initProjects(); err != nil {
		db.Close()
		return nil, err
	}
	if err := a.initHandoff(); err != nil {
		db.Close()
		return nil, err
	}
	if err := a.initBoard(); err != nil {
		db.Close()
		return nil, err
	}
	return a, nil
}
func (a *App) get(id string) (Task, error) {
	var t Task
	rows, e := a.db.query("SELECT payload FROM tasks WHERE id=?", id)
	if e == nil && len(rows) == 0 {
		e = errors.New("task missing")
	}
	if e == nil {
		e = json.Unmarshal(rows[0], &t)
		t.ProjectID = projectID(t.ProjectID)
	}
	return t, e
}
func (a *App) list() ([]Task, error) {
	rows, e := a.db.query("SELECT payload FROM tasks ORDER BY rowid DESC")
	all := []Task{}
	if e != nil {
		return nil, e
	}
	for _, b := range rows {
		var t Task
		if e = json.Unmarshal(b, &t); e != nil {
			return nil, e
		}
		t.ProjectID = projectID(t.ProjectID)
		all = append(all, t)
	}
	return all, nil
}
func (a *App) save(t Task) (Task, error) {
	b, e := json.Marshal(t)
	if e == nil {
		_, e = a.db.query("INSERT INTO tasks VALUES(?,?) ON CONFLICT(id) DO UPDATE SET payload=excluded.payload", t.ID, string(b))
	}
	if e == nil {
		a.board.update(t)
	}
	return t, e
}
func (a *App) assignTask(t Task, owner string, r Request) (Task, error) {
	t, err := a.prepareAssignment(t, owner, r, false)
	if err != nil {
		return t, err
	}
	return a.save(t)
}
func (a *App) prepareAssignment(t Task, owner string, r Request, publishing bool) (Task, error) {
	a.busy[t.ID] = true
	a.mu.Unlock()
	account, kit, provider, err := claimKit(t, a.creatorReview())
	var scores map[string]float64
	if err == nil {
		scores = a.memuScores(t)
	}
	a.mu.Lock()
	delete(a.busy, t.ID)
	if t.Parent != "" && !publishing {
		parent, e := a.get(t.Parent)
		if e != nil || parent.Status == "delivered" {
			return t, errors.New("父任务已关闭")
		}
	}
	if err != nil {
		return t, err
	}
	p, err := a.project(t.ProjectID)
	if err != nil {
		return t, err
	}
	if !p.allows(owner) || (t.Recipient != "" && !p.allows(t.Recipient)) {
		return t, errors.New("项目成员已变化，请刷新后重试")
	}
	kit = append(kit, p.context(t.Phase))
	for _, id := range t.Prerequisites {
		dep, e := a.get(id)
		if e != nil || dep.ProjectID != p.ID || dep.PlanPool != t.PlanPool || dep.Status != "delivered" || dep.WorkMode == developMode && dep.MergedAt == "" {
			return t, errors.New("前置任务交付状态已变化")
		}
		text := dep.Title
		if n := len(dep.Versions); n > 0 {
			text += "\n" + briefText(dep.Versions[n-1].Body, 800)
		}
		kit = append(kit, Source{"PLAN-" + id, "项目", "前置任务已验收 · " + dep.Title, text})
	}
	if t.DispatchID != "" && t.Parent != "" && !publishing {
		root, e := a.get(t.DispatchID)
		if e != nil {
			return t, e
		}
		kit = append(kit, goalSource(root))
	}
	if r.Action == "claim" || r.Action == "move" {
		r.ResourceKeys = nil
	}
	if err := a.prepareExecution(&t, p, r); err != nil {
		return t, err
	}
	experience, err := a.relatedExperience(t, p, scores)
	if err != nil {
		return t, err
	}
	kit = append(kit, experience...)
	t.Recall = "本地匹配"
	if scores != nil {
		t.Recall = "本地匹配 + memU 离线词项向量"
		if os.Getenv("HANDOFF_MEMU") == "semantic" {
			t.Recall = "本地匹配 + memU 语义检索"
		}
	}
	if t.Execution.Version != 0 || len(t.Execution.Resources) > 0 {
		kit = append(kit, t.Execution.source())
	}
	kit = append(kit, a.workEvidence(t)...)
	if t.Parent != "" {
		siblings, err := a.matchingTasks(func(row taskSummary) bool {
			return row.ProjectID == projectID(t.ProjectID) && row.Parent == t.Parent && row.Status == "delivered" && row.Lane == "document"
		})
		if err != nil {
			return t, err
		}
		for _, x := range siblings {
			if x.Parent == t.Parent && x.Status == "delivered" && x.Lane == "document" && len(x.Versions) > 0 {
				v := x.Versions[len(x.Versions)-1]
				r := []rune(v.Body)
				if len(r) > 1200 {
					r = r[:1200]
				}
				kit = append(kit, Source{fmt.Sprintf("%s-v%d", x.ID, len(x.Versions)), "项目", "同一需求已验收：" + x.Title, string(r)})
				if len(kit) >= 10 {
					break
				}
			}
		}
	}
	if t.Owner != "" && (!slices.Equal(t.Kit, kit) || t.KitProvider != provider) {
		t.AgentProgress = nil
		t.KitRevision++
		t.FileRun = ""
	}
	t.KitUpdated = time.Now().UTC().Format(time.RFC3339Nano)
	t.Account = account
	t.Kit = kit
	t.KitProvider = provider
	t.Owner = owner
	t.Status = "ready"
	switch r.Action {
	case "create":
		if publishing {
			r.record(&t, "claimed", "dispatch", 0)
		} else {
			r.record(&t, "claimed", "solo", 0)
		}
	case "claim":
		r.record(&t, "claimed", "workspace", 0)
	case "refresh-kit":
		r.record(&t, "refreshed", "workspace", len(t.Versions))
	case "move":
		r.record(&t, "refreshed", "move", len(t.Versions))
	}
	return t, nil
}

func (a *App) action(r Request) (Task, error) {
	var t Task
	bad := errors.New("操作与当前任务状态或版本不符，请刷新后重试")
	a.mu.Lock()
	defer a.mu.Unlock()
	if r.Action == "create" {
		if strings.TrimSpace(r.Title) == "" || strings.TrimSpace(r.Criteria) == "" || len([]rune(r.Title)) > 160 {
			return t, errors.New("请填写任务名称和验收标准（名称最多 160 字）")
		}
		b := make([]byte, 16)
		if _, e := rand.Read(b); e != nil {
			return t, e
		}
		if r.Lane == "" {
			r.Lane = "frontend"
		}
		if r.Lane != "frontend" && r.Lane != "backend" && r.Lane != "document" {
			return t, bad
		}
		if r.Agent == "" || r.Agent == "auto" {
			r.Agent = "external"
		}
		if _, ok := agentSpecs[r.Agent]; !ok {
			return t, errors.New("请选择支持的执行 Agent")
		}
		r.ProjectID = projectID(r.ProjectID)
		project, err := a.project(r.ProjectID)
		if err != nil || !project.allows(r.Actor) {
			return t, errors.New("项目不可用")
		}
		if len(r.Roadmap) > 0 {
			if r.PlanRevision != project.Revision || len(r.Roadmap) > 512 {
				return t, errors.New("路线已变更或条目过多，请重新选择计划")
			}
			for _, key := range r.Roadmap {
				if _, e := hex.DecodeString(key); e != nil || len(key) != 24 {
					return t, errors.New("计划关联格式有误")
				}
			}
		}
		if r.Recipient != "" && !project.allows(r.Recipient) {
			return t, errors.New("接收人需要先加入项目")
		}
		switch r.Phase {
		case "", "now", "next", "later":
		default:
			return t, errors.New("未知规划阶段")
		}
		if r.Parent != "" {
			if a.busy[r.Parent] {
				return t, errors.New("父任务更新中，请稍后再试")
			}
			parent, err := a.get(r.Parent)
			if parent.DispatchID != "" {
				return t, errors.New("已发布的调度计划不接受追加任务，请另建计划")
			}
			if err == nil && parent.ProjectID != r.ProjectID {
				return t, errors.New("父子任务必须属于同一项目")
			}
			if err != nil || parent.Status == "delivered" {
				return t, errors.New("父任务不存在或已经交付")
			}
		}
		if r.Recipient != "" {
			rows, err := a.db.query("SELECT name FROM users WHERE name=?", r.Recipient)
			if err != nil || len(rows) != 1 {
				return t, errors.New("接收人必须是已注册成员")
			}
		}
		if p := r.PromptPlan; p != nil {
			p.Scene = strings.TrimSpace(p.Scene)
			p.Instructions = strings.TrimSpace(p.Instructions)
			p.Constraints = strings.TrimSpace(p.Constraints)
			if p.Scene == "" || p.Instructions == "" || len([]rune(p.Scene)) > 80 || len([]rune(p.Instructions)) > 2000 || len([]rune(p.Constraints)) > 2000 {
				return t, errors.New("请填写场景和执行要求，每段提示词最多 2000 字")
			}
			p.Template = promptSpecs[r.Lane].Template
			if r.Agent == "external" {
				p.Template = promptSpecs[r.Lane].Offline
			}
		}
		t = Task{Agent: r.Agent, ProjectID: r.ProjectID, Phase: r.Phase, PromptPlan: r.PromptPlan, Parent: r.Parent, Recipient: r.Recipient, Lane: r.Lane, ID: hex.EncodeToString(b), Creator: r.Actor, Title: r.Title, Criteria: r.Criteria, Status: "open", Versions: []Draft{}, Feedback: []string{}}
		t.Roadmap = r.Roadmap
		if err := a.prepareExecution(&t, project, r); err != nil {
			return t, err
		}
		r.record(&t, "published", "workspace", 0)
		if a.solo {
			return a.assignTask(t, r.Actor, r)
		}
		return a.save(t)
	}
	t, e := a.get(r.ID)
	if e != nil {
		return t, errors.New("任务不存在")
	}
	project, err := a.project(t.ProjectID)
	if err != nil || !project.allows(r.Actor) {
		return t, errors.New("任务不存在")
	}
	if a.busy[t.ID] {
		return t, errors.New("任务正在执行")
	}
	if t.DispatchID == t.ID && t.ID != "" && len(t.Versions) == 0 && (r.Action == "import-result" || r.Action == "refresh-kit") {
		return t, errors.New("调度目标会在子任务交付后自动汇总")
	}
	if t.SyncRun && t.Status == "ready" {
		return t, errors.New("接续设备正在持有任务，请先收回本机")
	}
	if t.Remote && r.Action != "approve" && r.Action != "reject" && r.Action != "merge" && r.Action != "read" {
		return t, errors.New("请在成员设备上操作远程任务")
	}
	switch r.Action {
	case "move":
		return a.moveTask(t, r)
	case "merge":
		return a.mergeWork(t, r)
	case "read":
		if t.Status != "delivered" || r.Actor == "" || r.Actor != t.Recipient {
			return t, bad
		}
		if t.ReadAt == "" {
			t.ReadAt = time.Now().UTC().Format(time.RFC3339)
			r.record(&t, "read", "workspace", len(t.Versions))
		} else {
			return t, nil
		}
	case "claim":
		if t.Status != "open" || strings.TrimSpace(r.Owner) == "" {
			return t, bad
		}
		return a.assignTask(t, r.Owner, r)
	case "prepare-manual":
		if t.Status != "failed" || r.Version != len(t.Versions) {
			return t, bad
		}
		t.Status = "ready"
		t.WorkMode = ""
		t.Error, t.QueuedAt, t.StartedAt, t.Progress = "", "", "", ""
		r.record(&t, "manual", "workspace", len(t.Versions))
	case "refresh-kit":
		if t.Status != "ready" || r.Version != len(t.Versions) {
			return t, bad
		}
		rows, err := a.db.query("SELECT task FROM agent_tokens WHERE task=? AND expires>unixepoch()", t.ID)
		if err != nil {
			return t, err
		}
		if len(rows) > 0 {
			return t, errors.New("请先撤销本任务的有效 Agent 凭证，刷新后重新签发")
		}
		if t.FileRun != "" {
			return a.refreshFolder(t, r)
		}
		return a.assignTask(t, t.Owner, r)
	case "queue":
		if t.FileRun != "" {
			return t, errors.New("请先结束文件交接，再启动后台执行")
		}
		if !t.usesLocalCLI() {
			return t, errors.New("请复制交接提示词并通过文件回交")
		}
		if t.Status != "ready" && t.Status != "failed" {
			return t, bad
		}
		if r.KitUpdated != "" && (r.KitUpdated != t.KitUpdated || r.Version != len(t.Versions)) {
			return t, errors.New("交接依据或版本已变化，请刷新后再执行")
		}
		t.WorkMode = r.WorkMode
		if t.WorkMode != "" {
			if r.member != t.Owner || r.member == "" || r.Version != len(t.Versions) {
				return t, bad
			}
			if _, err := a.workspaceAccess(t); err != nil {
				return t, err
			}
		}
		t.Status = "queued"
		t.QueuedAt = time.Now().UTC().Format(time.RFC3339Nano)
		t.Error = ""
		r.record(&t, "queued", "workspace", len(t.Versions)+1)
	case "import-result":
		t, e = importResult(t, r.Report)
		if e != nil {
			return t, e
		}
		if t.FileRun != "" {
			if c, err := a.point(t); err == nil {
				attachProgress(t, c)
			}
		}
		r.record(&t, "imported", "markdown", len(t.Versions))
	case "external-draft":
		if t.Status != "ready" || r.Version != len(t.Versions) || strings.TrimSpace(r.Executor) == "" || strings.TrimSpace(r.Report) == "" {
			return t, bad
		}
		t.Versions = append(t.Versions, Draft{Summary: "外部执行者：" + r.Executor, Body: r.Report, Mode: "external", At: time.Now().UTC().Format(time.RFC3339)})
		t.Status = "review"
		r.record(&t, "imported", "legacy", len(t.Versions))
	case "run":
		if t.Status != "ready" {
			return t, bad
		}
		select {
		case a.slots <- struct{}{}:
		default:
			return t, errors.New("模型执行已满，请稍后重试")
		}
		a.busy[t.ID] = true
		a.mu.Unlock()
		d, err := generate(t)
		a.mu.Lock()
		delete(a.busy, t.ID)
		<-a.slots
		if err != nil {
			return t, err
		}
		t.Versions = append(t.Versions, d)
		t.Status = "review"
		r.record(&t, "generated", "legacy", len(t.Versions))
	case "sync":
		if t.Status != "delivered" || t.Synced || r.Version != len(t.Versions) || os.Getenv("HANDOFF_MEMORY") != "mem0" {
			return t, bad
		}
		if os.Getenv("MEM0_API_KEY") == "" || os.Getenv("HANDOFF_MEMORY_SCOPE") == "" {
			return t, errors.New("未配置 Mem0 凭据或记忆范围")
		}
		a.busy[t.ID] = true
		a.mu.Unlock()
		var receipt any
		err := bridge(map[string]any{"op": "save", "projectId": t.ProjectID, "body": t.Title + "\n" + t.Versions[r.Version-1].Body, "id": t.ID, "version": r.Version}, &receipt)
		a.mu.Lock()
		delete(a.busy, t.ID)
		if err != nil {
			return t, err
		}
		t.Synced = true
	case "reject", "approve":
		if t.Status != "review" || r.Version != len(t.Versions) {
			return t, bad
		}
		if r.Action == "reject" {
			if strings.TrimSpace(r.Feedback) == "" {
				return t, errors.New("请写明修订意见")
			}
			t.Feedback = append(t.Feedback, r.Feedback)
			t.FileRun = ""
			t.Status = "ready"
			r.record(&t, "rejected", "workspace", r.Version)
			if legacyCLI() && !t.Remote && t.usesLocalCLI() && t.Versions[r.Version-1].localCandidate() {
				t.Status = "queued"
				t.QueuedAt = time.Now().UTC().Format(time.RFC3339Nano)
				t.record("queued", "系统", "revision", r.Version+1)
			}
		} else {
			all, err := a.matchingTasks(func(row taskSummary) bool {
				return row.Parent == t.ID && (row.Status != "delivered" || row.Remote && row.WorkMode == developMode && row.MergedAt == "")
			})
			if err != nil {
				return t, err
			}
			for _, child := range all {
				if child.Remote && child.WorkMode == developMode && child.MergedAt == "" {
					return t, errors.New("远程开发任务尚未合入，暂不能批准汇总")
				}
				if child.Parent == t.ID && child.Status != "delivered" {
					return t, errors.New("子任务尚未全部交付，不能批准父任务")
				}
			}
			t.ApprovedAt = time.Now().UTC().Format(time.RFC3339)
			t.File = fmt.Sprintf("deliveries/%s-v%d.md", t.ID, r.Version)
			p := filepath.Join(a.dir, t.File)
			text := fmt.Sprintf("# %s\n\n负责人：%s · v%d · %s\n\n%s\n", t.Title, t.Owner, r.Version, t.ApprovedAt, t.Versions[r.Version-1].Body)
			v := t.Versions[r.Version-1]
			if v.Work != nil && len(v.Work.Changes) > 0 {
				t.File = fmt.Sprintf("deliveries/%s-v%d.zip", t.ID, r.Version)
				p = filepath.Join(a.dir, t.File)
				text, e = workArchive(text, v.Work)
				if e != nil {
					return t, e
				}
			}
			source := v.Work == nil && (v.localCandidate() || v.Mode == "offline" || v.Mode == "agent-api")
			if source && t.Lane == "frontend" {
				t.File = fmt.Sprintf("deliveries/%s-v%d-Team.tsx", t.ID, r.Version)
				p = filepath.Join(a.dir, t.File)
				text = t.Versions[r.Version-1].Body
			}
			if source && t.Lane == "backend" {
				t.File = fmt.Sprintf("deliveries/%s-v%d.go", t.ID, r.Version)
				p = filepath.Join(a.dir, t.File)
				text = t.Versions[r.Version-1].Body
			}
			if e = os.WriteFile(p+".tmp", []byte(text), 0600); e != nil {
				return t, e
			}
			if e = os.Rename(p+".tmp", p); e != nil {
				return t, e
			}
			if root := os.Getenv("HANDOFF_WRITEBACK_DIR"); root != "" && t.Lane == "document" && !project.Private && filepath.Ext(t.File) == ".md" {
				if err := os.MkdirAll(root, 0700); err != nil {
					return t, err
				}
				dest := filepath.Join(root, filepath.Base(t.File))
				if err := os.WriteFile(dest+".tmp", []byte(text), 0600); err != nil {
					return t, err
				}
				if err := os.Rename(dest+".tmp", dest); err != nil {
					return t, err
				}
				t.Published = filepath.Base(dest)
			}
			t.Status = "delivered"
			r.record(&t, "approved", "workspace", r.Version)
			if c := a.deliveredChange(project, t); c != nil {
				data, _ := json.Marshal(t)
				err := a.db.batch(statement{"UPDATE tasks SET payload=? WHERE id=?", []string{string(data), t.ID}}, c.insert())
				if err == nil {
					a.board.update(t)
					a.notifyProject()
				}
				return t, err
			}
		}
	default:
		return t, bad
	}
	return a.save(t)
}
func jsonOut(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
func (a *App) handler() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /api/board", func(w http.ResponseWriter, r *http.Request) {
		tasks, e := a.list()
		if e != nil {
			http.Error(w, "读取失败", 500)
			return
		}
		jsonOut(w, 200, map[string]any{"tasks": tasks, "sources": sources, "mode": mode(), "memory": os.Getenv("HANDOFF_MEMORY")})
	})
	m.HandleFunc("POST /api/action", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Content-Type") != "application/json" || (r.Header.Get("Origin") != "" && r.Header.Get("Origin") != "http://"+r.Host) {
			http.Error(w, "Forbidden", 403)
			return
		}
		var q Request
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 32768)).Decode(&q) != nil {
			jsonOut(w, 400, map[string]string{"error": "请求格式有误或内容过长"})
			return
		}
		t, e := a.action(q)
		if e != nil {
			jsonOut(w, 409, map[string]string{"error": e.Error()})
			return
		}
		jsonOut(w, 200, t)
	})
	m.HandleFunc("GET /delivery/{id}", func(w http.ResponseWriter, r *http.Request) {
		t, e := a.get(r.PathValue("id"))
		if e != nil || t.Status != "delivered" {
			http.NotFound(w, r)
			return
		}
		deliveryDownload(w, t)
		http.ServeFile(w, r, filepath.Join(a.dir, t.File))
	})
	sub, _ := fs.Sub(assets, "public")
	m.Handle("/", http.FileServer(http.FS(sub)))
	return m
}
func main() {
	solo := os.Getenv("HANDOFF_MODE") == "solo"
	teamMode := solo || os.Getenv("HANDOFF_TEAM") == "1" || strings.EqualFold(filepath.Base(os.Args[0]), "handoff-team.exe")
	dir := os.Getenv("HANDOFF_DATA")
	if dir == "" {
		dir = "data"
		if teamMode {
			dir = "data-team"
			if solo {
				dir = "data-solo"
			}
		}
	}
	a, e := newApp(dir)
	if e != nil {
		log.Fatal(e)
	}
	defer a.db.Close()
	if teamMode {
		a.solo = solo
		a.serveTeam()
		return
	}
	tasks, e := a.list()
	if e != nil {
		log.Fatal(e)
	}
	if len(tasks) == 0 {
		_, e = a.action(Request{Action: "create", Title: "订单批量导出 · 研发评估", Criteria: "明确导出任务的执行方式及异常处理。\n说明谁可以下载，以及权限变更后的处理规则。"})
		if e != nil {
			log.Fatal(e)
		}
	}
	port := os.Getenv("HANDOFF_PORT")
	if port == "" {
		port = "8765"
	}
	srv := http.Server{Addr: "127.0.0.1:" + port, Handler: a.handler(), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 60 * time.Second}
	log.Printf("Handoff http://%s · %s", srv.Addr, mode())
	log.Fatal(srv.ListenAndServe())
}
