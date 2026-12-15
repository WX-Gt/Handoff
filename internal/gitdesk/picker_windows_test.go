package gitdesk

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWindowsDirectoryPicker(t *testing.T) {
	if os.Getenv("WORKSPACE_PICKER_TEST") != "1" {
		t.Skip("optional Windows dialog integration test")
	}
	target := filepath.Join(t.TempDir(), "测试 项目")
	if err := os.Mkdir(target, 0700); err != nil {
		t.Fatal(err)
	}
	got, err := pickDirectory("Git UI Test", target)
	if err != nil || got != target {
		t.Fatalf("picker returned %q, want %q: %v", got, target, err)
	}
}
