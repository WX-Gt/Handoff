package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	analyzeMode  = "analyze"
	developMode  = "develop"
	maxSource    = 384 << 10
	maxInventory = 512 << 10
)

type workspaceFile struct {
	Path  string `json:"path"`
	Write bool   `json:"write"`
}
type workspaceGrant struct {
	Remote                            bool
	Task, Owner, Project, Root, Suite string
	Files                             []workspaceFile
	Develop                           bool
	Version                           int
	Expires                           int64
}
type fileChange struct {
	Path    string `json:"path"`
	Before  string `json:"before"`
	After   string `json:"after"`
	Created bool   `json:"created,omitempty"`
}
type workResult struct {
	Kind     string       `json:"kind"`
	Head     string       `json:"head,omitempty"`
	Baseline string       `json:"baseline"`
	Checks   []string     `json:"checks"`
	Changes  []fileChange `json:"changes,omitempty"`
	Files    []string     `json:"files"`
	Suite    string       `json:"suite"`
}
type sourceFile struct {
	Path    string `json:"path"`
	Write   bool   `json:"write"`
	Missing bool   `json:"missing,omitempty"`
	Text    string `json:"text"`
}

// Derive handoff notes from delivered tasks. Avoid scanning every prior diff.
func (a *App) workEvidence(t Task) []Source {
	paths := map[string]bool{}
	for _, f := range workFiles(t) {
		paths[strings.ToLower(f.Path)] = true
	}
	var rows []taskSummary
	a.board.RLock()
	for _, row := range a.board.rows {
		if row.ProjectID != t.ProjectID || row.Status != "delivered" || row.ID == t.ID {
			continue
		}
		if row.Parent == t.ID || row.MergedAt != "" && slices.ContainsFunc(row.changedPaths, func(p string) bool { return paths[strings.ToLower(p)] }) {
			rows = append(rows, row)
		}
	}
	a.board.RUnlock()
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].ApprovedAt == rows[j].ApprovedAt {
			return rows[i].ID > rows[j].ID
		}
		return rows[i].ApprovedAt > rows[j].ApprovedAt
	})
	var notes []Source
	for _, row := range rows[:min(4, len(rows))] {
		x, err := a.get(row.ID)
		if err != nil || len(x.Versions) == 0 {
			continue
		}
		v := x.Versions[len(x.Versions)-1]
		text := v.Summary
		if x.Lane == "document" || v.Work != nil {
			text = briefText(v.Body, 420)
		}
		state := "已验收"
		if x.MergedAt != "" {
			state = "已合入"
		}
		if v.Work != nil && len(v.Work.Changes) > 0 {
			var names []string
			for _, c := range v.Work.Changes {
				names = append(names, c.Path)
			}
			text += "\n变更文件 · " + strings.Join(names, "、")
			if x.MergedAt == "" {
				state = "已验收，尚未合入"
			}
		}
		notes = append(notes, Source{fmt.Sprintf("WORK-%s-v%d", x.ID, len(x.Versions)), "项目", state + " · " + x.Title, text})
	}
	return notes
}

func workFiles(t Task) []workspaceFile {
	var files []workspaceFile
	if t.Execution != nil {
		for _, r := range t.Execution.Resources {
			if r.Kind != "access" {
				files = append(files, workspaceFile{r.Path, r.Kind == "source" && r.Write})
			}
		}
	}
	return files
}

func (a *App) workspaceAccess(t Task) (workspaceGrant, error) {
	var g workspaceGrant
	if !t.usesLocalCLI() || t.Owner == "" || (t.WorkMode != analyzeMode && t.WorkMode != developMode) {
		return g, errors.New("请选择本机项目执行方式")
	}
	c := t.Execution
	if c == nil || c.Root == "" || !filepath.IsAbs(c.Root) || strings.HasPrefix(c.Root, "\\\\") {
		return g, errors.New("请在项目配置中填写本机绝对工作目录，再刷新交接依据")
	}
	p, err := a.project(t.ProjectID)
	if err != nil || !p.allows(t.Owner) {
		return g, errors.New("任务负责人已无项目权限")
	}
	current, err := a.execution(p)
	if err != nil || current.Version != c.Version || current.Root != c.Root {
		return g, errors.New("项目配置已变化，请刷新交接依据后重新授权")
	}
	files := workFiles(t)
	if len(files) == 0 {
		return g, errors.New("请在交接依据中至少选择一个文件")
	}
	writable := false
	for _, f := range files {
		if !validResourcePath(f.Path) {
			return g, errors.New("不支持的工作区路径")
		}
		writable = writable || f.Write
	}
	if t.WorkMode == developMode && !writable {
		return g, errors.New("请先在项目配置中允许修改目标源码，并在交接依据中选中它")
	}
	raw, err := os.ReadFile(filepath.Join(a.dir, "workspace-access", t.ID+".json"))
	if err != nil || json.Unmarshal(raw, &g) != nil || g.Remote != t.Remote || g.Task != t.ID || g.Owner != t.Owner || g.Project != t.ProjectID || g.Version != c.Version || g.Expires <= time.Now().Unix() || !strings.EqualFold(g.Root, filepath.Clean(c.Root)) || !slices.Equal(g.Files, files) || t.WorkMode == developMode && !g.Develop {
		return g, errors.New("请按执行方式下方的命令，在服务电脑上授权当前任务和文件范围")
	}
	real, err := filepath.EvalSymlinks(g.Root)
	if err != nil || !strings.EqualFold(real, g.Root) || filepath.Dir(g.Root) == g.Root {
		return g, errors.New("请确认本机项目目录可访问且不含链接")
	}
	return g, nil
}

func gitCommand(root string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	argv := []string{"-C", root, "-c", "core.hooksPath=NUL", "-c", "core.fsmonitor=false", "-c", "submodule.recurse=false"}
	cmd := exec.CommandContext(ctx, "git", append(argv, args...)...)
	for _, v := range os.Environ() {
		if !strings.HasPrefix(strings.ToUpper(v), "GIT_") {
			cmd.Env = append(cmd.Env, v)
		}
	}
	raw, err := cmd.Output()
	if err != nil {
		return "", errors.New("Git 操作失败，请确认已安装 Git、目录受信任且已有提交")
	}
	return strings.TrimSpace(string(raw)), nil
}

func workspaceHead(root string) (string, error) {
	if _, err := os.Lstat(filepath.Join(root, ".git")); os.IsNotExist(err) {
		return "", nil
	} else if err != nil {
		return "", err
	}
	return gitCommand(root, "rev-parse", "--verify", "HEAD")
}

// Do not check out an entire repository or its secrets. Materialize only the
// approved working files, including any uncommitted edits the reviewer sees.
func openScratch(root, head string) (string, func() error, error) {
	if head == "" {
		d, e := os.MkdirTemp("", "handoff-files-")
		return d, func() error { return os.RemoveAll(d) }, e
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", nil, err
	}
	parent := filepath.Join(home, ".codex", "worktrees", "handoff-"+token()[:16])
	dir := filepath.Join(parent, filepath.Base(root))
	if err = os.MkdirAll(parent, 0700); err != nil {
		return "", nil, err
	}
	if _, err = gitCommand(root, "worktree", "add", "--no-checkout", "--detach", dir, head); err != nil {
		os.Remove(parent)
		return "", nil, err
	}
	return dir, func() error {
		if _, e := gitCommand(root, "worktree", "remove", "--force", dir); e != nil {
			return fmt.Errorf("请检查临时 Git 工作树 %s", dir)
		}
		return os.Remove(parent)
	}, nil
}

func readSource(root string, file workspaceFile) (sourceFile, error) {
	f := sourceFile{Path: file.Path, Write: file.Write}
	path := filepath.Join(root, file.Path)
	parent, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil || !strings.EqualFold(parent, filepath.Dir(path)) {
		return f, fmt.Errorf("父目录不存在或含链接 · %s", file.Path)
	}
	st, err := os.Lstat(path)
	if os.IsNotExist(err) && file.Write {
		f.Missing = true
		return f, nil
	}
	if err != nil || !st.Mode().IsRegular() || st.Size() > maxSource {
		return f, fmt.Errorf("文件不存在、不是普通文件或超过 384 KiB · %s", file.Path)
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil || !strings.EqualFold(real, path) {
		return f, errors.New("不允许链接文件")
	}
	h, err := os.Open(path)
	if err != nil {
		return f, err
	}
	defer h.Close()
	opened, err := h.Stat()
	if err != nil || !os.SameFile(st, opened) {
		return f, errors.New("文件已改变，请重试")
	}
	data, err := io.ReadAll(io.LimitReader(h, maxSource+1))
	if err != nil || len(data) > maxSource || !utf8.Valid(data) || strings.IndexByte(string(data), 0) >= 0 || likelySecret.Match(data) {
		return f, fmt.Errorf("文件不是安全的 UTF-8 文本或疑似包含凭证 · %s", file.Path)
	}
	f.Text = string(data)
	return f, nil
}
func inventory(g workspaceGrant, mode string) ([]sourceFile, string, error) {
	var list []sourceFile
	size := 0
	for _, v := range g.Files {
		f, err := readSource(g.Root, v)
		if err != nil {
			return nil, "", err
		}
		if mode == analyzeMode {
			if f.Missing {
				return nil, "", fmt.Errorf("分析文件不存在 · %s", v.Path)
			}
			f.Write = false
		}
		size += len(f.Text)
		if size > maxInventory {
			return nil, "", errors.New("所选文件合计超过 512 KiB，请缩小范围")
		}
		list = append(list, f)
	}
	b, _ := json.Marshal(list)
	return list, digest(string(b)), nil
}
