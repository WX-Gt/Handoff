package localworkspace

import (
	"encoding/json"
	"os"
	"regexp"
	"strings"

	"handoff.local/demo/internal/ghsync"
)

var port = regexp.MustCompile(`(?:--port[= ]|PORT=|-p )(\d{2,5})\b`)
var goVersion = regexp.MustCompile(`(?m)^go\s+[\d.]+`)
var origin = regexp.MustCompile(`(?m)^\[remote "origin"\][^\[]*?^\s*url\s*=\s*([^\r\n]+)`)
var remote = regexp.MustCompile(`^(?:(?:https?|ssh)://(?:git@)?[\w.-]+(?::[0-9]+)?/|git@[\w.-]+:)[\w./-]+$`)
var ref = regexp.MustCompile(`^ref: refs/heads/[\w./-]+$`)
var commit = regexp.MustCompile(`(?i)^(?:[a-f0-9]{40}|[a-f0-9]{64})$`)
var unsafeText = regexp.MustCompile(`(?i)(?:password|token|secret|api[_-]?key|密码|令牌)\s*[:=]|\b[a-z]:[\\/]|\\\\|(?:^|\s)/(?:home|Users|root)/|\x00`)

func clean(v string) bool { return !unsafeText.MatchString(v) && !ghsync.LikelySecret.MatchString(v) }

// Return a reduced manifest for the shared discovery UI. Script bodies,
// dependency URLs, environment variables and arbitrary properties stay out.
func nodeManifest(raw string) string {
	var pkg struct {
		Dependencies, DevDependencies map[string]any
		Scripts                       map[string]string
	}
	if json.Unmarshal([]byte(raw), &pkg) != nil {
		return "!"
	}
	deps, scripts := map[string]string{}, map[string]string{}
	for _, k := range []string{"react", "vue", "next", "typescript", "esbuild", "vite", "express"} {
		if pkg.Dependencies[k] != nil || pkg.DevDependencies[k] != nil {
			deps[k] = "*"
		}
	}
	for _, k := range []string{"build:team", "build", "compile", "dev", "start", "serve", "team", "test:handoff", "test", "check"} {
		if v, ok := pkg.Scripts[k]; ok {
			scripts[k] = port.FindString(v)
		}
	}
	data, _ := json.Marshal(map[string]any{"dependencies": deps, "scripts": scripts})
	return string(data)
}
func portable(raw string) string {
	var doc map[string]any
	if json.Unmarshal([]byte(raw), &doc) != nil || doc["format"] != float64(1) {
		return "!"
	}
	rows, ok := doc["resources"].([]any)
	if !ok {
		return "!"
	}
	selectFields := func(src map[string]any, keys ...string) map[string]any {
		out := map[string]any{}
		for _, k := range keys {
			if v, ok := src[k].(string); ok && len(v) <= 16000 && clean(v) {
				out[k] = v
			}
		}
		return out
	}
	dest := selectFields(doc, "repo", "branch", "base", "stack", "setup", "build", "start", "test", "services")
	dest["format"] = 1
	resources := []map[string]any{}
	for _, row := range rows[:min(len(rows), 64)] {
		item, ok := row.(map[string]any)
		if !ok || item["kind"] != "source" && item["kind"] != "reference" {
			continue
		}
		resources = append(resources, selectFields(item, "path", "kind", "note", "lane", "agent"))
	}
	dest["resources"] = resources
	data, _ := json.Marshal(dest)
	return string(data)
}
func manifests(root *os.Root, files map[string]string) bool {
	partial := false
	get := func(name string) string {
		s, ok := read(root, name)
		if !ok {
			partial = true
		}
		return s
	}
	if raw := get("package.json"); raw != "" {
		files["package.json"] = nodeManifest(raw)
	}
	if raw := get("go.mod"); raw != "" {
		files["go.mod"] = goVersion.FindString(raw) + "\n"
	}
	if get("Cargo.toml") != "" {
		files["Cargo.toml"] = "present"
	}
	if raw := get(".handoff/project.yaml"); raw != "" {
		files[".handoff/project.yaml"] = portable(raw)
	}
	for _, k := range []string{".handoff/architecture.md", ".handoff/rules.md"} {
		if raw := get(k); raw != "" {
			if clean(raw) {
				files[k] = raw
			} else {
				partial = true
			}
		}
	}
	if match := origin.FindStringSubmatch(get(".git/config")); match != nil {
		addr := strings.TrimSpace(match[1])
		if remote.MatchString(addr) && !ghsync.LikelySecret.MatchString(strings.Replace(addr, "ssh://git@", "ssh://", 1)) {
			files[".git/config"] = "[remote \"origin\"]\nurl = " + addr
		} else {
			partial = true
		}
	}
	head := strings.TrimSpace(get(".git/HEAD"))
	if commit.MatchString(head) {
		files[".git/HEAD"] = head
	}
	if ref.MatchString(head) && !strings.Contains(head, "..") && clean(head) && len(head) < 256 {
		files[".git/HEAD"] = head
		name := strings.TrimPrefix(head, "ref: ")
		sha := strings.TrimSpace(get(".git/" + name))
		if sha == "" {
			for _, line := range strings.Split(get(".git/packed-refs"), "\n") {
				hash, branch, _ := strings.Cut(strings.TrimSpace(line), " ")
				if branch == name {
					sha = hash
					break
				}
			}
		}
		if commit.MatchString(sha) {
			files[".git/"+name] = sha
		}
	}
	return partial
}
