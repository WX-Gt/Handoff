package localworkspace

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"handoff.local/demo/internal/ghsync"
)

const maxEntries = 12000
const maxBytes = 512 << 10

type report struct {
	Name    string            `json:"name"`
	Paths   []string          `json:"paths"`
	Files   map[string]string `json:"files"`
	Visited int               `json:"visited"`
	Elapsed int64             `json:"elapsedMs"`
	Partial bool              `json:"partial"`
}

var ignore = regexp.MustCompile(`(?i)^(\.|credentials?\.|secrets?\.|passwords?\.|账号密码|账户密码|data(-.*)?$|node_modules$|build$|dist$|vendor$|target$|coverage$|bin$|obj$)|[\\:*?"<>|\x00-\x1f]`)
var source = regexp.MustCompile(`(?i)\.(go|ts|tsx|js|jsx|vue|svelte|rs|cs|java|css|html|md)$`)
var primary = regexp.MustCompile(`(?i)^(README\.md|main\.go|src/(main|App|index)\.|Team\.tsx|server\.|index\.)`)
var secondary = regexp.MustCompile(`(?i)test|spec|mock|fixture|\.min\.`)

func scan(ctx context.Context, b binding) *report {
	start := time.Now()
	root, e := os.OpenRoot(b.Root)
	if e != nil {
		return nil
	}
	defer root.Close()
	// Verify the opened directory, including replacement during OpenRoot.
	inside, e := root.Stat(".")
	outside, err := os.Stat(b.Root)
	if e != nil || err != nil || !os.SameFile(inside, outside) || !b.valid() {
		return nil
	}
	out := &report{Name: filepath.Base(b.Root), Paths: []string{}, Files: map[string]string{}}
	// Enumerate filenames while reading only the fixed set of manifests.
	var wg sync.WaitGroup
	wg.Add(1)
	var incomplete bool
	go func() { defer wg.Done(); incomplete = manifests(root, out.Files) }()
	ok := out.index(ctx, root)
	wg.Wait()
	if !ok || ctx.Err() != nil {
		return nil
	}
	out.Partial = out.Partial || incomplete
	out.Elapsed = time.Since(start).Milliseconds()
	return out
}

// Breadth first so deep trees cannot crowd out top-level files.
func (out *report) index(ctx context.Context, root *os.Root) bool {
	queue := []string{""}
	type candidate struct {
		path string
		rank int
	}
	var list []candidate
	var ts, dotnet bool
	for len(queue) > 0 {
		if ctx.Err() != nil {
			return false
		}
		prefix := queue[0]
		queue = queue[1:]
		dir, err := root.Open(filepath.Clean(prefix))
		if err != nil {
			if prefix == "" {
				return false
			}
			out.Partial = true
			continue
		}
		entries, err := dir.ReadDir(maxEntries - out.Visited + 1)
		dir.Close()
		if err != nil && err != io.EOF {
			if prefix == "" {
				return false
			}
			out.Partial = true
		}
		for _, entry := range entries {
			if out.Visited >= maxEntries {
				out.Partial = true
				queue = nil
				break
			}
			out.Visited++
			name := entry.Name()
			path := prefix + name
			if len(path) > 200 || ignore.MatchString(name) || ghsync.LikelySecret.MatchString(name) || entry.Type()&os.ModeSymlink != 0 {
				continue
			}
			if entry.IsDir() {
				info, e := entry.Info()
				if e != nil || strings.Count(prefix, "/") >= 8 {
					out.Partial = true
					continue
				}
				if !linked(info) {
					queue = append(queue, path+"/")
				}
				continue
			}
			if !entry.Type().IsRegular() {
				continue
			}
			ext := strings.ToLower(filepath.Ext(path))
			switch {
			case path == "package-lock.json" || path == "pnpm-lock.yaml" || path == "yarn.lock":
				out.Paths = append(out.Paths, path)
			case !dotnet && (ext == ".csproj" || ext == ".sln"):
				dotnet = true
				out.Paths = append(out.Paths, path)
			case source.MatchString(path) && !strings.HasSuffix(path, ".min.js"):
				if !ts && (ext == ".ts" || ext == ".tsx") {
					ts = true
					out.Paths = append(out.Paths, path)
				}
				rank := strings.Count(path, "/") + 1
				if primary.MatchString(path) {
					rank = 0
				} else if secondary.MatchString(path) {
					rank = 3
				}
				list = append(list, candidate{path, rank})
			}
		}
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].rank != list[j].rank {
			return list[i].rank < list[j].rank
		}
		return list[i].path < list[j].path
	})
	for _, item := range list[:min(64, len(list))] {
		out.Paths = append(out.Paths, item.path)
	}
	return true
}

// Never open a file named by a client or follow links in hidden metadata.
func read(root *os.Root, name string) (string, bool) {
	if !filepath.IsLocal(name) {
		return "", false
	}
	for dir := filepath.Dir(name); dir != "."; dir = filepath.Dir(dir) {
		info, e := root.Lstat(dir)
		if os.IsNotExist(e) {
			return "", true
		}
		if e != nil || !info.IsDir() || linked(info) {
			return "", false
		}
	}
	info, e := root.Lstat(name)
	if os.IsNotExist(e) {
		return "", true
	}
	if e != nil || linked(info) || !info.Mode().IsRegular() || info.Size() > maxBytes {
		return "", false
	}
	f, e := root.Open(name)
	if e != nil {
		return "", false
	}
	defer f.Close()
	actual, e := f.Stat()
	if e != nil || !os.SameFile(info, actual) {
		return "", false
	}
	data, e := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if e != nil || len(data) > maxBytes {
		return "", false
	}
	return string(data), true
}
