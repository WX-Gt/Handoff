package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGitHubBatch(t *testing.T) {
	a, req := accessFixture(t)
	p, err := a.saveProject("owner", Project{Name: "代码交接", Private: true})
	if err != nil {
		t.Fatal(err)
	}
	const repo = "https://github.com/example/demo.git"
	sha := strings.Repeat("a", 40)
	_, err = a.saveExecution(p, executionProfile{Repo: repo}, nil)
	if err != nil {
		t.Fatal(err)
	}
	task := mustAct(t, a, Request{Action: "create", ProjectID: p.ID, Title: "接续", Criteria: "核对", Lane: "backend"})
	task = mustAct(t, a, Request{Action: "claim", ID: task.ID})
	post := func(action, commit string, seq, status int) string {
		t.Helper()
		q := fileRequest{Action: action, Commit: commit, ID: task.ID, Run: task.FileRun, KitUpdated: task.KitUpdated, Seq: seq}
		body := req("owner", "/api/file-handoff", asJSON(q), status)
		task, _ = a.get(task.ID)
		return body
	}
	post("create", "", 0, 200)
	run := task.FileRun
	post("rotate", "not-a-sha", 0, 409)
	if task.FileRun != run {
		t.Fatal("bad ID rotated task")
	}
	post("rotate", sha, 0, 200)
	check := func(want bool) {
		t.Helper()
		packet, err := a.assemblePacket(task, 0, p, "zip", true)
		if err != nil {
			t.Fatal(err)
		}
		needle := "-restore " + repo + " -commit " + sha
		text, err := os.ReadFile(filepath.Join(a.dir, task.folder(), "TASK.md"))
		if err != nil || strings.Contains(string(text), needle) != want || strings.Contains(packet.Files[0].Text, needle) != want {
			t.Fatal("checkout instructions disagree", err)
		}
	}
	check(true)
	if err = os.WriteFile(filepath.Join(a.dir, task.folder(), "DRAFT.md"), []byte("进度"), 0600); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(post("save", "", 0, 200), sha) {
		t.Fatal("checkpoint lost commit")
	}
	check(true)
	post("recover", "", 1, 200)
	check(true)
	post("rotate", "", 1, 200)
	check(false)
}
