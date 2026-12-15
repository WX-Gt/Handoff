// Package ghsync defines the repository and snapshot identifiers shared by
// task packets, the desktop workbench and the sync client.
package ghsync

import (
	"regexp"
	"strings"
)

var address = regexp.MustCompile(`^https://github\.com/([a-zA-Z0-9][a-zA-Z0-9-]{0,38})/([a-zA-Z0-9_.-]{1,104})$`)
var commit = regexp.MustCompile(`^[0-9a-f]{40}$`)

func Repository(raw string) string {
	m := address.FindStringSubmatch(strings.TrimSuffix(raw, "/"))
	if m == nil {
		return ""
	}
	name := strings.TrimSuffix(m[2], ".git")
	if name == "" || name == "." || name == ".." || len(name) > 100 || strings.HasSuffix(name, ".git") {
		return ""
	}
	return "https://github.com/" + m[1] + "/" + name + ".git"
}

func ValidCommit(s string) bool {
	return commit.MatchString(s) && s != strings.Repeat("0", 40)
}

func SensitivePath(path string) bool {
	return privatePath.MatchString(path) || strings.HasPrefix(path, ".tools/") || strings.HasPrefix(path, "node_modules/") || strings.HasSuffix(strings.ToLower(path), ".exe")
}

var privatePath = regexp.MustCompile("(?i)(^|/)(\\.env($|\\.)|\\.ssh/|\\.aws/|\\.npmrc$|\\.netrc$|id_(rsa|ed25519)|credentials?\\.|secrets?\\.|data(-[^/]*)?/|.*\\.(pem|key|pfx|p12|db|sqlite3?)$)")
