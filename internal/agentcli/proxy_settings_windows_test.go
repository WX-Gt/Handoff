package agentcli

import "testing"

func TestOnlyWindowsLoopbackHTTPProxyForHTTPS(t *testing.T) {
	for _, v := range []struct{ server, bypass, want string }{
		{"127.0.0.1:7897", "<local>;localhost;127.*", "http://127.0.0.1:7897"},
		{"http=proxy.example:123;https=localhost:6080", "intranet.local", "http://localhost:6080"},
		{"http://[::1]:8000", "", "http://[::1]:8000"},
		{"http=127.0.0.1:99", "", ""},
		{"localhost:8000", "*.openai.com;*.internal", ""},
		{"127.0.0.1:7897", "chatgpt.com:443", ""},
		{"localhost:7897", "*", ""},
		{"https=remote.example:7897", "", ""},
		{"http://name:password@127.0.0.1:7897", "", ""},
		{"127.0.0.1:65536", "", ""},
		{"socks5://127.0.0.1:6000", "", ""},
	} {
		if got := loopbackHTTPSProxy(v.server, v.bypass); got != v.want {
			t.Errorf("server %q bypass %q got %q want %q", v.server, v.bypass, got, v.want)
		}
	}
}
