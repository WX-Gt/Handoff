package agentcli

import (
	"context"
	"errors"
	"strings"
)

// Only these fixed messages cross the local API. CLI error events may include
// request bodies, endpoints and credentials and must never be returned verbatim.
var (
	errCodexTimeout = errors.New("Codex 请求超时，请检查网络及代理是否可用后重试")
	errCodexAuth    = errors.New("Codex 登录已失效或未登录，请在当前 Windows 账号下运行 codex login")
	errCodexQuota   = errors.New("Codex 提示额度已用尽，请查看账号用量或切换主 Agent")
	errCodexNetwork = errors.New("Codex 无法连接模型服务，请检查网络及代理设置")
	errCodexVersion = errors.New("Codex CLI 不支持当前启动参数，请检查 CLI 版本")
	errCodexRate    = errors.New("Codex 请求频率受限，请稍后重试")
)

func codexDiagnosis(message string) error {
	s := strings.ToLower(message)
	has := func(parts ...string) bool {
		for _, p := range parts {
			if strings.Contains(s, p) {
				return true
			}
		}
		return false
	}
	switch {
	case has("usage limit", "insufficient_quota", "quota exceeded", "exceeded your current quota"):
		return errCodexQuota
	case has("not logged in", "codex login", "unauthorized", "authentication required", "401 unauthorized", "refresh token", "token expired"):
		return errCodexAuth
	case has("rate limit", "too many requests", "status 429"):
		return errCodexRate
	case has("unexpected argument", "unknown feature", "unrecognized option"):
		return errCodexVersion
	case has("timed out", "request_timeout", "deadline exceeded", "request timeout"):
		return errCodexTimeout
	case has("connection refused", "error sending request", "failed to connect", "dns error", "proxy error", "connection reset", "stream disconnected"):
		return errCodexNetwork
	}
	return nil
}

func PlanningFailure(err error) string {
	if errors.Is(err, context.DeadlineExceeded) {
		return errCodexTimeout.Error()
	}
	for _, kind := range []error{errCodexTimeout, errCodexAuth, errCodexQuota, errCodexNetwork, errCodexVersion, errCodexRate} {
		if errors.Is(err, kind) {
			return kind.Error()
		}
	}
	return "Codex 规划执行失败，请检查本机 CLI 是否能正常运行"
}

// Retain only a small prefix for startup failures before JSON output begins.
type cliDiagnostics []byte

func (d *cliDiagnostics) Write(p []byte) (int, error) {
	*d = append(*d, p[:min(len(p), 8192-len(*d))]...)
	return len(p), nil
}
