package localworkspace

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func write(t *testing.T, base, name, value string) {
	t.Helper()
	path := filepath.Join(base, name)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(value), 0600); err != nil {
		t.Fatal(err)
	}
}
func serve(t *testing.T, m *Manager, body, origin, user, tag string, want int) response {
	t.Helper()
	r := httptest.NewRequest("POST", local+"/api/local/workspace", strings.NewReader(body))
	r.Header.Set("Origin", origin)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-Handoff-Session", tag)
	w := httptest.NewRecorder()
	m.Serve(w, r, func(project string) (string, string) {
		if project == "denied" {
			return "", ""
		}
		return user, tag
	})
	if w.Code != want || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("got %d, want %d: %s", w.Code, want, w.Body.String())
	}
	var data response
	if err := json.Unmarshal(w.Body.Bytes(), &data); err != nil {
		t.Fatal(err)
	}
	return data
}

const local = "http://127.0.0.1:8771"

func call(t *testing.T, m *Manager, q request, want int) response {
	t.Helper()
	b, _ := json.Marshal(q)
	return serve(t, m, string(b), local, "alice", "tag", want)
}
func fake(t *testing.T, root string) *Manager {
	m := New("test")
	m.dir = t.TempDir()
	m.pick = func(_, _, _ string) (string, error) { return root, nil }
	return m
}

func TestLocalLifecycle(t *testing.T) {
	root := filepath.Join(t.TempDir(), "图书 项目")
	write(t, root, "main.go", "private source")
	m := fake(t, root)
	pick := call(t, m, request{Action: "pick"}, 200)
	if pick.Root != root || pick.Ticket == "" || pick.Scan == nil {
		t.Fatal("no preview")
	}
	state := request{Action: "status", ProjectID: "one"}
	if call(t, m, state, 200).Root != "" {
		t.Fatal("preview persisted")
	}
	bind := request{Action: "bind", ProjectID: "one", Ticket: pick.Ticket}
	encoded, _ := json.Marshal(bind)
	serve(t, m, string(encoded), local, "bob", "tag", 409)
	serve(t, m, string(encoded), local, "alice", "other", 409)
	saved := call(t, m, bind, 200)
	call(t, m, bind, 409)
	again := New("test")
	again.dir = m.dir
	if got := call(t, again, state, 200); got.Root != root || got.Invalid || got.Scan != nil {
		t.Fatal(got)
	}
	if call(t, m, request{Action: "status", ProjectID: "two"}, 200).Root != "" {
		t.Fatal("cross project")
	}
	if serve(t, m, `{"action":"status","projectId":"one"}`, local, "bob", "tag", 200).Root != "" {
		t.Fatal("cross user")
	}
	write(t, root, "go.mod", "go 1.24")
	refresh := request{Action: "refresh", ProjectID: "one", Revision: saved.Revision}
	if got := call(t, m, refresh, 200); got.Scan.Files["go.mod"] != "go 1.24\n" {
		t.Fatal(got)
	}
	if err := os.Rename(root, root+"-old"); err != nil {
		t.Fatal(err)
	}
	write(t, root, "other.ts", "new")
	if !call(t, m, state, 200).Invalid {
		t.Fatal("directory substitution")
	}
	call(t, m, refresh, 409)
	pick = call(t, m, request{Action: "pick", ProjectID: "one", Revision: saved.Revision}, 200)
	bind.Ticket = pick.Ticket
	call(t, m, request{Action: "bind", ProjectID: "two", Ticket: pick.Ticket}, 409)
	updated := call(t, m, bind, 200)
	call(t, m, request{Action: "disconnect", ProjectID: "one", Revision: saved.Revision}, 409)
	call(t, m, request{Action: "disconnect", ProjectID: "one", Revision: updated.Revision}, 200)
	if call(t, m, state, 200).Root != "" {
		t.Fatal("still linked")
	}
	if data, err := os.ReadFile(filepath.Join(root, "other.ts")); err != nil || string(data) != "new" {
		t.Fatal("project modified")
	}
}

func TestLocalGate(t *testing.T) {
	m := fake(t, t.TempDir())
	serve(t, m, `{"action":"pick","root":"C:/"}`, local, "alice", "tag", 400)
	serve(t, m, `{"action":"pick"}{}`, local, "alice", "tag", 400)
	serve(t, m, `{"action":"pick"}`, "https://example.org", "alice", "tag", 403)
	serve(t, m, `{"action":"pick"}`, local, "alice", "", 403)
	call(t, m, request{Action: "pick", ProjectID: "denied"}, 403)
	pick := call(t, m, request{Action: "pick"}, 200)
	p := m.pending[pick.Ticket]
	p.expires = time.Now().Add(-time.Second)
	m.pending[pick.Ticket] = p
	call(t, m, request{Action: "bind", ProjectID: "a", Ticket: pick.Ticket}, 409)
	if !call(t, fake(t, ""), request{Action: "pick"}, 200).Cancelled {
		t.Fatal("cancel")
	}
	r := httptest.NewRequest("POST", local+"/api/local/workspace", strings.NewReader(`{"action":"pick"}`))
	r.Header.Set("Origin", local)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-Handoff-Session", "tag")
	w := httptest.NewRecorder()
	n := 0
	m.Serve(w, r, func(string) (string, string) {
		n++
		if n == 1 {
			return "alice", "tag"
		}
		return "bob", "tag"
	})
	if w.Code != 403 || len(m.pending) != 0 {
		t.Fatal("session changed during selection")
	}
}

func TestScanFiltered(t *testing.T) {
	root := t.TempDir()
	sha := strings.Repeat("a", 40)
	for name, raw := range map[string]string{
		".git/config": "[remote \"origin\"]\n url = https://github.com/team/demo.git\n[credential]\n helper = private-value",
		".git/HEAD":   "ref: refs/heads/main\n", ".git/packed-refs": sha + " refs/heads/main\n",
		".handoff/project.yaml": `{"format":1,"root":"private-value","login":"private-value","build":"go build","services":"http://127.0.0.1:3000","resources":[{"kind":"access","path":"private-value"}]}`,
		".handoff/rules.md":     "password=private-value", ".handoff/architecture.md": "layered",
		"go.mod": "module private-value\ngo 1.24", "Cargo.toml": "private-value",
		"package.json": `{"dependencies":{"react":"private-value"},"scripts":{"start":"private-value --port 4567"}}`,
		"src/main.ts":  "private-value", "node_modules/private-value.ts": "x", "data/private-value.ts": "x", ".env": "private-value", "credentials.md": "private-value",
		"README.md": "private-value", "dist/a.ts": "x", "a/b/c/d/e/f/g/h/i/private-value.ts": "x",
	} {
		write(t, root, name, raw)
	}
	m := fake(t, root)
	s := call(t, m, request{Action: "pick"}, 200).Scan
	raw, _ := json.Marshal(s)
	if strings.Contains(string(raw), "private-value") || !s.Partial || s.Files[".git/refs/heads/main"] != sha || !strings.Contains(s.Files[".git/config"], "github.com/team/demo") || !strings.Contains(s.Files["package.json"], "--port 4567") || !strings.Contains(s.Files[".handoff/project.yaml"], "go build") || !strings.Contains(string(raw), "src/main.ts") || !strings.Contains(s.Files[".handoff/project.yaml"], "http://127.0.0.1:3000") {
		t.Fatalf("scan: %s", raw)
	}
	write(t, root, ".git/config", "[remote \"origin\"]\n url = https://private-value@github.com/org/repo")
	write(t, root, ".handoff/architecture.md", strings.Repeat("a", maxBytes+1))
	s = call(t, m, request{Action: "pick"}, 200).Scan
	if s.Files[".git/config"] != "" || s.Files[".handoff/architecture.md"] != "" {
		t.Fatal("sensitive or oversized metadata")
	}
}
func TestNoLinkedMetadata(t *testing.T) {
	root, other := t.TempDir(), t.TempDir()
	write(t, other, "rules.md", "linked")
	if e := os.Symlink(other, filepath.Join(root, ".handoff")); e != nil {
		if runtime.GOOS != "windows" {
			t.Skip(e)
		}
		cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", "New-Item -ItemType Junction -Path $env:TEST_LINK -Target $env:TEST_TARGET -ErrorAction Stop")
		cmd.Env = append(os.Environ(), "TEST_LINK="+filepath.Join(root, ".handoff"), "TEST_TARGET="+other)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("junction: %v %s", err, out)
		}
	}
	if s := call(t, fake(t, root), request{Action: "pick"}, 200).Scan; s.Files[".handoff/rules.md"] != "" {
		t.Fatal("followed link")
	}
}
