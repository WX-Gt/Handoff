package main

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func workArchive(report string, w *workResult) (string, error) {
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	put := func(name, value string) error {
		out, err := z.Create(name)
		if err == nil {
			_, err = out.Write([]byte(value))
		}
		return err
	}
	var entries []string
	for _, c := range w.Changes {
		entries = append(entries, "- "+c.Path)
		if err := put("source/"+c.Path, c.After); err != nil {
			return "", err
		}
	}
	report += "\n\n## 验证记录\n\n- " + strings.Join(w.Checks, "\n- ") + "\n\n## 变更文件\n\n" + strings.Join(entries, "\n") + "\n"
	if err := put("REPORT.md", report); err != nil {
		return "", err
	}
	if err := z.Close(); err != nil {
		return "", err
	}
	return buf.String(), nil
}

// Serialize merges across local workspaces, check all inputs before the first
// replacement and retain originals until the SQLite decision has been saved.
func (a *App) mergeWork(t Task, r Request) (Task, error) {
	if r.member == "" || r.member != t.reviewer() || t.Status != "delivered" || t.MergedAt != "" || r.Version == 0 || r.Version != len(t.Versions) || t.WorkMode != developMode {
		return t, errors.New("只有验收人可将已验收且未合入的最新开发版本写入项目")
	}
	w := t.Versions[r.Version-1].Work
	if w == nil || len(w.Changes) == 0 || r.Baseline != w.Baseline {
		return t, errors.New("请重新核对合入版本")
	}
	g, err := a.workspaceAccess(t)
	if err != nil {
		return t, err
	}
	lock := filepath.Join(g.Root, ".handoff-merge.lock")
	h, err := os.OpenFile(lock, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return t, errors.New("目录无法加锁，可能有其他任务正在合入")
	}
	h.Close()
	defer os.Remove(lock)
	// Git may take seconds. Other tasks can keep progressing while the local
	// directory lock and task reservation prevent a concurrent merge.
	a.busy[t.ID] = true
	a.mu.Unlock()
	head, gitErr := workspaceHead(g.Root)
	a.mu.Lock()
	delete(a.busy, t.ID)
	if gitErr != nil || head != w.Head {
		return t, errors.New("Git 基线已变化，请重新核对项目")
	}
	if _, err = a.workspaceAccess(t); err != nil {
		return t, err
	}
	files, hash, err := inventory(g, t.WorkMode)
	if err != nil || hash != w.Baseline {
		return t, errors.New("项目文件已变化，未写入任何文件。请下载交付物人工比对或重新执行")
	}
	type stage struct {
		file                fileChange
		target, tmp, backup string
		installed           bool
	}
	var pending []*stage
	defer func() {
		for _, s := range pending {
			os.Remove(s.tmp)
		}
	}()
	for _, c := range w.Changes {
		allowed := false
		for _, f := range files {
			if f.Write && f.Path == c.Path && f.Text == c.Before && f.Missing == c.Created {
				allowed = true
			}
		}
		if !allowed {
			return t, errors.New("文件授权已变化")
		}
		target := filepath.Join(g.Root, c.Path)
		tmp, err := os.CreateTemp(filepath.Dir(target), ".handoff-write-*")
		if err != nil {
			return t, err
		}
		s := &stage{file: c, target: target, tmp: tmp.Name()}
		pending = append(pending, s)
		_, err = tmp.WriteString(c.After)
		if err == nil {
			err = tmp.Sync()
		}
		if e := tmp.Close(); err == nil {
			err = e
		}
		if err != nil {
			return t, err
		}
	}
	rollback := func(reason error) (Task, error) {
		for i := len(pending) - 1; i >= 0; i-- {
			s := pending[i]
			if s.installed {
				data, e := os.ReadFile(s.target)
				if e != nil || string(data) != s.file.After || os.Remove(s.target) != nil {
					reason = fmt.Errorf("%w，请人工核对 %s 和备份 %s", reason, s.file.Path, s.backup)
					continue
				}
			}
			if s.backup != "" {
				if e := os.Link(s.backup, s.target); e != nil {
					reason = fmt.Errorf("%w，请从 %s 恢复", reason, s.backup)
				} else {
					os.Remove(s.backup)
				}
			}
		}
		return t, reason
	}
	for _, s := range pending {
		if !s.file.Created {
			s.backup = s.tmp + ".original"
			if err = os.Rename(s.target, s.backup); err != nil {
				s.backup = ""
				return rollback(err)
			}
			data, e := os.ReadFile(s.backup)
			if e != nil || string(data) != s.file.Before {
				return rollback(errors.New("合入过程中基线改变，已停止"))
			}
		}
		// An exclusive link cannot overwrite a concurrently created file.
		if err = os.Link(s.tmp, s.target); err != nil {
			return rollback(errors.New("无法安全写入，请确认文件无冲突且磁盘支持硬链接"))
		}
		s.installed = true
	}
	t.MergedAt = time.Now().UTC().Format(time.RFC3339Nano)
	r.record(&t, "merged", "workspace", r.Version)
	if _, err = a.save(t); err != nil {
		return rollback(err)
	}
	for _, s := range pending {
		if s.backup != "" {
			os.Remove(s.backup)
		}
	}
	return t, nil
}
