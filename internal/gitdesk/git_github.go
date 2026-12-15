package gitdesk

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"handoff.local/demo/internal/ghsync"
)

// Resolve the GitHub identity only for an explicit account or create action.
// Use a neutral directory so a selected repo cannot supply its own credential helper.
func githubPrivate(ctx context.Context, login, name string) (string, error) {
	dir, e := os.MkdirTemp("", "handoff-github-")
	if e != nil {
		return "", errors.New("无法准备 GitHub 认证")
	}
	defer os.Remove(dir)
	cmd := deskCommand(ctx, dir, "credential", "fill")
	cmd.Stdin = strings.NewReader("protocol=https\nhost=github.com\n\n")
	cmd.Env = append(cmd.Env, "GIT_CEILING_DIRECTORIES="+dir)
	out, e := cmd.Output()
	if e != nil {
		return "", errors.New("请先通过 Git Credential Manager 登录 github.com，再读取账号")
	}
	var key string
	for _, line := range strings.Split(string(out), "\n") {
		if value, ok := strings.CutPrefix(line, "password="); ok {
			key = strings.TrimSuffix(value, "\r")
		}
	}
	if key == "" {
		return "", errors.New("未找到 GitHub 登录凭据")
	}
	return CreatePrivate(ctx, http.DefaultTransport, key, login, name)
}

func CreatePrivate(ctx context.Context, transport http.RoundTripper, key, login, name string) (string, error) {
	missing := errors.New("未找到仓库")
	ambiguous := errors.New("GitHub 未返回明确的创建结果，请先核对仓库再操作")
	client := http.Client{Transport: transport, Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	call := func(method, path string, body []byte, target any, want int) error {
		req, e := http.NewRequestWithContext(ctx, method, "https://api.github.com"+path, bytes.NewReader(body))
		if e != nil {
			return errors.New("GitHub 请求无效")
		}
		req.Header.Set("Authorization", "Bearer "+key)
		req.Header.Set("Accept", "application/vnd.github+json")
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", "Handoff-Workbench")
		r, e := client.Do(req)
		if e != nil {
			if method == "POST" {
				return ambiguous
			}
			return errors.New("GitHub 连接失败，请检查本机网络")
		}
		defer r.Body.Close()
		switch r.StatusCode {
		case 404:
			if method == "GET" && strings.HasPrefix(path, "/repos/") {
				return missing
			}
		case 401, 403:
			return errors.New("GitHub 拒绝访问，请核对本机账号和创建私有仓库的权限")
		case 422:
			return errors.New("仓库名已占用或无效，请核对名称，也可以直接关联已有仓库")
		}
		if r.StatusCode != want || json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(target) != nil {
			if method == "POST" && (r.StatusCode >= 500 || r.StatusCode >= 200 && r.StatusCode < 300) {
				return ambiguous
			}
			return errors.New("GitHub 响应异常，请在 GitHub 核对结果")
		}
		return nil
	}
	var account struct{ Login string }
	if e := call("GET", "/user", nil, &account, 200); e != nil {
		return "", e
	}
	if account.Login == "" {
		return "", errors.New("无法确认 GitHub 账号")
	}
	if name == "" {
		return account.Login, nil
	}
	if login != account.Login {
		return "", errors.New("GitHub 登录已变化，请重新读取账号")
	}
	expected := ghsync.Repository("https://github.com/" + login + "/" + name)
	if expected == "" || !githubName.MatchString(name) {
		return "", errors.New("无效的仓库地址")
	}
	type repository struct {
		Private bool
		URL     string `json:"clone_url"`
	}
	path := "/repos/" + login + "/" + name
	// Never adopt a pre-existing repository or retry a POST whose result was lost.
	var existing repository
	if err := call("GET", path, nil, &existing, 200); err != missing {
		if err != nil {
			return "", err
		}
		return "", errors.New("仓库已存在，请核对后使用「关联已有仓库」")
	}
	body, _ := json.Marshal(map[string]any{"name": name, "private": true, "auto_init": false})
	var created repository
	err := call("POST", "/user/repos", body, &created, 201)
	if err == ambiguous {
		created = repository{}
		if verify := call("GET", path, nil, &created, 200); verify != nil {
			return "", ambiguous
		}
	} else if err != nil {
		return "", err
	}
	if !created.Private || ghsync.Repository(created.URL) != expected {
		return "", errors.New("未确认私有仓库，请在 GitHub 核对结果")
	}
	return expected, nil
}
