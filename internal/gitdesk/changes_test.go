package gitdesk

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDeskChanges(t *testing.T) {
	t.Setenv("GIT_ALLOW_PROTOCOL", "file")
	c := checkout{context.Background(), t.TempDir()}
	git := func(c checkout, args ...string) string {
		t.Helper()
		s, e := c.git(args...)
		if e != nil {
			t.Fatal(e)
		}
		return s
	}
	file := "工作 file.txt"
	write := func(c checkout, path, data string) {
		t.Helper()
		if e := os.WriteFile(filepath.Join(c.root, path), []byte(data), 0600); e != nil {
			t.Fatal(e)
		}
	}
	git(c, "init", "-b", "main")
	write(c, file, "first")
	write(c, ".env", "local")
	s, err := c.status()
	if err != nil {
		t.Fatal(err)
	}
	act := func(action string, files ...string) State {
		t.Helper()
		next, e := c.run(Request{Action: action, Stamp: s.Stamp, Message: "update", Files: files, Email: "example@example.invalid", Author: "Tester"}, nil)
		if e != nil {
			t.Fatal(action, e)
		}
		return next
	}
	for _, path := range []string{".env", "../oops", ":(all)"} {
		if _, e := c.run(Request{Action: "stage", Stamp: s.Stamp, Files: []string{path}}, nil); e == nil {
			t.Fatal(path)
		}
	}
	s = act("stage", file)
	s = act("unstage", file)
	s = act("stage", file)
	if !strings.Contains(act("diff").Diff, "first") {
		t.Fatal("no staged diff")
	}
	s = act("commit")
	if s.Head == "" || len(s.Files) != 1 {
		t.Fatal(s)
	}
	remote := checkout{context.Background(), t.TempDir()}
	git(remote, "init", "--bare", "-b", "main")
	if err = c.push(remote.root, s.Head, "main"); err != nil {
		t.Fatal(err)
	}
	other := checkout{context.Background(), t.TempDir()}
	git(other, "clone", "--no-recurse-submodules", "--", remote.root, ".")
	write(c, file, "second")
	s = act("status")
	s = act("stage", file)
	write(c, file, "third")
	git(c, "add", "--", file)
	if _, e := c.run(Request{Action: "commit", Stamp: s.Stamp, Message: "stale"}, nil); e == nil {
		t.Fatal("stale index")
	}
	s = act("status")
	s = act("commit")
	if err = c.push(remote.root, s.Head, "main"); err != nil {
		t.Fatal(err)
	}
	if err = other.pull(remote.root, "main"); err != nil || git(other, "rev-parse", "HEAD") != s.Head {
		t.Fatal(err)
	}
	for _, x := range []checkout{c, other} {
		write(x, file, x.root)
		git(x, "add", "--", file)
		git(x, "-c", "user.name=Tester", "-c", "user.email=test@example.invalid", "commit", "-m", "diverge")
	}
	if err = c.push(remote.root, git(c, "rev-parse", "HEAD"), "main"); err != nil {
		t.Fatal(err)
	}
	head := git(other, "rev-parse", "HEAD")
	if other.pull(remote.root, "main") == nil || git(other, "rev-parse", "HEAD") != head {
		t.Fatal("merged diverged branches")
	}
}
