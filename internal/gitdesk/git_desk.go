package gitdesk

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"handoff.local/demo/internal/localfolder"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"handoff.local/demo/internal/ghsync"
)

type Desk struct {
	TrustDir string
	Hints    string // Legacy plain paths are suggestions only.
	mu       sync.Mutex
	Pick     func(user, hint string) (string, error)
	GitHub   func(context.Context, string, string) (string, error)
}
type Request struct {
	Author, Email                                              string
	Action, ProjectID, Root, Repo, Name, Login, Message, Stamp string
	Files                                                      []string
}
type gitFile struct {
	Path    string `json:"path"`
	Code    string `json:"code"`
	Blocked bool   `json:"blocked"`
}
type State struct {
	SuggestedRoot string    `json:"suggestedRoot,omitempty"`
	Identity      bool      `json:"identity"`
	Diff          string    `json:"diff,omitempty"`
	Root          string    `json:"root"`
	Ready         bool      `json:"ready"`
	Branch        string    `json:"branch"`
	Head          string    `json:"head"`
	Repo          string    `json:"repo"`
	Other         bool      `json:"other"`
	Files         []gitFile `json:"files"`
	Stamp         string    `json:"stamp"`
	Login         string    `json:"login,omitempty"`
	Notice        string    `json:"notice,omitempty"`
}
type checkout struct {
	ctx  context.Context
	root string
}

func pickDirectory(user, hint string) (string, error) {
	return localfolder.Pick(fmt.Sprintf("为 %q 选择受信任的 Git 目录", user), "信任并连接", hint)
}

func digest(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }
func jsonOut(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(value)
}

// Serve checks the local origin, then revalidates project access even for an existing grant.
func (desk *Desk) Serve(w http.ResponseWriter, r *http.Request, authorize func(string) (user, sessionTag string)) {
	w.Header().Set("Cache-Control", "no-store")
	tag := r.Header.Get("X-Handoff-Session")
	fail := func(n int, s string) { jsonOut(w, n, map[string]string{"error": s}) }
	host, _, _ := net.SplitHostPort(r.Host)
	if r.Method != "POST" || (host != "127.0.0.1" && host != "localhost") || r.Header.Get("Origin") != "http://"+r.Host || tag == "" {
		fail(403, "请从本机工作台打开 Git")
		return
	}
	var q Request
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(&q) != nil || q.ProjectID == "" {
		fail(400, "请检查 Git 参数")
		return
	}
	user, verified := authorize(q.ProjectID)
	if user == "" || tag != verified {
		fail(403, "会话已过期或无项目访问权")
		return
	}
	if !desk.mu.TryLock() {
		fail(409, "正在执行其他 Git 操作，请稍后刷新")
		return
	}
	defer desk.mu.Unlock()
	if desk.TrustDir == "" {
		// A coordinator without a Windows client has no local selection.
		if q.Action == "status" {
			jsonOut(w, 200, State{})
			return
		}
		fail(403, "请使用本机 Windows 客户端连接 Git")
		return
	}
	key := digest(user + "\x00" + q.ProjectID)
	name := filepath.Join(desk.TrustDir, key+".json")
	legacy := ""
	if desk.Hints != "" {
		legacy = filepath.Join(desk.Hints, key+".txt")
	}
	if q.Action == "disconnect" {
		if forget(name, legacy) != nil {
			fail(409, "无法清除本机目录记录")
			return
		}
		jsonOut(w, 200, State{Notice: "已移除信任，项目文件和仓库均已保留。"})
		return
	}
	connecting := q.Action == "connect"
	var selected selection
	if connecting {
		picker := desk.Pick
		if picker == nil {
			picker = pickDirectory
		}
		// Only the OS picker decides which folder to trust. A path from the
		// request can preselect a location but cannot grant filesystem access.
		path, err := picker(user, filepath.Clean(strings.TrimSpace(q.Root)))
		if err != nil {
			fail(403, err.Error())
			return
		}
		if path == "" {
			jsonOut(w, 200, map[string]bool{"cancelled": true})
			return
		}
		if r.Context().Err() != nil {
			return
		}
		if who, session := authorize(q.ProjectID); who != user || session != tag {
			fail(403, "会话或项目权限已变化，请重试")
			return
		}
		selected, err = identify(filepath.Clean(path))
		if err != nil {
			fail(409, err.Error())
			return
		}
		q.Action = "status"
	} else {
		var err error
		selected, err = readSelection(name)
		if err != nil {
			fail(409, err.Error())
			return
		}
		if selected.Root == "" {
			if q.Action != "status" {
				fail(403, "请先选择本机项目目录")
				return
			}
			state := State{}
			if legacy != "" {
				if b, e := os.ReadFile(legacy); e == nil && len(b) < 32768 {
					state.SuggestedRoot = string(b)
				}
			}
			jsonOut(w, 200, state)
			return
		}
		if current, e := identify(selected.Root); e != nil || current != selected {
			if q.Action == "status" {
				jsonOut(w, 200, State{SuggestedRoot: selected.Root, Notice: "目录或仓库已变化，自动连接已暂停。请重新选择目录。"})
				return
			}
			fail(409, "目录或仓库已变化，请重新选择目录")
			return
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	c := checkout{ctx, selected.Root}
	s, e := c.run(q, desk.GitHub)
	if e != nil {
		fail(409, e.Error())
		return
	}
	if connecting || q.Action == "init" || q.Action == "clone" {
		current, e := identify(selected.Root)
		if e != nil || current.FolderID != selected.FolderID || (connecting && current != selected) {
			fail(409, "操作期间目录已变化，请重新选择")
			return
		}
		if saveSelection(name, current) != nil {
			fail(409, "无法保存本机信任记录，请检查目录权限后重新连接")
			return
		}
		_ = forget(legacy)
	}
	jsonOut(w, 200, s)
}

// Run a fixed Git subcommand, never a shell or a command from a project profile.
// Do not send raw command errors (which can contain remote credentials) to the browser.
func deskCommand(ctx context.Context, root string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "git", args...)
	hideGitWindow(cmd)
	cmd.Dir = root
	for _, v := range os.Environ() {
		k, _, _ := strings.Cut(v, "=")
		if !strings.HasPrefix(strings.ToUpper(k), "GIT_") || strings.EqualFold(k, "GIT_ALLOW_PROTOCOL") {
			cmd.Env = append(cmd.Env, v)
		}
	}
	cmd.Env = append(cmd.Env, "GIT_TERMINAL_PROMPT=0", "GIT_LITERAL_PATHSPECS=1", "GCM_INTERACTIVE=never")
	return cmd
}
func (c checkout) git(args ...string) (string, error) {
	cmd := deskCommand(c.ctx, c.root, args...)
	var buf bytes.Buffer
	cmd.Stderr = &buf
	out, err := cmd.Output()
	if err != nil {
		msg := "Git 操作失败，请检查仓库、权限或网络后刷新"
		switch s := buf.String(); {
		case errors.Is(err, exec.ErrNotFound):
			msg = "请安装 Git for Windows 并重启工作台"
		case c.ctx.Err() != nil:
			msg = "Git 操作已超时，请刷新核对本地和远端状态"
		case strings.Contains(s, "non-fast-forward") || strings.Contains(s, "fetch first"):
			msg = "远端已有新提交。先拉取，若分支已分叉请手动合并"
		case strings.Contains(s, "fast-forward"):
			msg = "分支已分叉，已停止快进，请手动合并"
		case strings.Contains(s, "identity unknown"):
			msg = "请先设置本机 Git 的 user.name 与 user.email"
		case strings.Contains(s, "couldn't find remote ref"):
			msg = "远端还没有同名分支，请核对分支或先推送"
		case strings.Contains(s, "Authentication failed") || strings.Contains(s, "could not read Username"):
			msg = "请在本机 Git 登录 GitHub，并核对仓库权限"
		}
		return "", errors.New(msg)
	}
	return strings.TrimRight(string(out), "\r\n"), nil
}

func (c checkout) status() (State, error) {
	s := State{Root: c.root, Files: []gitFile{}}
	meta := filepath.Join(c.root, ".git")
	if _, e := os.Lstat(meta); os.IsNotExist(e) {
		for p := filepath.Dir(c.root); ; p = filepath.Dir(p) {
			if _, err := os.Lstat(filepath.Join(p, ".git")); err == nil {
				return s, errors.New("当前目录位于其他 Git 仓库中，请连接该仓库根目录")
			}
			if filepath.Dir(p) == p {
				break
			}
		}
		s.Stamp = digest(c.root)
		return s, nil
	}
	if !localfolder.Valid(meta) {
		return s, errors.New("请使用带普通 .git 目录的本机仓库根目录")
	}
	top, err := c.git("rev-parse", "--show-toplevel")
	if err != nil || !strings.EqualFold(filepath.Clean(top), c.root) {
		return s, errors.New("目录不是可用的 Git 仓库，请检查 Git 安装和目录所有权")
	}
	s.Ready = true
	ref, _ := c.git("symbolic-ref", "-q", "HEAD")
	if strings.HasPrefix(ref, "refs/heads/") {
		s.Branch = strings.TrimPrefix(ref, "refs/heads/")
	}
	s.Head, _ = c.git("rev-parse", "--verify", "HEAD")
	_, identityErr := c.git("var", "GIT_AUTHOR_IDENT")
	s.Identity = identityErr == nil
	remotes, e := c.git("remote")
	if e != nil {
		return s, e
	}
	if strings.Contains("\n"+remotes+"\n", "\norigin\n") {
		fetch, _ := c.git("remote", "get-url", "--all", "origin")
		push, _ := c.git("remote", "get-url", "--push", "--all", "origin")
		s.Repo = ghsync.Repository(fetch)
		if s.Repo == "" || s.Repo != ghsync.Repository(push) {
			s.Other = true
			s.Repo = ""
		}
	}
	raw, err := c.git("status", "--porcelain=v1", "-z", "--untracked-files=all", "--no-renames")
	if err != nil {
		return s, err
	}
	for _, row := range strings.Split(raw, "\x00") {
		if len(row) < 4 {
			continue
		}
		path := row[3:]
		if !utf8.ValidString(path) || strings.ContainsAny(path, "\r\n") {
			return s, errors.New("文件名无法安全显示，请用本机 Git 检查")
		}
		if len(s.Files) >= 2000 {
			return s, errors.New("改动超过 2000 项，请先更新 .gitignore 排除依赖和构建目录")
		}
		s.Files = append(s.Files, gitFile{path, row[:2], ghsync.SensitivePath(path)})
	}
	index, err := c.git("diff", "--cached", "--raw", "--no-abbrev", "--no-renames", "-z")
	if err != nil {
		return s, err
	}
	encoded, _ := json.Marshal(s)
	s.Stamp = digest(string(encoded) + index)
	return s, nil
}
