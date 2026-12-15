package ghsync

import "regexp"

var LikelySecret = regexp.MustCompile(`(?i)-----BEGIN [A-Z ]*PRIVATE KEY-----|(?:https?|ssh)://[^/\s]+@|(?:password|passwd|api[_-]?key|access[_-]?token|client[_-]?secret|密码|令牌)["']?\s*[:=]\s*["']?[^\s"'{<>$},;]{4,}|bearer\s+[a-z0-9._~-]{12,}|(?:sk-|ghp_|github_pat_)[a-z0-9_-]{16,}`)
