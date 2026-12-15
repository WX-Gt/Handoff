package gitdesk

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestTrustSelection(t *testing.T) {
	root := t.TempDir()
	hint := t.TempDir()
	d := Desk{TrustDir: t.TempDir(), Hints: t.TempDir()}
	tag := "old"
	id := "one"
	who := "alice"
	picked := root
	d.Pick = func(user, suggestion string) (string, error) { return picked, nil }
	run := func(action string, want int) State {
		t.Helper()
		b, _ := json.Marshal(Request{Action: action, ProjectID: id, Root: hint})
		r := httptest.NewRequest("POST", "http://localhost:8771/api/git", bytes.NewReader(b))
		r.Header.Set("Origin", "http://localhost:8771")
		r.Header.Set("X-Handoff-Session", tag)
		w := httptest.NewRecorder()
		d.Serve(w, r, func(string) (string, string) { return who, tag })
		if w.Code != want {
			t.Fatalf("%s: %d %s", action, w.Code, w.Body.String())
		}
		var s State
		if err := json.Unmarshal(w.Body.Bytes(), &s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	if err := os.WriteFile(filepath.Join(d.Hints, digest(who+"\x00"+id)+".txt"), []byte(hint), 0600); err != nil {
		t.Fatal(err)
	}
	if s := run("status", 200); s.Root != "" || s.SuggestedRoot != hint {
		t.Fatal("a hint cannot authorize a directory")
	}
	if s := run("connect", 200); s.Root != root {
		t.Fatal("used caller path in place of OS selection")
	}
	tag = "new"
	if run("status", 200).Root != root {
		t.Fatal("login lost trust")
	}
	id = "two"
	if run("status", 200).Root != "" {
		t.Fatal("trust crossed projects")
	}
	id = "one"
	who = "bob"
	if run("status", 200).Root != "" {
		t.Fatal("trust crossed accounts")
	}
	who = "alice"
	picked = ""
	run("connect", 200)
	if run("status", 200).Root != root {
		t.Fatal("cancel changed connection")
	}
	if err := os.Mkdir(filepath.Join(root, ".git"), 0700); err != nil {
		t.Fatal(err)
	}
	if s := run("status", 200); s.Root != "" || s.Notice == "" {
		t.Fatal("repository appeared without selection")
	}
	run("account", 409)
	run("disconnect", 200)
	if s := run("status", 200); s.Root != "" || s.SuggestedRoot != "" {
		t.Fatal("revocation failed")
	}
	if _, e := os.Stat(root); e != nil {
		t.Fatal(e)
	}
}
