package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"handoff.local/demo/internal/ghsync"
)

const doneLine = "<!-- handoff-done -->"
const progressTemplate = "## 已完成\n\n## 正在做\n\n## 已尝试与决策\n\n## 验证结果与阻塞\n\n## 下一步"

var staleRun = errors.New("任务、资料或交接批次已变化，请重新打开任务")

type checkpoint struct {
	Plan     string            `json:"plan,omitempty"`
	Prepared string            `json:"prepared,omitempty"`
	Early    string            `json:"early,omitempty"`
	Device   string            `json:"device,omitempty"`
	Seq      int               `json:"seq"`
	At       string            `json:"at"`
	Progress string            `json:"progress"`
	Draft    string            `json:"draft"`
	Changes  map[string]string `json:"changes"`
	Commit   string            `json:"commit,omitempty"`
}

func (t Task) githubRepo() string {
	if t.Execution == nil {
		return ""
	}
	return ghsync.Repository(t.Execution.Repo)
}

func (t Task) progressHeader() string {
	return strings.Replace(t.returnMarker(), "handoff-result", "handoff-progress", 1)
}
func (t Task) folder() string { return filepath.Join("handoffs", t.ID+"-"+t.FileRun) }
func (a *App) point(t Task) (checkpoint, error) {
	var c checkpoint
	if t.FileRun == "" {
		return c, nil
	}
	rows, e := a.db.query("SELECT payload FROM file_runs WHERE id=? AND task=?", t.FileRun, t.ID)
	if e != nil || len(rows) != 1 || json.Unmarshal(rows[0], &c) != nil {
		return c, errors.New("找不到交接记录")
	}
	return c, nil
}
func (c checkpoint) addTo(t Task, d *packet) {
	for i, f := range d.Files {
		if body, ok := c.Changes[f.Name]; ok && strings.HasPrefix(f.Name, "source/") {
			d.Files[i].Text = body
		}
	}
	text := c.Progress
	if text == "" {
		text = progressTemplate
	}
	d.add("PROGRESS.md", t.progressHeader()+"\n"+text+"\n")
	d.add("DRAFT.md", c.Draft)
	d.add(".handoff/checkpoint.txt", digest(t.progressHeader()+asJSON(c)))
}
func (a *App) issue(t Task, p Project, c checkpoint, imported bool) (Task, error) {
	c.Device = ""
	c.Plan, c.Prepared, c.Early = "", "", ""
	t.FileRun = token()[:20]
	t.AgentProgress = nil
	if _, e := a.db.query("INSERT INTO file_runs VALUES(?,?,0,?)", t.FileRun, t.ID, asJSON(c)); e != nil {
		return t, e
	}
	saved := false
	defer func() {
		if !saved {
			a.db.query("DELETE FROM file_runs WHERE id=?", t.FileRun)
		}
	}()
	d, e := a.assemblePacket(t, len(t.Versions), p, "zip", true)
	if e != nil {
		return t, e
	}
	root, e := os.OpenRoot(a.dir)
	if e != nil {
		return t, e
	}
	defer root.Close()
	if e = root.Mkdir("handoffs", 0700); e != nil && !os.IsExist(e) {
		return t, e
	}
	// Go must not discover packages from untrusted attachments during ./... tests.
	boundary, err := root.OpenFile(filepath.Join("handoffs", "go.mod"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err == nil {
		_, err = boundary.WriteString("module handoff.local/packets\n")
		closeErr := boundary.Close()
		if err != nil || closeErr != nil {
			return t, errors.New("建立交接目录失败")
		}
	} else if !os.IsExist(err) {
		return t, err
	}
	if e = root.Mkdir(t.folder(), 0700); e != nil {
		return t, e
	}
	folder, e := root.OpenRoot(t.folder())
	if e != nil {
		return t, e
	}
	defer folder.Close()
	for _, f := range d.Files {
		name := filepath.FromSlash(f.Name)
		if !filepath.IsLocal(name) {
			return t, errors.New("交接文件路径无效")
		}
		parent := ""
		for _, part := range strings.Split(filepath.Dir(name), string(filepath.Separator)) {
			if part == "." {
				continue
			}
			parent = filepath.Join(parent, part)
			if e = folder.Mkdir(parent, 0700); e != nil && !os.IsExist(e) {
				return t, e
			}
		}
		file, e := folder.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			return t, e
		}
		_, e = file.WriteString(f.Text)
		ce := file.Close()
		if e != nil || ce != nil {
			return t, errors.New("交接文件写入失败")
		}
	}
	t.record("handoff", t.Owner, "folder", len(t.Versions))
	writes := []statement{{"UPDATE file_runs SET active=0 WHERE task=?", []string{t.ID}},
		statement{"UPDATE file_runs SET active=1 WHERE id=?", []string{t.FileRun}},
		statement{"UPDATE tasks SET payload=? WHERE id=?", []string{asJSON(t), t.ID}}}
	if imported {
		writes = append(writes, workEntry(t, c))
	}
	e = a.db.batch(writes...)
	if e == nil {
		saved = true
		a.board.update(t)
	}
	return t, e
}
func asJSON(x any) string { b, _ := json.Marshal(x); return string(b) }
func handoffText(r io.Reader, limit int64) (string, error) {
	b, e := io.ReadAll(io.LimitReader(r, limit+1))
	if e != nil || int64(len(b)) > limit || !utf8.Valid(b) || bytes.ContainsRune(b, 0) || likelySecret.Match(b) {
		return "", errors.New("文件过大、编码无效或疑似含有凭证")
	}
	return strings.TrimPrefix(string(b), "\ufeff"), nil
}

type fileReader func(string, int64) (string, error)

// The caller holds a.mu. Collect changes after retrieval, as prepareAssignment
// may have released the lock while querying a provider.
func (a *App) refreshFolder(t Task, r Request) (Task, error) {
	next, err := a.prepareAssignment(t, t.Owner, r, false)
	if err != nil {
		return t, err
	}
	if next.FileRun == t.FileRun {
		return a.save(next)
	}
	if asJSON(t.Execution) != asJSON(next.Execution) {
		return t, errors.New("文件范围或执行配置已变化，请先备份草稿并结束文件交接，再刷新资料")
	}
	c, err := a.point(t)
	if err != nil {
		return t, err
	}
	c, err = a.scan(t, c)
	if err != nil {
		return t, err
	}
	latest, err := a.get(t.ID)
	if err != nil || latest.Status != "ready" {
		return t, staleRun
	}
	p, err := a.project(t.ProjectID)
	if err != nil {
		return t, err
	}
	return a.issue(next, p, c, false)
}

func openFolder(dir string, t Task) (fileReader, func(), error) {
	root, e := os.OpenRoot(dir)
	if e != nil {
		return nil, nil, e
	}
	folder, e := root.OpenRoot(t.folder())
	root.Close()
	if e != nil {
		return nil, nil, errors.New("交接目录不可用，可从已保存的检查点重新生成")
	}
	read := func(name string, n int64) (string, error) {
		f, e := folder.Open(filepath.FromSlash(name))
		if e != nil {
			return "", fmt.Errorf("未能读取 %s", name)
		}
		defer f.Close()
		info, e := f.Stat()
		if e != nil || !info.Mode().IsRegular() {
			return "", errors.New("仅支持普通文件")
		}
		return handoffText(f, n)
	}
	return read, func() { folder.Close() }, nil
}
func zipReader(data []byte) (fileReader, error) {
	z, e := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if e != nil || len(z.File) > 150 {
		return nil, errors.New("请上传解压后重新打包的任务 ZIP")
	}
	files := map[string]*zip.File{}
	for _, f := range z.File {
		if f.FileInfo().IsDir() {
			continue
		}
		if files[f.Name] != nil || !f.Mode().IsRegular() {
			return nil, errors.New("压缩包存在重复文件或链接")
		}
		files[f.Name] = f
	}
	return func(name string, n int64) (string, error) {
		f := files[name]
		if f == nil {
			return "", fmt.Errorf("压缩包缺少 %s，请直接打包交接目录内的内容", name)
		}
		stream, e := f.Open()
		if e != nil {
			return "", e
		}
		defer stream.Close()
		return handoffText(stream, n)
	}, nil
}
func readPoint(t Task, read fileReader) (checkpoint, error) {
	var c checkpoint
	progress, e := read("PROGRESS.md", 32<<10)
	if e != nil {
		return c, e
	}
	first, rest, ok := strings.Cut(strings.ReplaceAll(progress, "\r\n", "\n"), "\n")
	if !ok || first != t.progressHeader() {
		return c, staleRun
	}
	c.Progress = strings.TrimSpace(rest)
	if c.Progress == progressTemplate {
		c.Progress = ""
	}
	if c.Draft, e = read("DRAFT.md", 512<<10); e != nil {
		return c, e
	}
	size := 0
	if t.Execution != nil {
		for _, r := range t.Execution.Resources {
			if r.Hash == "" || r.Kind != "source" || !r.Write || !validResourcePath(r.Path) {
				continue
			}
			name := "source/" + r.Path
			body, e := read(name, 512<<10)
			if e != nil {
				return c, e
			}
			if digest(body) != r.Hash {
				size += len(body)
				if size > 4<<20 {
					return c, errors.New("改动总量超过 4 MiB")
				}
				if c.Changes == nil {
					c.Changes = map[string]string{}
				}
				c.Changes[name] = body
			}
		}
	}
	return c, nil
}
func (a *App) receiveFiles(t Task, c checkpoint, read fileReader) (checkpoint, error) {
	next, e := readPoint(t, read)
	if e != nil {
		return c, e
	}
	// A completion marker only stages the result for its owner's review.
	report, e := read("RESULT.md", (512<<10)+128)
	if e != nil {
		return c, e
	}
	report = strings.TrimRight(report, "\r\n")
	next.Plan = c.Plan
	if strings.HasSuffix(report, "\n"+doneLine) {
		if _, err := importResult(t, report); err != nil {
			return c, err
		}
		if c.Plan == "" || digest(report) == c.Early {
			next.Early = digest(report)
		} else {
			next.Prepared = report
		}
	}
	next.Seq = c.Seq
	next.Device = c.Device
	next.Commit = c.Commit
	next.At = c.At
	if asJSON(next) == asJSON(c) {
		return c, nil
	}
	next.Seq++
	next.At = time.Now().UTC().Format(time.RFC3339Nano)
	if e = a.db.batch(statement{"UPDATE file_runs SET payload=? WHERE id=? AND task=?", []string{asJSON(next), t.FileRun, t.ID}}, workEntry(t, next)); e != nil {
		return c, e
	}
	return next, nil
}
func (a *App) scan(t Task, c checkpoint) (checkpoint, error) {
	if c.Device != "" {
		return c, nil
	}
	read, closeDir, e := openFolder(a.dir, t)
	if e != nil {
		return c, e
	}
	defer closeDir()
	return a.receiveFiles(t, c, read)
}

// The approved plan is immutable for this batch. Only the owner-facing API
// can authorize execution and convert the exact preview into a review version.
func (a *App) reviewFiles(t Task, c checkpoint, q fileRequest) (map[string]any, error) {
	if !t.SyncRun {
		var err error
		c, err = a.scan(t, c)
		if err != nil {
			return nil, err
		}
	}
	if q.Seq != c.Seq {
		return nil, errors.New("交接内容已更新，请重新打开预览后确认")
	}
	switch q.Action {
	case "inspect-plan":
		if c.Plan != "" {
			return nil, staleRun
		}
		return map[string]any{"text": c.Draft}, nil
	case "confirm-plan":
		plan := strings.TrimSpace(q.Text)
		if strings.ContainsRune(plan, 0) || likelySecret.MatchString(plan) {
			return nil, errors.New("方案含无效字符或疑似凭证，请移除后再确认")
		}
		if c.Plan != "" || plan == "" || len(plan) > 64<<10 {
			return nil, errors.New("请核对方案状态，方案不能为空且不得超过 64 KiB")
		}
		c.Plan = plan
		t.record("plan-confirmed", t.Owner, "folder", len(t.Versions)+1)
		err := a.db.batch(statement{"UPDATE file_runs SET payload=? WHERE id=? AND task=?", []string{asJSON(c), t.FileRun, t.ID}},
			statement{"UPDATE tasks SET payload=? WHERE id=?", []string{asJSON(t), t.ID}})
		if err != nil {
			return nil, err
		}
		a.board.update(t)
		return map[string]any{"ok": true}, nil
	}
	report := c.Prepared
	if q.Text != "" {
		if t.SyncRun || report != "" || c.Early != "" {
			return nil, errors.New("请先核对当前批次的同步结果")
		}
		report = q.Text
	}
	if c.Plan == "" || report == "" {
		return nil, errors.New("请先确认方案，并等待 Agent 完成结果")
	}
	next, err := importResult(t, report)
	if err != nil {
		return nil, err
	}
	v := &next.Versions[len(next.Versions)-1]
	if q.Action == "inspect-result" {
		return map[string]any{"text": v.Body, "receipt": digest(report)}, nil
	}
	if q.Action != "confirm-submit" || q.Receipt != digest(report) {
		return nil, staleRun
	}
	next.SyncRun = false
	v.Summary = "文件交接 · 认领人确认送审"
	next.record("submitted", t.Owner, "folder", len(next.Versions))
	attachProgress(next, c)
	if _, err = a.save(next); err != nil {
		return nil, err
	}
	return map[string]any{"ok": true}, nil
}
func attachProgress(t Task, c checkpoint) {
	if c.Plan != "" {
		t.Versions[len(t.Versions)-1].Memory["执行方案"] = []Source{{"PLAN-" + t.FileRun, "项目", "认领人确认的执行方案", c.Plan}}
	}
	if c.Progress != "" {
		t.Versions[len(t.Versions)-1].Memory["接续记录"] = []Source{{"PROGRESS-" + t.FileRun, "项目", "最近保存的交接进度", c.Progress}}
	}
}
func (a *App) watchHandoffs() {
	for range time.Tick(4 * time.Second) {
		rows, _ := a.db.query("SELECT task FROM file_runs WHERE active=1")
		for _, id := range rows {
			a.pollFolder(string(id))
		}
	}
}
func (a *App) pollFolder(id string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	t, e := a.get(id)
	if e != nil || a.busy[id] {
		return
	}
	if t.SyncRun || t.Status != "ready" || t.Remote || t.FileRun == "" || !a.accessible(t.ProjectID, t.Owner) {
		a.db.query("UPDATE file_runs SET active=0 WHERE task=?", id)
		return
	}
	if c, e := a.point(t); e == nil {
		a.scan(t, c)
	}
}

// Keep draft and source contents only in the resume checkpoint. The log is a
// compact, owner-only journal across rotations and review cycles.
func workEntry(t Task, c checkpoint) statement {
	device := "本机"
	if t.FileRun == "" {
		device = "Agent API"
	} else if t.SyncRun {
		device = "接续设备"
	}
	entry := map[string]any{"at": c.At, "seq": c.Seq, "run": t.FileRun, "version": len(t.Versions) + 1, "progress": c.Progress, "draft": len(c.Draft), "changes": len(c.Changes), "device": device}
	return statement{"INSERT INTO work_log(task,payload) VALUES(?,?)", []string{t.ID, asJSON(entry)}}
}

type fileRequest struct {
	Text, Receipt               string
	Device                      string
	Files                       map[string]string
	ID, Run, Action, KitUpdated string
	Version, Seq                int
	Archive                     []byte
	Commit                      string
}

func staleProfile(t Task, cfg executionProfile) bool {
	if t.Execution == nil {
		return cfg.Version != 0
	}
	return cfg.Version != t.Execution.Version
}

// Re-issue only still authorized copies on the same content baseline.
func (a *App) recoverScope(t Task, c checkpoint) (Task, checkpoint, error) {
	next, e := a.prepareAssignment(t, t.Owner, Request{Action: "refresh-kit", Actor: t.Owner, member: t.Owner}, false)
	if e != nil {
		return t, c, e
	}
	keep := map[string]string{}
	if t.Execution != nil && next.Execution != nil {
		for _, r := range next.Execution.Resources {
			if r.Kind != "source" || !r.Write || r.Hash == "" {
				continue
			}
			for _, prior := range t.Execution.Resources {
				if r.Path == prior.Path && prior.Write && prior.Hash == r.Hash {
					if body, ok := c.Changes["source/"+r.Path]; ok {
						keep["source/"+r.Path] = body
					}
				}
			}
		}
	}
	c.Changes = keep
	c.Commit = ""
	if len(keep) == 0 {
		c.Changes = nil
	}
	return next, c, nil
}

func (a *App) fileHandoffAPI(w http.ResponseWriter, r *http.Request, u string) {
	var q fileRequest
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 12<<20)).Decode(&q) != nil {
		jsonOut(w, 400, map[string]string{"error": "请检查请求格式和归档大小"})
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	t, e := a.get(q.ID)
	p, pe := a.project(t.ProjectID)
	if e != nil || pe != nil || !p.allows(u) || u != t.Owner || t.Remote || t.DispatchID == t.ID && len(t.Versions) == 0 {
		jsonOut(w, 403, map[string]string{"error": "仅本机任务负责人可交接"})
		return
	}
	fail := func(err error) { jsonOut(w, 409, map[string]string{"error": err.Error()}) }
	if q.Action == "history" {
		rows, err := a.db.query("SELECT payload FROM work_log WHERE task=? ORDER BY id DESC LIMIT 100", t.ID)
		if err != nil {
			fail(err)
			return
		}
		out := make([]json.RawMessage, 0, len(rows))
		for _, row := range rows {
			out = append(out, json.RawMessage(row))
		}
		jsonOut(w, 200, out)
		return
	}
	if a.busy[t.ID] || t.Status != "ready" || q.Run != t.FileRun || q.Version != len(t.Versions) || q.KitUpdated != t.KitUpdated {
		fail(staleRun)
		return
	}
	c, e := a.point(t)
	if e != nil {
		fail(e)
		return
	}
	if t.FileRun == "" && q.Action != "create" || t.FileRun != "" && q.Action == "create" {
		fail(staleRun)
		return
	}
	warning, code := "", ""
	cfg, err := a.execution(p)
	if err != nil {
		fail(err)
		return
	}
	stale := staleProfile(t, cfg)
	if q.Commit != "" && ((q.Action != "rotate" && q.Action != "pair") || stale || t.githubRepo() == "" || !ghsync.ValidCommit(q.Commit)) {
		fail(errors.New("请核对 GitHub 仓库、交接提交号及任务资料版本"))
		return
	}
	if stale && (t.SyncRun || c.Device != "") && q.Action == "recover" && q.Seq == c.Seq {
		t, c, e = a.recoverScope(t, c)
		if e != nil {
			fail(e)
			return
		}
	}
	if stale && t.SyncRun && q.Action == "status" {
		warning = "执行范围已更新，设备同步已暂停。收回时保留草稿和进度，只恢复仍获授权且基线未变化的文件。"
	}
	switch q.Action {
	case "inspect-plan", "confirm-plan", "inspect-result", "confirm-submit":
		if stale {
			fail(errors.New("执行范围已更新，请刷新交接依据"))
			return
		}
		reply, err := a.reviewFiles(t, c, q)
		if err != nil {
			fail(err)
			return
		}
		jsonOut(w, 200, reply)
		return
	}
	if t.SyncRun && q.Action != "status" && q.Action != "recover" {
		fail(errors.New("请先收回本机"))
		return
	}
	switch q.Action {
	case "mount", "publish-device", "check-device":
		if stale {
			fail(errors.New("任务资料已变更，请备份草稿后重建目录"))
			return
		}
		reply, err := a.deviceFiles(t, p, c, q)
		if err != nil {
			fail(err)
			return
		}
		jsonOut(w, 200, reply)
		return
	case "stop":
		if q.Seq != c.Seq {
			fail(staleRun)
			return
		}
		t.FileRun = ""
		t.KitRevision++
		t.KitUpdated = time.Now().UTC().Format(time.RFC3339Nano)
		t.record("closed", u, "folder", len(t.Versions))
		if _, e = a.save(t); e != nil {
			fail(e)
			return
		}
		jsonOut(w, 200, map[string]string{"run": ""})
		return
	case "create", "rotate", "restore", "recover", "pair":
		if q.Action == "pair" && a.links.address == "" {
			fail(errors.New("未配置内网同步地址"))
			return
		}
		if q.Seq != c.Seq {
			fail(staleRun)
			return
		}
		if q.Action == "rotate" || q.Action == "restore" || q.Action == "pair" {
			c, e = a.scan(t, c)
			if e == nil {
				latest, err := a.get(t.ID)
				if err != nil || latest.Status != "ready" {
					e = staleRun
				}
			}
		}
		if q.Action == "restore" && e == nil {
			var read fileReader
			if read, e = zipReader(q.Archive); e == nil {
				stamp, err := read(".handoff/checkpoint.txt", 128)
				if err != nil || stamp != digest(t.progressHeader()+asJSON(c)) {
					fail(errors.New("本机进度或交接批次已变化，不能覆盖，请核对两份草稿"))
					return
				}
				var uploaded checkpoint
				uploaded, e = readPoint(t, read)
				uploaded.Commit = c.Commit
				uploaded.Seq = c.Seq + 1
				uploaded.At = time.Now().UTC().Format(time.RFC3339Nano)
				c = uploaded
			}
		}
		if e == nil {
			if q.Action == "rotate" || q.Action == "pair" {
				c.Commit = q.Commit
			}
			t.SyncRun = q.Action == "pair"
			t, e = a.issue(t, p, c, q.Action == "restore")
			if e == nil {
				c, e = a.point(t)
				delete(a.links.sessions, t.ID)
				if t.SyncRun {
					code = a.links.invite(t)
				}
			}
		}
	case "status", "save":
		if !t.SyncRun {
			c, e = a.scan(t, c)
		}
		if q.Action == "status" && e != nil {
			warning = e.Error()
			e = nil
		}
	default:
		e = errors.New("未知交接操作")
	}
	if e != nil {
		fail(e)
		return
	}
	path, e := filepath.Abs(filepath.Join(a.dir, t.folder(), "TASK.md"))
	if e != nil {
		fail(e)
		return
	}
	info := map[string]any{"path": path, "run": t.FileRun, "warning": warning, "seq": c.Seq, "at": c.At, "progress": c.Progress, "changes": len(c.Changes), "draft": len(c.Draft), "canSync": a.links.address != ""}
	info["plan"] = c.Plan
	info["prepared"] = c.Prepared != ""
	info["early"] = c.Early != ""
	if c.Device != "" {
		info["device"] = true
		info["path"] = ""
		if stale {
			info["warning"] = "任务资料已变更，请备份草稿后重建目录"
		}
	}
	if r.TLS != nil {
		info["cluster"] = true
	}
	if !stale && t.githubRepo() != "" {
		info["github"] = t.githubRepo()
		info["commit"] = c.Commit
	}
	if t.SyncRun {
		info["path"] = ""
		info["remote"] = true
		info["connection"] = a.links.state(t.ID)
		if code != "" {
			info["address"] = a.links.address
			info["pin"] = a.links.pin
			info["code"] = code
		}
	}
	jsonOut(w, 200, info)
}
