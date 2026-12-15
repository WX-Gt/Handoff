package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGitHubRoundTrip(t *testing.T) {
	// The test must never contact the network or use a real credential helper.
	t.Setenv("GIT_ALLOW_PROTOCOL", "file")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(t.TempDir(), "config"))
	t.Setenv("GIT_CONFIG_COUNT", "0")
	src := gitDir(t.TempDir())
	remote := gitDir(t.TempDir())
	dest := t.TempDir()
	const repo = "https://github.com/example/demo.git"
	git := func(dir gitDir, args ...string) string {
		t.Helper()
		s, e := dir.git(args...)
		if e != nil {
			t.Fatal(e)
		}
		return s
	}
	write := func(path, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(string(src), path), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	git(remote, "init", "--bare")
	git(src, "init", "-b", "main")
	git(src, "config", "user.name", "Example")
	git(src, "config", "user.email", "test@example.invalid")
	git(src, "remote", "add", "origin", repo)
	write("file.txt", "base")
	write("old.txt", "remove me")
	git(src, "add", "file.txt", "old.txt")
	git(src, "commit", "-m", "base")
	head := git(src, "rev-parse", "HEAD")
	snapshot := func(repo, input string) (string, error) {
		return src.snapshot(repo, strings.NewReader(input+"\n"), io.Discard)
	}
	const ok = "example/demo"
	if s, e := snapshot(repo, ok); e != nil || s != head {
		t.Fatal(s, e)
	}
	if _, e := snapshot(repo, ""); e == nil {
		t.Fatal("confirmation skipped")
	}
	if _, e := snapshot("https://github.com/other/demo.git", ok); e == nil {
		t.Fatal("origin mismatch")
	}
	write(".env", "local")
	git(src, "add", "-f", ".env")
	if _, e := snapshot(repo, ok); e == nil {
		t.Fatal("accepted .env")
	}
	git(src, "restore", "--staged", ".env")
	write("file.txt", "staged")
	write("新增.txt", "new")
	git(src, "add", "file.txt", "新增.txt")
	git(src, "rm", "old.txt")
	write("file.txt", "not staged")
	status := git(src, "status", "--porcelain")
	sha, e := snapshot(repo, ok)
	if e != nil || sha == head {
		t.Fatal(sha, e)
	}
	if git(src, "rev-parse", "HEAD") != head || git(src, "status", "--porcelain") != status {
		t.Fatal("modified index or branch")
	}
	// Rewrite the transport only after checking origin. Both directions now use a local bare repository.
	git(src, "config", "--global", "url."+filepath.ToSlash(string(remote))+".insteadOf", repo)
	if e = src.push(repo, sha, io.Discard); e != nil {
		t.Fatal(e)
	}
	if refs := git(remote, "for-each-ref", "--format=%(refname)"); refs != "refs/heads/handoff/"+sha {
		t.Fatal(refs)
	}
	restored, e := restoreGitHub(dest, repo, sha)
	if e != nil {
		t.Fatal(e)
	}
	if git(gitDir(restored), "rev-parse", "HEAD") != sha {
		t.Fatal("wrong commit")
	}
	for name, want := range map[string]string{"file.txt": "staged", "新增.txt": "new"} {
		data, err := os.ReadFile(filepath.Join(restored, name))
		if err != nil || string(data) != want {
			t.Fatal(name, err)
		}
	}
	for _, name := range []string{".env", "old.txt"} {
		if _, err := os.Stat(filepath.Join(restored, name)); !os.IsNotExist(err) {
			t.Fatal(name)
		}
	}
	git(remote, "update-ref", "refs/heads/handoff/"+sha, head)
	if _, err := restoreGitHub(dest, repo, sha); err == nil {
		t.Fatal("accepted moved branch")
	}
	if git(gitDir(restored), "rev-parse", "HEAD") != sha {
		t.Fatal("overwrote an existing checkout")
	}
}
