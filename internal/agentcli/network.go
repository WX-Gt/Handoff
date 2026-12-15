package agentcli

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"time"
)

// Network is resolved once, on the device. Only a route label crosses the
// browser boundary. The probe and the subsequent CLI use the same proxy.
type Network struct{ proxy string }
type networkKey struct{}
type Connection struct {
	OK      bool   `json:"ok"`
	Route   string `json:"route"`
	MS      int64  `json:"ms"`
	Message string `json:"message"`
}

func (n Network) Context(ctx context.Context) context.Context {
	return context.WithValue(ctx, networkKey{}, n)
}
func (n Network) apply(cmd *exec.Cmd) {
	env := cmd.Environ()
	clean := make([]string, 0, len(env)+3)
	for _, v := range env {
		k, _, _ := strings.Cut(v, "=")
		switch strings.ToUpper(k) {
		case "HTTPS_PROXY", "HTTP_PROXY", "ALL_PROXY":
			continue
		case "NO_PROXY":
			if n.proxy == "" {
				continue
			}
		}
		clean = append(clean, v)
	}
	if n.proxy != "" {
		clean = append(clean, "HTTPS_PROXY="+n.proxy, "HTTP_PROXY="+n.proxy)
	} else {
		clean = append(clean, "NO_PROXY=*")
	}
	cmd.Env = clean
}
func resolveNetwork(enabled bool, target string) (Network, error) {
	if !enabled {
		return Network{}, nil
	}
	for _, rule := range strings.Split(strings.ToLower(os.Getenv("NO_PROXY")), ",") {
		host := strings.TrimPrefix(strings.TrimPrefix(strings.TrimSuffix(strings.TrimSpace(rule), ":443"), "*"), ".")
		if strings.TrimSpace(rule) == "*" || target == host || host != "" && strings.HasSuffix(target, "."+host) {
			return Network{}, nil
		}
	}
	for _, k := range []string{"HTTPS_PROXY", "ALL_PROXY", "HTTP_PROXY"} {
		v := strings.TrimSpace(os.Getenv(k))
		if v == "" {
			continue
		}
		if !strings.Contains(v, "://") {
			v = "http://" + v
		}
		u, e := url.Parse(v)
		if e != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https" && u.Scheme != "socks5" && u.Scheme != "socks5h") {
			return Network{}, errors.New("代理环境变量格式无效，请检查本机代理配置")
		}
		return Network{proxy: u.String()}, nil
	}
	return Network{proxy: systemProxy(target)}, nil
}

// Probe the fixed service origin without sending credentials, project data,
// or a model prompt. A method/auth challenge proves HTTPS reachability only.
func checkHTTPS(ctx context.Context, transport http.RoundTripper, endpoint string) error {
	client := http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, endpoint, nil)
	if err != nil {
		return errors.New("连接检测地址无效")
	}
	res, err := client.Do(req)
	if err != nil {
		var ne net.Error
		if errors.As(err, &ne) && ne.Timeout() || ctx.Err() == context.DeadlineExceeded {
			return errors.New("网络连接超时，请检查网络或调整代理设置")
		}
		return errors.New("无法连接模型服务，请检查网络、证书及代理设置")
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case 401, 405:
		return nil
	case 407:
		return errors.New("代理要求身份验证，请检查代理设置")
	case 403:
		return errors.New("模型服务拒绝访问，请核对网络与代理")
	case 429:
		return errors.New("服务暂时限流，请稍后重试")
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return errors.New("模型服务未正常响应，请稍后重试")
	}
	return nil
}

func CheckNetwork(parent context.Context, agent string, enabled bool) (Network, Connection) {
	start := time.Now()
	ctx, cancel := context.WithTimeout(parent, 12*time.Second)
	defer cancel()
	var route Network
	result := Connection{}
	finish := func(ok bool, msg string) (Network, Connection) {
		result.OK = ok
		result.Message = msg
		result.MS = time.Since(start).Milliseconds()
		return route, result
	}
	if (agent != "codex" && agent != "claude") || !Installed(agent) {
		return finish(false, "未找到本机 Agent，请确认 CLI 已安装")
	}
	dir, err := os.MkdirTemp("", "handoff-connection-")
	if err != nil {
		return finish(false, "无法准备连接检测")
	}
	defer os.RemoveAll(dir)
	endpoint := "https://chatgpt.com/backend-api/codex/models"
	login := []string{"login", "status"}
	if agent == "claude" {
		endpoint = "https://api.anthropic.com/v1/models"
		login = []string{"auth", "status", "--json"}
	}
	resolve := func() error {
		u, _ := url.Parse(endpoint)
		route, err = resolveNetwork(enabled, u.Hostname())
		if err == nil {
			result.Route = "直连"
			if route.proxy != "" {
				result.Route = "代理"
			}
		}
		return err
	}
	if e := resolve(); e != nil {
		return finish(false, e.Error())
	}
	cmd := agentCommand(route.Context(ctx), dir, agent, login...)
	var info []byte
	var e error
	if agent == "claude" {
		info, e = cmd.Output()
	} else {
		info, e = cmd.CombinedOutput()
	}
	if ctx.Err() != nil {
		return finish(false, "登录状态检测超时，请检查本机 CLI")
	}
	if agent == "claude" {
		var auth struct {
			LoggedIn bool `json:"loggedIn"`
		}
		if e != nil || json.Unmarshal(info, &auth) != nil || !auth.LoggedIn {
			return finish(false, "未确认 Claude Code 登录，请在本机检查登录状态")
		}
	} else {
		if e != nil {
			return finish(false, "未确认 Codex 登录，请在本机运行 codex login status")
		}
		if strings.Contains(strings.ToLower(string(info)), "api key") {
			endpoint = "https://api.openai.com/v1/models"
			if e := resolve(); e != nil {
				return finish(false, e.Error())
			}
		}
	}
	tr := &http.Transport{DisableKeepAlives: true, TLSHandshakeTimeout: 6 * time.Second}
	if route.proxy != "" {
		u, _ := url.Parse(route.proxy)
		tr.Proxy = http.ProxyURL(u)
	}
	defer tr.CloseIdleConnections()
	if e := checkHTTPS(ctx, tr, endpoint); e != nil {
		return finish(false, e.Error())
	}
	return finish(true, "连接正常 · 本机已登录")
}
