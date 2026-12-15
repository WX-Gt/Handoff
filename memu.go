package main

import (
	"encoding/json"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"
)

// One private process per workbench. Only locally approved lessons go into its index.
// Never use returned text to populate a kit: revisions and scopes are rechecked in Go.
type memuBridge struct {
	mu    sync.Mutex
	cmd   *exec.Cmd
	in    io.WriteCloser
	out   *json.Decoder
	retry time.Time
}

func (b *memuBridge) close() {
	if b.cmd != nil {
		b.in.Close()
		b.cmd.Process.Kill()
		b.cmd.Wait()
		b.cmd = nil
	}
}
func (a *App) memuScores(t Task) map[string]float64 {
	if os.Getenv("HANDOFF_MEMU") == "off" || likelySecret.MatchString(recallQuery(t)) {
		return nil
	}
	python := os.Getenv("HANDOFF_MEMU_PYTHON")
	if python == "" {
		python = filepath.Join(".tools", "memU", ".venv", "Scripts", "python.exe")
	}
	if _, err := os.Stat(python); err != nil {
		return nil
	}
	rows, err := a.lessons(t)
	if err != nil || len(rows) == 0 {
		return nil
	}
	var files []map[string]string
	for _, l := range rows {
		files = append(files, map[string]string{"track": "memory", "name": l.name(), "description": l.Title + " " + l.Tags, "content": l.Text})
	}
	q := map[string]any{"project": projectID(t.ProjectID), "lane": t.Lane, "files": files, "query": recallQuery(t)}
	b := &a.memu
	if !b.mu.TryLock() {
		return nil
	}
	defer b.mu.Unlock()
	if time.Now().Before(b.retry) {
		return nil
	}
	if b.cmd == nil {
		cmd := exec.Command(python, "-I", "memu_bridge.py", a.dir)
		in, e := cmd.StdinPipe()
		if e != nil {
			return nil
		}
		out, e := cmd.StdoutPipe()
		if e != nil {
			in.Close()
			return nil
		}
		if cmd.Start() != nil {
			in.Close()
			out.Close()
			return nil
		}
		b.cmd = cmd
		b.in = in
		b.out = json.NewDecoder(out)
	}
	type reply struct {
		Scores map[string]float64
		Error  string
	}
	result := make(chan reply, 1)
	in, out := b.in, b.out
	go func() {
		var res reply
		if json.NewEncoder(in).Encode(q) == nil && out.Decode(&res) == nil {
			result <- res
			return
		}
		result <- reply{}
	}()
	select {
	case res := <-result:
		if res.Scores != nil && res.Error == "" {
			return res.Scores
		}
	case <-time.After(6 * time.Second):
	}
	b.close()
	b.retry = time.Now().Add(time.Minute)
	log.Print("memU 未响应或索引失败，已回退到本地匹配，1 分钟后允许重试")
	return nil
}
