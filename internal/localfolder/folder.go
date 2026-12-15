// Package localfolder shares the native picker and filesystem identity checks.
// Each caller separately defines and stores its own scope of access.
package localfolder

import (
	"os"
	"path/filepath"
	"strings"
)

func Valid(root string) bool {
	if !filepath.IsAbs(root) || filepath.Clean(root) != root || filepath.Dir(root) == root || strings.HasPrefix(root, "\\") || strings.ContainsAny(root, "\r\n\x00") || !fixedVolume(root) {
		return false
	}
	real, e := filepath.EvalSymlinks(root)
	info, err := os.Stat(root)
	return err == nil && info.IsDir() && e == nil && strings.EqualFold(real, root)
}
