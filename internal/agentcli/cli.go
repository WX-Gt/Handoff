package agentcli

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

type Window struct {
	Minutes int      `json:"windowDurationMins"`
	Used    *float64 `json:"usedPercent"`
	Reset   int64    `json:"resetsAt,omitempty"`
}

type Check struct {
	CLI       string   `json:"cli"`
	Version   string   `json:"version,omitempty"`
	Login     string   `json:"login"`
	Model     string   `json:"model"`
	Quota     string   `json:"quota"`
	Windows   []Window `json:"windows,omitempty"`
	CheckedAt string   `json:"checkedAt"`
}

var versionPattern = regexp.MustCompile(`\b[0-9]{1,5}\.[0-9]{1,5}\.[0-9]{1,5}\b`)

func Probe(parent context.Context, agent string, live bool, flags []string) Check {
	result := Check{CLI: "failed", Login: "unknown", Model: "untested", Quota: "unknown"}
	dir, err := os.MkdirTemp("", "handoff-check-")
	if err != nil {
		return result
	}
	defer os.RemoveAll(dir)
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()
	check := agentCommand(ctx, dir, agent, "--version")
	out, err := check.Output()
	if err != nil {
		if _, lookupErr := exec.LookPath(check.Path); errors.Is(err, exec.ErrNotFound) || os.IsNotExist(err) || lookupErr != nil {
			result.CLI = "missing"
		}
		if ctx.Err() != nil {
			result.CLI = "timeout"
		}
		return result
	}
	result.Version = versionPattern.FindString(string(out))
	result.CLI = "ok"
	if agent == "codex" {
		b, e := agentCommand(ctx, dir, agent, "login", "status").CombinedOutput()
		if e == nil {
			result.Login = "yes"
		} else if bytes.Contains(bytes.ToLower(b), []byte("not logged in")) {
			result.Login = "no"
		}
	} else {
		b, _ := agentCommand(ctx, dir, agent, "auth", "status", "--json").Output()
		var state struct{ LoggedIn *bool }
		if json.Unmarshal(b, &state) == nil && state.LoggedIn != nil {
			if *state.LoggedIn {
				result.Login = "yes"
			} else {
				result.Login = "no"
			}
		}
	}
	if result.Login == "no" || parent.Err() != nil {
		return result
	}
	if live {
		result.TestReply(parent, dir, agent, flags)
	}
	if agent == "codex" && parent.Err() == nil {
		result.readCodexLimits(parent, dir)
	}
	return result
}

func (r *Check) addWindow(w Window) {
	if w.Used == nil || *w.Used < 0 || *w.Used > 100 || w.Minutes < 0 {
		return
	}
	if w.Reset != 0 && w.Reset <= time.Now().Unix() {
		return
	}
	for i, old := range r.Windows {
		if w.Minutes > 0 && old.Minutes == w.Minutes {
			r.Windows[i] = w
			return
		}
	}
	r.Windows = append(r.Windows, w)
	if r.Quota != "limited" {
		r.Quota = "available"
	}
}

// Only request account limits. No thread is created, and no credentials or raw
// CLI messages leave this process.
func (r *Check) readCodexLimits(parent context.Context, dir string) {
	ctx, cancel := context.WithTimeout(parent, 15*time.Second)
	defer cancel()
	r.Quota = "unavailable"
	cmd := agentCommand(ctx, dir, "codex", "app-server")
	in, err := cmd.StdinPipe()
	if err != nil {
		return
	}
	out, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		return
	}
	defer func() { in.Close(); cancel(); cmd.Wait() }()
	stop := context.AfterFunc(ctx, func() { out.Close() })
	defer stop()
	fmt.Fprintln(in, `{"id":1,"method":"initialize","params":{"clientInfo":{"name":"handoff","version":"1.0"}}}`)
	scan := bufio.NewScanner(out)
	scan.Buffer(make([]byte, 4096), 1024*1024)
	type bucket struct{ Primary, Secondary Window }
	for scan.Scan() {
		var msg struct {
			ID     int
			Error  json.RawMessage
			Result struct {
				RateLimits          bucket
				RateLimitsByLimitId map[string]bucket
			}
		}
		if json.Unmarshal(scan.Bytes(), &msg) != nil || msg.ID == 0 {
			continue
		}
		if len(msg.Error) > 0 && string(msg.Error) != "null" {
			return
		}
		switch msg.ID {
		case 1:
			fmt.Fprintln(in, `{"method":"initialized","params":{}}`)
			fmt.Fprintln(in, `{"id":2,"method":"account/rateLimits/read"}`)
		case 2:
			b, ok := msg.Result.RateLimitsByLimitId["codex"]
			if !ok {
				b = msg.Result.RateLimits
			}
			r.Quota = "unknown"
			r.addWindow(b.Primary)
			r.addWindow(b.Secondary)
			return
		}
	}
}

func (r *Check) TestReply(parent context.Context, dir, agent string, flags []string) {
	ctx, cancel := context.WithTimeout(parent, 45*time.Second)
	defer cancel()
	// Generate the only accepted answer locally. Never accept user prompts here.
	var nonce [6]byte
	rand.Read(nonce[:])
	want := fmt.Sprintf("HANDOFF_%x", nonce)
	args := append([]string{}, flags...)
	outfile := filepath.Join(dir, "reply.txt")
	if agent == "codex" {
		args = append(args, outfile, "-")
	} else {
		for i, v := range args {
			if v == "--output-format" && i+1 < len(args) {
				args[i+1] = "stream-json"
			}
		}
		args = append(args, "--verbose")
	}
	cmd := agentCommand(ctx, dir, agent, args...)
	cmd.Stdin = strings.NewReader("Do not use tools. Reply with exactly this code and nothing else: " + want)
	data, err := cmd.Output()
	r.Model = "failed"
	if ctx.Err() != nil {
		r.Model = "timeout"
		return
	}
	var reply string
	if agent == "claude" {
		reply = r.ClaudeReply(data)
	} else if err == nil {
		file, e := os.ReadFile(outfile)
		if e != nil {
			return
		}
		reply = string(file)
	}
	if err != nil {
		return
	}
	r.Model = "unexpected"
	if strings.TrimSpace(reply) == want {
		r.Model = "ok"
	}
}

func (r *Check) ClaudeReply(data []byte) string {
	var reply string
	for _, line := range bytes.Split(data, []byte("\n")) {
		var event struct {
			Type, Result  string
			Error         bool `json:"is_error"`
			RateLimitInfo struct {
				RateLimitType, Status string
				Utilization           *float64
				ResetsAt              int64
			} `json:"rate_limit_info"`
		}
		if json.Unmarshal(line, &event) != nil {
			continue
		}
		switch event.Type {
		case "result":
			if !event.Error {
				reply = event.Result
			}
		case "rate_limit_event":
			info := event.RateLimitInfo
			mins := map[string]int{"five_hour": 300, "seven_day": 10080}[info.RateLimitType]
			if mins > 0 && info.Utilization != nil {
				used := *info.Utilization * 100
				r.addWindow(Window{Minutes: mins, Used: &used, Reset: info.ResetsAt})
			}
			if info.Status == "rejected" {
				r.Quota = "limited"
			}
		}
	}
	return reply
}

// Installed checks executable discovery only. Opening the drafting panel must
// not start an agent or request account information.
func Installed(agent string) bool {
	cmd := agentCommand(context.Background(), "", agent)
	_, err := exec.LookPath(cmd.Path)
	return err == nil
}

func agentCommand(ctx context.Context, dir, agent string, args ...string) *exec.Cmd {
	bin, home, key := os.Getenv("HANDOFF_CODEX_EXE"), os.Getenv("HANDOFF_CODEX_HOME"), "CODEX_HOME"
	if agent == "claude" {
		bin, home, key = os.Getenv("HANDOFF_CLAUDE_EXE"), os.Getenv("HANDOFF_CLAUDE_CONFIG_DIR"), "CLAUDE_CONFIG_DIR"
		if bin == "" && runtime.GOOS != "windows" {
			bin = "claude"
		}
		if bin == "" {
			bin = filepath.Join(os.Getenv("APPDATA"), "npm", "node_modules", "@anthropic-ai", "claude-code", "bin", "claude.exe")
			if _, err := os.Stat(bin); err != nil {
				bin = "claude.exe"
			}
		}
	} else if bin == "" {
		bin = "codex"
		if runtime.GOOS == "windows" {
			bin = "codex.exe"
		}
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = dir
	cmd.WaitDelay = 2 * time.Second
	if home != "" {
		cmd.Env = append(os.Environ(), key+"="+home)
	}
	if route, ok := ctx.Value(networkKey{}).(Network); ok {
		route.apply(cmd)
	} else if agent == "codex" && len(args) > 0 && args[0] == "exec" {
		applyCodexProxy(cmd)
	}
	return cmd
}

func RunClaude(ctx context.Context, dir string, flags []string, input io.Reader, progress func(string)) ([]byte, error) {
	cmd := agentCommand(ctx, dir, "claude", flags...)
	cmd.Stdin = input
	progress("正在调用 Claude Code 生成候选结果")
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("Claude Code 未完成（%v），检查本机登录和额度后可重试", err)
	}
	return output, nil
}

func RunCodex(ctx context.Context, dir string, flags []string, input io.Reader, progress func(string)) ([]byte, error) {
	out := filepath.Join(dir, "candidate.txt")
	args := append(append([]string{}, flags...), out, "-")
	cmd := agentCommand(ctx, dir, "codex", args...)
	cmd.Stdin = input
	var diagnostic cliDiagnostics
	cmd.Stderr = &diagnostic
	var failure error
	stdout, e := cmd.StdoutPipe()
	if e != nil {
		return nil, e
	}
	if e = cmd.Start(); e != nil {
		return nil, fmt.Errorf("Codex CLI 启动失败: %w", e)
	}
	progress("Codex CLI 已启动，等待会话就绪")
	reader := bufio.NewReader(stdout)
	for {
		line, err := reader.ReadBytes('\n')
		var event struct {
			Type, Message string
			Error         struct{ Message string }
		}
		if json.Unmarshal(line, &event) == nil {
			switch event.Type {
			case "error", "turn.failed":
				if reason := codexDiagnosis(event.Message + " " + event.Error.Message); reason != nil {
					failure = reason
				}
			case "thread.started":
				progress("Codex 会话已建立")
			case "turn.started":
				progress("Codex 正在根据任务资料生成候选结果")
			case "turn.completed":
				failure = nil
				progress("Codex 已完成生成，正在读取候选结果")
			}
		}
		if err != nil {
			if err != io.EOF {
				_ = cmd.Cancel()
			}
			break
		}
	}
	if e = cmd.Wait(); e != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if failure != nil {
			return nil, failure
		}
		if reason := codexDiagnosis(string(diagnostic)); reason != nil {
			return nil, reason
		}
		return nil, fmt.Errorf("Codex CLI 执行失败 %v，请检查登录、额度或重试", e)
	}
	data, err := os.ReadFile(out)
	if failure != nil && len(bytes.TrimSpace(data)) == 0 {
		return nil, failure
	}
	return data, err
}
