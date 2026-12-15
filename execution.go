package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"handoff.local/demo/internal/ghsync"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// A Windows client may describe its checkout to a Linux coordinator. Actual
// workspace access still requires a native absolute path and a separate grant.
var windowsCheckout = regexp.MustCompile(`^[A-Za-z]:[\\/]`)

// Path is a relative name or a variable name, never a host filesystem lookup.
type executionResource struct {
	Kind  string `json:"kind"`
	Path  string `json:"path"`
	Note  string `json:"note"`
	Lane  string `json:"lane"`
	Agent string `json:"agent"`
	Write bool   `json:"write,omitempty"`
	Hash  string `json:"hash,omitempty"`
	Size  int    `json:"size,omitempty"`
}
type executionProfile struct {
	Version   int                 `json:"version"`
	Root      string              `json:"root"`
	Repo      string              `json:"repo"`
	Branch    string              `json:"branch"`
	Base      string              `json:"base"`
	Stack     string              `json:"stack"`
	Setup     string              `json:"setup"`
	Build     string              `json:"build"`
	Start     string              `json:"start"`
	Test      string              `json:"test"`
	Services  string              `json:"services"`
	Login     string              `json:"login"`
	Rules     string              `json:"rules"`
	Resources []executionResource `json:"resources"`
}

func (a *App) initExecution() error {
	for _, sql := range []string{
		"CREATE TABLE IF NOT EXISTS execution_profiles(project TEXT PRIMARY KEY,payload TEXT NOT NULL)",
		"CREATE TABLE IF NOT EXISTS execution_files(project TEXT,hash TEXT,body TEXT NOT NULL,PRIMARY KEY(project,hash))",
	} {
		if _, err := a.db.query(sql); err != nil {
			return err
		}
	}
	return nil
}

func defaultExecution(p Project) executionProfile {
	c := executionProfile{Resources: []executionResource{}}
	if p.ID != defaultProject || p.Name != "Handoff" {
		return c
	}
	c.Root, _ = os.Getwd()
	c.Stack = "Windows · Go 1.24+ · SQLite · Node.js · React / TypeScript · esbuild"
	c.Setup = "npm.cmd ci"
	c.Build = "npm.cmd run build:team"
	c.Start = "团队版 npm.cmd run team\n个人版 npm.cmd run solo"
	c.Test = "npm.cmd run test:handoff\n.tools/go/bin/go.exe test ./...（或使用已安装的 go test ./...）"
	c.Services = "团队版 http://127.0.0.1:8768\n个人版 http://127.0.0.1:8769\nGET /api/board?summary=1 获取登录账号可见的任务摘要。"
	c.Login = "使用负责人单独授权的测试账号登录对应工作区。测试请使用隔离数据库。"
	c.Rules = "仅处理本任务范围内的文件，提交候选供负责人验收。不得改动真实工作区数据、账号、凭证或自行部署。"
	for _, v := range [][3]string{
		{"frontend", "Team.tsx", "任务工作区入口"}, {"frontend", "Projects.tsx", "项目概览与规划"}, {"frontend", "WorkspaceFrame.tsx", "页面框架"}, {"frontend", "public/style.css", "样式"},
		{"backend", "main.go", "任务状态与交付"}, {"backend", "team.go", "登录与团队接口"}, {"backend", "handoff_export.go", "交接文档生成"}, {"backend", "projects.go", "项目规划"},
		{"", "USER_GUIDE.md", "使用手册"}, {"", "README.md", "环境与启动"},
	} {
		kind := "source"
		if v[0] == "" {
			kind = "reference"
		}
		c.Resources = append(c.Resources, executionResource{Kind: kind, Path: v[1], Note: v[2], Lane: v[0], Write: kind == "source"})
	}
	return c
}

func (a *App) execution(p Project) (executionProfile, error) {
	rows, err := a.db.query("SELECT payload FROM execution_profiles WHERE project=?", p.ID)
	if err != nil {
		return executionProfile{}, err
	}
	if len(rows) == 0 {
		return defaultExecution(p), nil
	}
	var c executionProfile
	err = json.Unmarshal(rows[0], &c)
	return c, err
}

var envName = regexp.MustCompile(`^[A-Z_][A-Z0-9_]{0,79}$`)
var reservedFile = regexp.MustCompile(`(?i)^(?:con|prn|aux|nul|conin\$|conout\$|com[0-9¹²³]|lpt[0-9¹²³]) *(?:\.|$)`)
var sensitiveName = regexp.MustCompile(`(?i)(^|/)(\.|node_modules/|data(?:-[^/]*)?/|id_rsa|id_ed25519|credentials?\.|secrets?\.|passwords?\.|账户密码|账号密码|.*\.(pem|key|pfx|p12|db|sqlite3?|kdbx|env|exe|dll|zip|xml)$)`)
var likelySecret = ghsync.LikelySecret

func validResourcePath(name string) bool {
	if len(name) > 240 || !fs.ValidPath(name) || name == "." || !filepath.IsLocal(name) || strings.ContainsAny(name, "\\:*?\"<>|\x00\r\n\t") || sensitiveName.MatchString(name) {
		return false
	}
	for _, part := range strings.Split(name, "/") {
		if strings.Trim(part, " .") != part || reservedFile.MatchString(part) {
			return false
		}
	}
	return true
}
func (r executionResource) key() string { return r.Kind + ":" + r.Path }
func (r executionResource) matches(t Task) bool {
	return (r.Lane == "" || r.Lane == t.Lane) && (r.Agent == "" || r.Agent == t.agentID())
}
func (c executionProfile) selectFor(t Task, keys []string) (executionProfile, error) {
	chosen := []executionResource{}
	for _, r := range c.Resources {
		if !r.matches(t) {
			continue
		}
		if keys == nil && r.Kind != "access" || slices.Contains(keys, r.key()) {
			chosen = append(chosen, r)
		}
	}
	if keys != nil && len(chosen) != len(keys) {
		return c, errors.New("资源已变化，请重新选择符合任务与 Agent 的资源")
	}
	c.Resources = chosen
	return c, nil
}

// Each text snapshot is explicitly uploaded. Replacing the configuration prunes removed blobs.
func (a *App) executionWrites(p Project, c executionProfile, uploads map[string]string) (executionProfile, []statement, error) {
	prev, err := a.execution(p)
	if err != nil {
		return c, nil, err
	}
	if prev.Version != c.Version {
		return c, nil, errors.New("配置已更新，请重新打开后核对")
	}
	if len(c.Resources) > 64 || len(uploads) > 64 {
		return c, nil, errors.New("每个项目最多配置 64 项资源")
	}
	if c.Resources == nil {
		c.Resources = []executionResource{}
	}
	if c.Repo != "" {
		u, e := url.Parse(c.Repo)
		if e != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "https" && u.Scheme != "ssh" && u.Scheme != "http") {
			return c, nil, errors.New("请输入不含账号、令牌、查询参数的 HTTPS、HTTP 或 SSH 仓库地址")
		}
	}
	if c.Root != "" && ((!filepath.IsAbs(c.Root) && !windowsCheckout.MatchString(c.Root)) || strings.HasPrefix(c.Root, `\\`) || strings.HasPrefix(c.Root, "//") || strings.ContainsAny(c.Root, "\r\n\x00")) {
		return c, nil, errors.New("请输入本机绝对工作目录，如 E:\\Handoff")
	}
	seen := map[string]bool{}
	blobs := map[string]string{}
	total := 0
	for i := range c.Resources {
		r := &c.Resources[i]
		_, laneOK := promptSpecs[r.Lane]
		_, agentOK := agentSpecs[r.Agent]
		if r.Lane != "" && !laneOK || r.Agent != "" && !agentOK || len(r.Note) > 1000 || strings.ContainsAny(r.Note, "\r\n\x00") {
			return c, nil, errors.New("请核对资源说明、适用任务和 Agent")
		}
		key := strings.ToLower(r.Path)
		if seen[key] {
			return c, nil, errors.New("资源名称重复，请为每行填写不同的相对路径或变量名")
		}
		seen[key] = true
		if r.Kind == "access" {
			if !envName.MatchString(r.Path) || r.Note == "" || r.Hash != "" || r.Write {
				return c, nil, errors.New("凭证只填写大写环境变量名和账号用途，请勿填写凭证值")
			}
			r.Size = 0
			continue
		}
		if (r.Kind != "source" && r.Kind != "reference") || !validResourcePath(r.Path) || r.Kind == "reference" && r.Write {
			return c, nil, errors.New("仅允许普通项目相对路径，参考资料只读。请移除敏感文件、隐藏目录和无效字符")
		}
		body, uploaded := uploads[r.Path]
		if uploaded {
			delete(uploads, r.Path)
		} else if r.Hash != "" {
			rows, e := a.db.query("SELECT body FROM execution_files WHERE project=? AND hash=?", p.ID, r.Hash)
			if e != nil || len(rows) != 1 {
				return c, nil, errors.New("附件不存在，请重新选择文件")
			}
			body = string(rows[0])
		} else {
			r.Size = 0
			continue
		}
		total += len(body)
		if len(body) == 0 || len(body) > 512<<10 || total > 4<<20 || !utf8.ValidString(body) || strings.ContainsRune(body, 0) || likelySecret.MatchString(body) {
			return c, nil, fmt.Errorf("请检查 %s，附件仅限无敏感内容的 UTF-8 文本，每份最多 512 KiB，合计 4 MiB", r.Path)
		}
		r.Hash = digest(body)
		r.Size = len(body)
		blobs[r.Hash] = body
	}
	if len(uploads) != 0 {
		return c, nil, errors.New("附件没有对应的文件配置")
	}
	c.Version++
	data, _ := json.Marshal(c)
	if len(data) > 64<<10 || likelySecret.Match(data) {
		return c, nil, errors.New("配置过长或疑似包含明文凭证，请只保留访问方式和变量名")
	}
	stmts := []statement{{"DELETE FROM execution_files WHERE project=?", []string{p.ID}}, {"INSERT INTO execution_profiles VALUES(?,?) ON CONFLICT(project) DO UPDATE SET payload=excluded.payload", []string{p.ID, string(data)}}}
	for hash, body := range blobs {
		stmts = append(stmts, statement{"INSERT INTO execution_files VALUES(?,?,?)", []string{p.ID, hash, body}})
	}
	return c, stmts, nil
}
func (a *App) saveExecution(p Project, c executionProfile, uploads map[string]string) (executionProfile, error) {
	c, stmts, err := a.executionWrites(p, c, uploads)
	if err != nil {
		return c, err
	}
	if err = a.db.batch(stmts...); err != nil {
		return c, errors.New("项目配置保存失败")
	}
	a.notifyProject()
	return c, nil
}

func (a *App) executionAPI(w http.ResponseWriter, r *http.Request, user string) {
	if r.Method != "POST" {
		w.WriteHeader(405)
		return
	}
	var q struct {
		Revision     int
		Architecture *string
		ProjectID    string
		Profile      executionProfile
		Uploads      map[string]string
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 10<<20))
	if err != nil || !utf8.Valid(data) || json.Unmarshal(data, &q) != nil || q.ProjectID == "" {
		jsonOut(w, 400, map[string]string{"error": "配置或附件格式有误，或请求过大"})
		return
	}
	a.mu.Lock()
	p, e := a.project(q.ProjectID)
	if e != nil || !p.allows(user) || a.manager(p) != user {
		a.mu.Unlock()
		jsonOut(w, 403, map[string]string{"error": "仅项目负责人可修改执行配置"})
		return
	}
	var saved executionProfile
	if q.Architecture == nil || *q.Architecture == p.Architecture {
		saved, e = a.saveExecution(p, q.Profile, q.Uploads)
	} else if q.Revision != p.Revision || strings.TrimSpace(*q.Architecture) == "" {
		e = errors.New("请重新核对项目架构和最新版本")
	} else {
		var stmts []statement
		saved, stmts, e = a.executionWrites(p, q.Profile, q.Uploads)
		if e == nil {
			p.Architecture = *q.Architecture
			_, e = a.saveProjectLocked(user, p, "确认项目识别结果", "", stmts...)
		}
	}
	a.mu.Unlock()
	if e != nil {
		jsonOut(w, 409, map[string]string{"error": e.Error()})
		return
	}
	jsonOut(w, 200, saved)
}

func (a *App) prepareExecution(t *Task, p Project, r Request) error {
	c, err := a.execution(p)
	if err != nil {
		return err
	}
	keys := r.ResourceKeys
	if keys != nil && r.ExecutionVersion != c.Version {
		return errors.New("项目配置已变化，请重新核对交接资源")
	}
	if keys == nil && t.Execution != nil {
		keys = []string{}
		for _, old := range t.Execution.Resources {
			for _, item := range c.Resources {
				if old.key() == item.key() && item.matches(*t) {
					keys = append(keys, item.key())
				}
			}
		}
	}
	c, err = c.selectFor(*t, keys)
	if err != nil {
		return err
	}
	t.Execution = &c
	return nil
}

func (c executionProfile) sections(offline bool) (env, permissions string) {
	var b strings.Builder
	add := func(label, text string) {
		if strings.TrimSpace(text) != "" {
			fmt.Fprintf(&b, "\n### %s\n\n%s\n", label, text)
		}
	}
	add("代码仓库", c.Repo)
	add("分支", c.Branch)
	add("基线版本", c.Base)
	add("技术栈与依赖", c.Stack)
	add("环境初始化", c.Setup)
	add("构建命令", c.Build)
	add("启动命令", c.Start)
	add("验证命令", c.Test)
	add("服务与接口", c.Services)
	if b.Len() == 0 {
		b.WriteString("\n项目尚未填写执行环境。请先向负责人确认源码和验证方法。\n")
	}
	env = b.String()
	b.Reset()
	add("登录方式", c.Login)
	add("Agent 执行规则", c.Rules)
	b.WriteString("\n### 本任务资源与修改范围\n\n")
	if len(c.Resources) == 0 {
		b.WriteString("未指定文件或凭证引用。修改前请向负责人确认范围。\n")
	}
	for _, r := range c.Resources {
		label := "只读源码"
		if r.Write {
			label = "可修改源码"
		}
		if r.Kind == "reference" {
			label = "只读参考"
		}
		if r.Kind == "access" {
			label = "凭证引用 · 环境变量"
		} else if offline {
			if r.Hash == "" {
				label += " · 仅路径，未附文件"
			} else {
				label += " · 已附文件"
			}
		}
		fmt.Fprintf(&b, "- %s · `%s`　%s\n", label, r.Path, r.Note)
	}
	b.WriteString("\n以上为协作约定。实际访问权限由执行环境提供。凭证需另行授权，禁止将密码、令牌或密钥写入交付物。缺少权限时请列出所需授权并暂停相关步骤。\n")
	return env, b.String()
}

func (c executionProfile) source() Source {
	env, perms := c.sections(false)
	return Source{fmt.Sprintf("EXECUTION-v%d", c.Version), "项目", "执行环境与访问范围", env + "\n" + perms}
}
