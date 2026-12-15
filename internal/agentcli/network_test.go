package agentcli

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestNetworkChoiceIsPerCommand(t *testing.T) {
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:7897")
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:8888")
	t.Setenv("ALL_PROXY", "http://127.0.0.1:9999")
	t.Setenv("NO_PROXY", "localhost,127.0.0.1")
	for _, engine := range []string{"codex", "claude"} {
		for _, enabled := range []bool{false, true} {
			route, e := resolveNetwork(enabled, "chatgpt.com")
			if e != nil {
				t.Fatal(e)
			}
			env := agentCommand(route.Context(context.Background()), t.TempDir(), engine, "exec").Environ()
			if enabled {
				if !slices.Contains(env, "HTTPS_PROXY=http://127.0.0.1:7897") {
					t.Fatal("missing selected proxy")
				}
			} else {
				for _, line := range env {
					if strings.Contains(line, "_PROXY=") && !strings.HasPrefix(line, "NO_PROXY=") {
						k, _, _ := strings.Cut(line, "=")
						if k == "HTTP_PROXY" || k == "HTTPS_PROXY" || k == "ALL_PROXY" {
							t.Fatal("direct command got a proxy")
						}
					}
				}
				if !slices.Contains(env, "NO_PROXY=*") {
					t.Fatal("direct mode missing bypass")
				}
			}
		}
	}
	if os.Getenv("HTTP_PROXY") != "http://127.0.0.1:8888" {
		t.Fatal("parent environment changed")
	}
	t.Setenv("NO_PROXY", "*.openai.com,chatgpt.com")
	if n, e := resolveNetwork(true, "chatgpt.com"); e != nil || n.proxy != "" {
		t.Fatal("ignored exclusion")
	}
}
func TestProbeIsAnonymousAndDoesNotFollowRedirects(t *testing.T) {
	for _, code := range []int{200, 401, 405, 302, 407, 429, 503} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/models" || r.Method != "HEAD" || r.ContentLength != 0 || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
				t.Error("unexpected model probe")
			}
			if code == 302 {
				w.Header().Set("Location", "/redirect")
			}
			w.WriteHeader(code)
		}))
		e := checkHTTPS(context.Background(), srv.Client().Transport, srv.URL+"/models")
		srv.Close()
		if (e == nil) != (code == 200 || code == 401 || code == 405) {
			t.Errorf("response %d: %v", code, e)
		}
	}
}
func TestLocalCodexConnectionOnly(t *testing.T) {
	if os.Getenv("HANDOFF_TEST_CONNECTIVITY") != "1" {
		t.Skip("optional real connection check")
	}
	for _, proxy := range []bool{false, true} {
		_, r := CheckNetwork(context.Background(), "codex", proxy)
		t.Log(r.Route, r.OK, r.MS, r.Message)
		if proxy && !r.OK {
			t.Error("configured route failed")
		}
	}
}
