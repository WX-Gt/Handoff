package main

import (
	"context"
	"crypto/sha256"
	"handoff.local/demo/internal/agentcli"

	"errors"
	"fmt"
	"go/format"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func (a *App) worker() {
	a.mu.Lock()
	ts, _ := a.matchingTasks(func(row taskSummary) bool { return row.Status == "running" || !legacyCLI() && row.Status == "queued" })
	for _, t := range ts {
		if !legacyCLI() && !t.Remote {
			a.resumeWithoutCLI(t)
		} else if t.Status == "running" {
			t.Status = "failed"
			t.Error = "服务重启，待负责人重试"
			t.record("interrupted", "系统", "recovery", len(t.Versions)+1)
			a.save(t)
		}
	}
	a.mu.Unlock()
	if !legacyCLI() {
		return
	}
	go a.agentWorker(true)
	a.agentWorker(false)
}
func (a *App) agentWorker(codex bool) {
	for {
		id, changed := a.board.next(codex)
		if id == "" {
			<-changed
			continue
		}
		if !a.workOne(id) {
			time.Sleep(time.Second)
		}
	}
}
func (a *App) resumeWithoutCLI(t Task) bool {
	t.Status = "ready"
	t.Progress, t.Error, t.StartedAt, t.QueuedAt, t.WorkMode = "", "", "", "", ""
	t.record("manual", "系统", "recovery", len(t.Versions))
	_, err := a.save(t)
	return err == nil
}
func (a *App) workOne(id string) bool {
	a.mu.Lock()
	t, e := a.get(id)
	if e != nil || t.Status != "queued" {
		a.mu.Unlock()
		return false
	}
	if !legacyCLI() {
		defer a.mu.Unlock()
		return a.resumeWithoutCLI(t)
	}
	t.Status = "running"
	t.StartedAt = time.Now().UTC().Format(time.RFC3339Nano)
	t.Progress = "执行器已领取任务，正在准备任务资料"
	_, e = a.save(t)
	a.mu.Unlock()
	if e != nil {
		return false
	}
	d, e := a.executeCandidate(t, func(message string) {
		a.mu.Lock()
		defer a.mu.Unlock()
		latest, err := a.get(t.ID)
		if err == nil && latest.Status == "running" && latest.Progress != message {
			latest.Progress = message
			a.save(latest)
		}
	})
	a.mu.Lock()
	defer a.mu.Unlock()
	if e != nil {
		t.Error = e.Error()
		t.Status = "failed"
		t.record("failed", "系统", t.agentID(), len(t.Versions)+1)
	} else {
		t.Versions = append(t.Versions, d)
		t.Status = "review"
		t.record("generated", agentSpecs[t.agentID()].Executor, t.agentID(), len(t.Versions))
		t.Error = ""
	}
	_, e = a.save(t)
	return e == nil
}

func frontendBase(t Task, ts []Task) (string, string, string, error) {
	b, e := os.ReadFile("Team.tsx")
	if e != nil {
		return "", "", "", e
	}
	hash := fmt.Sprintf("%x", sha256.Sum256(b))
	base := string(b)
	origin := "项目 Team.tsx"
	latest := ""
	for _, x := range ts {
		if projectID(x.ProjectID) == projectID(t.ProjectID) && x.Status == "delivered" && x.ApprovedAt > latest && len(x.Versions) > 0 && x.Versions[len(x.Versions)-1].localCandidate() && x.Versions[len(x.Versions)-1].SourceHash == hash {
			latest = x.ApprovedAt
			base = x.Versions[len(x.Versions)-1].Body
			origin = x.ID + " 已批准版本"
		}
	}
	if n := len(t.Versions); n > 0 {
		base = t.Versions[n-1].Body
		origin = "本任务上一版"
	}

	return base, origin, hash, nil
}

// The task type controls input, memory role and validation. Only the selected
// agent controls the command, account, timeout and queue.
func (a *App) executeCandidate(t Task, progress func(string)) (Draft, error) {
	if t.WorkMode != "" {
		return a.executeWorkspace(t, progress)
	}
	agent := t.agentID()
	runner, ok := agentSpecs[agent]
	if !ok || !t.usesLocalCLI() {
		return Draft{}, errors.New("该任务不支持本机执行")
	}
	var base, origin, hash string
	if t.Lane == "frontend" {
		ts, err := a.matchingTasks(func(row taskSummary) bool {
			return row.ProjectID == projectID(t.ProjectID) && row.Status == "delivered" && row.Lane == "frontend"
		})
		if err != nil {
			return Draft{}, err
		}
		base, origin, hash, err = frontendBase(t, ts)
		if err != nil {
			return Draft{}, err
		}
	} else if n := len(t.Versions); n > 0 {
		base = t.Versions[n-1].Body
	}
	var notes strings.Builder
	for _, m := range t.Kit {
		fmt.Fprintf(&notes, "%s %s\n%s\n", m.ID, m.Name, m.Body)
	}
	input, err := promptSpecs[t.Lane].renderTask(t, promptFields{Title: t.Title, Criteria: t.Criteria, Memory: notes.String(), Feedback: strings.Join(t.Feedback, "\n"), Base: base})
	if err != nil {
		return Draft{}, err
	}
	dir, err := os.MkdirTemp("", "handoff-candidate-")
	if err != nil {
		return Draft{}, err
	}
	defer os.RemoveAll(dir)
	timeout := 5 * time.Minute
	if agent == "claude" {
		timeout = 8 * time.Minute
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	var output []byte
	if agent == "claude" {
		output, err = runClaude(ctx, dir, runner, input, progress)
	} else {
		output, err = runCodex(ctx, dir, runner, input, progress)
	}
	if err != nil {
		return Draft{}, err
	}
	body := strings.TrimSpace(string(output))
	if body == "" {
		return Draft{}, errors.New("Agent 返回内容为空")
	}
	if t.Lane != "document" && strings.HasPrefix(body, "\x60\x60\x60") {
		_, body, _ = strings.Cut(body, "\n")
		body = strings.TrimSuffix(strings.TrimSpace(body), "\x60\x60\x60")
	}
	mode := agent + "-" + t.Lane
	summary := runner.Executor + " · "
	switch t.Lane {
	case "document":
		summary += "研发评估文档"
	case "backend":
		if agent == "codex" {
			mode = "codex"
		}
		src, err := format.Source([]byte(body))
		if err != nil || len(strings.TrimSpace(string(src))) == 0 {
			return Draft{}, errors.New("候选 Go 语法检查未通过")
		}
		body = string(src)
		summary += "Go 语法校验通过"
	case "frontend":
		if agent == "claude" {
			mode = "claude-code"
		}
		if !strings.Contains(body, "export default") || len(body) > 200000 {
			return Draft{}, errors.New("未返回完整的 Team.tsx")
		}
		if err := os.WriteFile(filepath.Join(dir, "Team.tsx"), []byte(body), 0600); err != nil {
			return Draft{}, err
		}
		es, _ := filepath.Abs("node_modules/@esbuild/win32-x64/esbuild.exe")
		cmd := exec.CommandContext(ctx, es, "Team.tsx", "--outfile=check.js")
		cmd.Dir = dir
		if err := cmd.Run(); err != nil {
			return Draft{}, errors.New("候选 TSX 语法检查未通过")
		}
		summary += "基线 " + origin + " · TSX 语法检查通过"
	default:
		return Draft{}, errors.New("未知任务类型")
	}
	return Draft{SourceHash: hash, Summary: summary, Body: body, Mode: mode, At: time.Now().UTC().Format(time.RFC3339Nano), Memory: map[string][]Source{t.role(): t.Kit}, Provider: t.KitProvider}, nil
}

// The probe and task worker must use the same executable and login profile.
func runClaude(ctx context.Context, dir string, spec agentSpec, input io.Reader, progress func(string)) ([]byte, error) {
	return agentcli.RunClaude(ctx, dir, spec.Args, input, progress)
}
func runCodex(ctx context.Context, dir string, spec agentSpec, input io.Reader, progress func(string)) ([]byte, error) {
	return agentcli.RunCodex(ctx, dir, spec.Args, input, progress)
}
