package main

import (
	"context"
	"encoding/json"
	"handoff.local/demo/internal/gitdesk"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestGitPanelBrowser(t *testing.T) {
	t.Setenv("GIT_ALLOW_PROTOCOL", "file")
	if os.Getenv("HANDOFF_GIT_UI_CHECK") != "1" {
		t.Skip("optional Edge UI test")
	}
	a := offlineApp(t)
	root := t.TempDir()
	if e := os.WriteFile(filepath.Join(root, "README.md"), []byte("test document"), 0600); e != nil {
		t.Fatal(e)
	}
	a.gitDesk.TrustDir = t.TempDir()
	a.gitDesk.Pick = func(user, path string) (string, error) { return root, nil }
	a.gitDesk.GitHub = func(_ context.Context, login, name string) (string, error) {
		if name == "" {
			return "example", nil
		}
		return "https://github.com/example/demo.git", nil
	}
	srv := httptest.NewServer(a.teamHandler())
	defer srv.Close()
	cmd := exec.Command("node", "git-browser.mjs", srv.URL, root)
	if out, e := cmd.CombinedOutput(); e != nil {
		t.Fatalf("%v %s", e, out)
	}
}

type githubRoundTrip func(*http.Request) (*http.Response, error)

func (f githubRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestDeskSessionAndCreate(t *testing.T) {
	t.Setenv("GIT_ALLOW_PROTOCOL", "file")
	a, _ := accessFixture(t)
	root := t.TempDir()
	h := a.teamHandler()
	const origin = "http://127.0.0.1:8768"
	const repo = "https://github.com/tester/project.git"
	a.gitDesk.TrustDir = t.TempDir()
	a.gitDesk.Pick = func(user, path string) (string, error) {
		if user != "owner" || path != root {
			return "", os.ErrPermission
		}
		return root, nil
	}
	created := 0
	request := githubRoundTrip(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "api.github.com" || r.Header.Get("Authorization") != "Bearer example" {
			t.Fatal("incorrect endpoint")
		}
		data, code := "{\"login\":\"tester\"}", 200
		switch r.Method + " " + r.URL.Path {
		case "GET /user":
		case "GET /repos/tester/project":
			code = 404
		case "POST /user/repos":
			var v struct {
				Name    string
				Private bool
				Auto    bool
			}
			if json.NewDecoder(r.Body).Decode(&v) != nil || !v.Private || v.Name != "project" {
				t.Fatal("private only")
			}
			created++
			data, code = asJSON(map[string]any{"private": true, "clone_url": repo}), 201
		default:
			t.Fatal(r.URL)
		}
		return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(data))}, nil
	})
	a.gitDesk.GitHub = func(ctx context.Context, login, name string) (string, error) {
		return gitdesk.CreatePrivate(ctx, request, "example", login, name)
	}
	run := func(user string, q gitdesk.Request, want int) gitdesk.State {
		t.Helper()
		q.ProjectID = defaultProject
		r := httptest.NewRequest("POST", origin+"/api/git", strings.NewReader(asJSON(q)))
		r.AddCookie(&http.Cookie{Name: a.cookieName(), Value: user})
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", origin)
		r.Header.Set("X-Handoff-Session", digest("handoff-tab:"+user))
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %d %s", q.Action, w.Code, w.Body.String())
		}
		var s gitdesk.State
		if json.Unmarshal(w.Body.Bytes(), &s) != nil {
			t.Fatal("response")
		}
		return s
	}
	link := gitdesk.Request{Action: "connect", Root: root}
	run("bob", link, 403)
	s := run("owner", link, 200)
	if s.Ready || s.Root != root {
		t.Fatal(s)
	}
	run("bob", gitdesk.Request{Action: "init", Stamp: s.Stamp}, 403)
	s = run("owner", gitdesk.Request{Action: "init", Stamp: s.Stamp}, 200)
	if !s.Ready || s.Branch != "main" {
		t.Fatal(s)
	}
	run("owner", gitdesk.Request{Action: "create", Stamp: s.Stamp, Login: "changed", Name: "project"}, 409)
	run("owner", gitdesk.Request{Action: "bind", Stamp: s.Stamp, Repo: "https://user:pwd@github.com/a/b"}, 409)
	s = run("owner", gitdesk.Request{Action: "account", Stamp: s.Stamp}, 200)
	if s.Login != "tester" {
		t.Fatal(s)
	}
	s = run("owner", gitdesk.Request{Action: "create", Stamp: s.Stamp, Login: s.Login, Name: "project"}, 200)
	if s.Head != "" || s.Repo != repo || created != 1 {
		t.Fatal(s, created)
	}
	run("owner", gitdesk.Request{Action: "create", Stamp: s.Stamp, Login: "tester", Name: "project"}, 409)
	saved := a.gitDesk.TrustDir
	a.gitDesk = &gitdesk.Desk{TrustDir: saved}
	if got := run("owner", gitdesk.Request{Action: "status"}, 200); got.Root != root || got.Repo != repo {
		t.Fatalf("restart did not restore repository: %+v", got)
	}
	if got := run("bob", gitdesk.Request{Action: "status"}, 200); got.Root != "" {
		t.Fatal("trust crossed accounts")
	}
	run("owner", gitdesk.Request{Action: "disconnect"}, 200)
	run("owner", gitdesk.Request{Action: "init", Stamp: s.Stamp}, 403)
}
