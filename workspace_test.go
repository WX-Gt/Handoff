package main

import (
	"archive/zip"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func grantFixture(t *testing.T, a *App, x Task, dev bool) {
	t.Helper()
	dir := filepath.Join(a.dir, "workspace-access")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(workspaceGrant{Remote: x.Remote, Task: x.ID, Owner: x.Owner, Root: x.Execution.Root, Project: x.ProjectID, Version: x.Execution.Version, Files: workFiles(x), Expires: time.Now().Unix() + 60, Develop: dev, Suite: "none"})
	if err := os.WriteFile(filepath.Join(dir, x.ID+".json"), data, 0600); err != nil {
		t.Fatal(err)
	}
}
func TestWorkflows(t *testing.T) {
	t.Setenv("HANDOFF_LEGACY_CLI", "1")
	bin := filepath.Join(t.TempDir(), "sim.exe")
	if data, e := exec.Command(filepath.Join(runtime.GOROOT(), "bin", "go.exe"), "build", "-o", bin, "./testdata/fakecli").CombinedOutput(); e != nil {
		t.Fatal(e, string(data))
	}
	t.Setenv("HANDOFF_CODEX_EXE", bin)
	t.Setenv("HANDOFF_CLAUDE_EXE", bin)
	t.Run("fixed-container-presets", func(t *testing.T) {
		data, e := os.ReadFile(bin)
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(filepath.Dir(bin), "docker.exe"), data, 0700); e != nil {
			t.Fatal(e)
		}
		t.Setenv("PATH", filepath.Dir(bin))
		for _, suite := range []string{"go", "node"} {
			if _, e := testSnapshot(context.Background(), []sourceFile{{Path: "app.go", Text: "package demo"}}, suite); e != nil {
				t.Fatal(e)
			}
		}
		if _, e := testSnapshot(context.Background(), nil, "arbitrary"); e == nil {
			t.Fatal("custom command accepted")
		}
	})
	for _, agent := range []string{"codex", "claude"} {
		t.Run(agent, func(t *testing.T) {
			a := offlineApp(t)
			root := t.TempDir()
			write := func(path, body string) {
				if err := os.WriteFile(filepath.Join(root, path), []byte(body), 0600); err != nil {
					t.Fatal(err)
				}
			}
			read := func(path string) string {
				b, err := os.ReadFile(filepath.Join(root, path))
				if err != nil {
					t.Fatal(err)
				}
				return string(b)
			}
			initial := "package example\nfunc original() {}\n"
			write("app.go", initial)
			write("meta.json", "{}")
			write("notes.md", "test")
			p, err := a.saveProject("owner", Project{Name: "工作区"})
			if err != nil {
				t.Fatal(err)
			}
			_, err = a.saveExecution(p, executionProfile{Root: root, Resources: []executionResource{{Path: "app.go", Kind: "source", Write: true}, {Path: "meta.json", Kind: "source", Write: true}, {Path: "notes.md", Kind: "reference"}}}, nil)
			if err != nil {
				t.Fatal(err)
			}
			create := func() Task {
				x := mustAct(t, a, Request{Action: "create", ProjectID: p.ID, Lane: "backend", Title: "工作区", Criteria: "验收", Agent: agent})
				return mustAct(t, a, Request{Action: "claim", ID: x.ID})
			}
			work := func(x Task) Task {
				if !a.workOne(x.ID) {
					t.Fatal("worker")
				}
				x, _ = a.get(x.ID)
				if x.Status != "review" {
					t.Fatal(x.Status, x.Error)
				}
				return x
			}
			x := create()
			q := Request{Action: "queue", ID: x.ID, WorkMode: "develop"}
			if _, e := a.teamAction("owner", q); e == nil {
				t.Fatal("missing grant")
			}
			grantFixture(t, a, x, false)
			if _, e := a.teamAction("owner", q); e == nil {
				t.Fatal("read only")
			}
			q.WorkMode = "analyze"
			x = work(mustAct(t, a, q))
			if len(x.Versions[0].Work.Changes) > 0 || !strings.Contains(x.Versions[0].Body, "app.go") {
				t.Fatal("analysis")
			}
			x = mustAct(t, a, Request{Action: "approve", ID: x.ID, Version: 1})
			if filepath.Ext(x.File) != ".md" {
				t.Fatal(x.File)
			}
			x = create()
			grantFixture(t, a, x, true)
			q.ID = x.ID
			q.WorkMode = "develop"
			x = work(mustAct(t, a, q))
			if len(x.Versions[0].Work.Changes) != 2 || read("app.go") != initial {
				t.Fatal("not isolated")
			}
			x = work(mustAct(t, a, Request{Action: "reject", ID: x.ID, Version: 1, Feedback: "再修订"}))
			w := x.Versions[1].Work
			if len(w.Changes) != 2 || w.Changes[0].Before != initial || !strings.Contains(w.Changes[0].After, "revised") {
				t.Fatal("revision lost")
			}
			merge := Request{Action: "merge", ID: x.ID, Version: 2, Baseline: w.Baseline}
			if _, e := a.teamAction("owner", merge); e == nil {
				t.Fatal("premature merge")
			}
			x = mustAct(t, a, Request{Action: "approve", ID: x.ID, Version: 2})
			if read("app.go") != initial {
				t.Fatal("approval wrote to project")
			}
			z, err := zip.OpenReader(filepath.Join(a.dir, x.File))
			if err != nil {
				t.Fatal(err)
			}
			defer z.Close()
			if len(z.File) != 3 {
				t.Fatal("archive incomplete")
			}
			if _, e := a.teamAction("other", merge); e == nil {
				t.Fatal("wrong owner")
			}
			write("notes.md", "changed")
			if _, e := a.teamAction("owner", merge); e == nil || read("app.go") != initial {
				t.Fatal("stale input merged")
			}
			write("notes.md", "test")
			grantFixture(t, a, x, false)
			if _, e := a.teamAction("owner", merge); e == nil {
				t.Fatal("revoked write grant")
			}
			grantFixture(t, a, x, true)
			file := filepath.Join(a.dir, "workspace-access", x.ID+".json")
			b, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			var expired workspaceGrant
			if err = json.Unmarshal(b, &expired); err != nil {
				t.Fatal(err)
			}
			expired.Expires = time.Now().Unix() - 1
			payload, _ := json.Marshal(expired)
			if err = os.WriteFile(file, payload, 0600); err != nil {
				t.Fatal(err)
			}
			if _, e := a.teamAction("owner", merge); e == nil {
				t.Fatal("expired grant")
			}
			grantFixture(t, a, x, true)
			if _, err := a.db.query("CREATE TRIGGER stop_merge BEFORE UPDATE ON tasks BEGIN SELECT RAISE(ABORT, 'test'); END"); err != nil {
				t.Fatal(err)
			}
			if _, e := a.teamAction("owner", merge); e == nil || read("app.go") != initial || read("meta.json") != "{}" {
				t.Fatal("rollback failed")
			}
			if _, err := a.db.query("DROP TRIGGER stop_merge"); err != nil {
				t.Fatal(err)
			}
			x = mustAct(t, a, merge)
			if x.MergedAt == "" || !strings.Contains(read("app.go"), "revised") || read("meta.json") != `{"done":true}` {
				t.Fatal("merge incorrect")
			}
			if _, e := a.teamAction("owner", merge); e == nil {
				t.Fatal("repeated merge")
			}
			next := create()
			found := false
			for _, m := range next.Kit {
				if strings.HasPrefix(m.ID, "WORK-"+x.ID) && strings.Contains(m.Body, "app.go") && strings.Contains(m.Name, "已合入") {
					found = true
				}
			}
			if !found {
				t.Fatal("next task missing merged context")
			}
		})
	}
}
func TestWorkspaceScope(t *testing.T) {
	files := []sourceFile{{Path: "a", Text: "foo foo", Write: true}, {Path: "b", Text: "read"}}
	for _, edit := range []workEdit{{"../c", "", "new"}, {"a", "foo", "bad"}, {"b", "read", "changed"}, {"a", "", "overwrite"}} {
		if applyEdits(files, []workEdit{edit}) == nil {
			t.Fatal("unauthorized edit", edit)
		}
	}
	if err := applyEdits(files, []workEdit{{"a", "foo foo", "ok"}}); err != nil || files[0].Text != "ok" {
		t.Fatal(err)
	}
}

func TestDefaultWorkspaceInventory(t *testing.T) {
	c := defaultExecution(Project{ID: defaultProject, Name: "Handoff"})
	for _, lane := range []string{"frontend", "backend"} {
		p, err := c.selectFor(Task{Lane: lane}, nil)
		if err != nil {
			t.Fatal(err)
		}
		g := workspaceGrant{Root: c.Root, Files: workFiles(Task{Execution: &p})}
		if _, _, err = inventory(g, developMode); err != nil {
			t.Error(lane, err)
		}
	}
}
func TestScratchGit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("Git not installed")
	}
	root := t.TempDir()
	t.Setenv("USERPROFILE", t.TempDir())
	for _, args := range [][]string{{"init", "-q"}, {"-c", "user.name=Test", "-c", "user.email=fixture@example.org", "commit", "--allow-empty", "-qm", "fixture"}} {
		if _, err := gitCommand(root, args...); err != nil {
			t.Fatal(err)
		}
	}
	head, err := workspaceHead(root)
	if err != nil || head == "" {
		t.Fatal(err)
	}
	scratch, cleanup, err := openScratch(root, head)
	if err != nil {
		t.Fatal(err)
	}
	got, e := workspaceHead(scratch)
	if err = cleanup(); err != nil {
		t.Fatal(err)
	}
	if got != head || e != nil {
		t.Fatal("wrong worktree HEAD")
	}
	if _, e = os.Stat(scratch); !os.IsNotExist(e) {
		t.Fatal("worktree left behind")
	}
}
