package agentcli

import (
	"net"
	"net/url"
	"os"
	"os/exec"
	"path"
	"strconv"
	"strings"

	"golang.org/x/sys/windows/registry"
)

// codex exec uses environment proxies. Re-read the current user's enabled
// static loopback proxy per invocation, without changing the parent process.
// Do not guess at PAC routing or add an unconfigured remote destination.
func applyCodexProxy(cmd *exec.Cmd) {
	for _, key := range []string{"HTTPS_PROXY", "HTTP_PROXY", "ALL_PROXY"} {
		if _, set := os.LookupEnv(key); set {
			return
		}
	}
	if proxy := systemProxy(); proxy != "" {
		cmd.Env = append(cmd.Environ(), "HTTPS_PROXY="+proxy)
	}
}

func systemProxy(targets ...string) string {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Internet Settings`, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	on, _, err := k.GetIntegerValue("ProxyEnable")
	if err != nil || on != 1 {
		return ""
	}
	if pac, _, _ := k.GetStringValue("AutoConfigURL"); pac != "" {
		return ""
	}
	server, _, _ := k.GetStringValue("ProxyServer")
	exceptions, _, _ := k.GetStringValue("ProxyOverride")
	return loopbackHTTPSProxy(server, exceptions, targets...)
}

func loopbackHTTPSProxy(server, exceptions string, targets ...string) string {
	if len(targets) == 0 {
		targets = []string{"chatgpt.com", "api.openai.com", "auth.openai.com"}
	}
	for _, raw := range strings.Split(strings.ToLower(exceptions), ";") {
		pattern := strings.TrimSuffix(strings.TrimSpace(raw), ":443")
		for _, domain := range targets {
			if match, err := path.Match(pattern, domain); match || err != nil {
				return ""
			}
		}
	}
	addr := strings.TrimSpace(server)
	if strings.Contains(addr, "=") {
		addr = ""
		for _, entry := range strings.Split(server, ";") {
			key, value, ok := strings.Cut(entry, "=")
			if ok && strings.EqualFold(strings.TrimSpace(key), "https") {
				addr = strings.TrimSpace(value)
				break
			}
		}
	}
	if !strings.Contains(addr, "://") {
		addr = "http://" + addr
	}
	u, err := url.Parse(addr)
	if err != nil || u.Scheme != "http" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery {
		return ""
	}
	host := u.Hostname()
	if !strings.EqualFold(host, "localhost") && !net.ParseIP(host).IsLoopback() {
		return ""
	}
	if port, e := strconv.ParseUint(u.Port(), 10, 16); e != nil || port == 0 {
		return ""
	}
	return u.String()
}
