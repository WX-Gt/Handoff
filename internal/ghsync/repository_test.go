package ghsync

import (
	"strings"
	"testing"
)

func TestRepository(t *testing.T) {
	for _, raw := range []string{"http://github.com/user/name", "https://user:token@github.com/a/b", "https://github.com.fake/a/b", "https://github.com/a/..", "https://github.com/a/dir/r", "https://github.com/a/b?token", "https://github.com/a/b\n", "https://github.com/a/b;echo", "file:///tmp/r"} {
		if Repository(raw) != "" {
			t.Fatal(raw)
		}
	}
	if Repository("https://github.com/my-team/a.b") != "https://github.com/my-team/a.b.git" {
		t.Fatal("canonical URL")
	}
	for _, s := range []string{"main", "abcd", strings.Repeat("0", 40), strings.Repeat("a", 39) + ";"} {
		if ValidCommit(s) {
			t.Fatal(s)
		}
	}
}
