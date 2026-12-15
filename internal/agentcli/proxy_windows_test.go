package agentcli

import (
	"context"
	"golang.org/x/sys/windows/registry"
	"os"
	"regexp"
	"slices"
	"testing"
)

func TestCodexExecInheritsActiveLoopbackProxy(t *testing.T) {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Internet Settings`, registry.QUERY_VALUE)
	if err != nil {
		t.Skip("no user Internet settings")
	}
	defer k.Close()
	on, _, _ := k.GetIntegerValue("ProxyEnable")
	addr, _, _ := k.GetStringValue("ProxyServer")
	bypass, _, _ := k.GetStringValue("ProxyOverride")
	pac, _, _ := k.GetStringValue("AutoConfigURL")
	if on != 1 || pac != "" || !regexp.MustCompile(`^127\.0\.0\.1:[1-9]\d{1,3}$`).MatchString(addr) || regexp.MustCompile(`(?i)chatgpt|openai|\*\.com|(^|;)\*(;|$)`).MatchString(bypass) {
		t.Skip("requires an enabled local Windows HTTP proxy for Codex")
	}
	for _, name := range []string{"HTTPS_PROXY", "HTTP_PROXY", "ALL_PROXY"} {
		t.Setenv(name, "")
		os.Unsetenv(name)
	}
	t.Setenv("HANDOFF_CODEX_HOME", t.TempDir())
	t.Setenv("NO_PROXY", "localhost,127.0.0.1")
	cmd := agentCommand(context.Background(), t.TempDir(), "codex", "exec", "--json")
	if !slices.Contains(cmd.Environ(), "HTTPS_PROXY=http://"+addr) {
		t.Error("Codex exec would connect directly despite an active local Windows proxy")
	}
	if !slices.Contains(cmd.Environ(), "CODEX_HOME="+os.Getenv("HANDOFF_CODEX_HOME")) || !slices.Contains(cmd.Environ(), "NO_PROXY=localhost,127.0.0.1") {
		t.Error("lost child environment")
	}
	if _, ok := os.LookupEnv("HTTPS_PROXY"); ok {
		t.Error("mutated parent proxy")
	}
	t.Setenv("HTTPS_PROXY", "http://localhost:12345")
	cmd = agentCommand(context.Background(), t.TempDir(), "codex", "exec")
	if !slices.Contains(cmd.Environ(), "HTTPS_PROXY=http://localhost:12345") {
		t.Error("overrode explicit proxy")
	}
}
