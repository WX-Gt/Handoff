package main

import (
	"errors"
	"strings"
)

// Caller holds a.mu and has checked task owner, version, kit, batch and scope.
// A mounted batch has a single writer. The coordinator's old folder becomes
// inactive until the owner explicitly creates a different batch.
func (a *App) deviceFiles(t Task, p Project, c checkpoint, q fileRequest) (map[string]any, error) {
	if len(q.Device) != 64 || c.Device != "" && c.Device != digest(q.Device) {
		return nil, errors.New("本批次已在另一台设备接续，请先备份并收回交接")
	}
	if q.Action == "mount" {
		if c.Device == "" {
			var err error
			c, err = a.scan(t, c)
			if err != nil {
				return nil, err
			}
			latest, e := a.get(t.ID)
			if e != nil || latest.Status != "ready" || latest.FileRun != t.FileRun {
				return nil, staleRun
			}
		}
		packet, err := a.assemblePacket(t, len(t.Versions), p, "zip", true)
		if err != nil {
			return nil, err
		}
		files := map[string]string{}
		for _, f := range packet.Files {
			files[f.Name] = f.Text
		}
		if c.Device == "" {
			read, closeDir, e := openFolder(a.dir, t)
			if e != nil {
				return nil, e
			}
			report, e := read("RESULT.md", (512<<10)+128)
			closeDir()
			if e != nil {
				return nil, e
			}
			if strings.TrimSpace(report) != t.returnMarker() {
				return nil, errors.New("原目录的 RESULT.md 有未完成内容，请先备份或通过原通道回交")
			}
			c.Device = digest(q.Device)
			if e := a.db.batch(statement{"UPDATE file_runs SET payload=?,active=0 WHERE id=? AND task=?", []string{asJSON(c), t.FileRun, t.ID}}); e != nil {
				return nil, e
			}
		}
		return map[string]any{"files": files, "writable": syncNames(t), "seq": c.Seq}, nil
	}
	if c.Device == "" {
		return nil, staleRun
	}
	if q.Action == "check-device" {
		return map[string]any{"seq": c.Seq}, nil
	}
	if q.Seq != c.Seq || len(q.Files) != len(syncNames(t)) {
		return nil, staleRun
	}
	for _, name := range syncNames(t) {
		if _, ok := q.Files[name]; !ok {
			return nil, staleRun
		}
	}
	next, err := a.receiveFiles(t, c, func(name string, limit int64) (string, error) {
		return handoffText(strings.NewReader(q.Files[name]), limit)
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{"seq": next.Seq, "done": strings.HasSuffix(strings.TrimRight(q.Files["RESULT.md"], "\r\n"), "\n"+doneLine)}, nil
}
