package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"handoff.local/demo/internal/ghsync"
)

type packetFile struct {
	Name string `json:"name"`
	Text string `json:"text"`
}
type packet struct {
	Files    []packetFile `json:"files"`
	Warnings []string     `json:"warnings"`
	Stamp    string       `json:"stamp"`
}

func (d *packet) add(name, body string) { d.Files = append(d.Files, packetFile{name, body}) }
func (d *packet) warn(msg string)       { d.Warnings = append(d.Warnings, msg) }

func (a *App) assemblePacket(t Task, n int, p Project, mode string, full bool) (packet, error) {
	d := packet{Warnings: []string{}}
	var github string
	current, err := a.execution(p)
	if err != nil {
		return d, err
	}
	c := t.Execution
	if c == nil {
		if mode == "zip" && current.Version > 0 {
			return d, errors.New("早期任务未记录附件选择，请先刷新交接依据")
		}
		fallback, _ := current.selectFor(t, nil)
		c = &fallback
		d.warn("早期任务未记录执行配置，以下补充当前项目配置。")
	}
	if c.Version != current.Version {
		if mode == "zip" {
			return d, errors.New("项目配置已更新，需由任务负责人刷新交接依据后再制作离线包")
		}
		d.warn("使用任务保存的执行配置，项目已更新，请核对后再执行。")
	}
	if t.Status != "ready" || n != len(t.Versions) {
		d.warn("当前状态或历史版本仅供查阅，不能直接回交。")
	}
	var header strings.Builder
	fmt.Fprintf(&header, "\n项目名称：%s · 执行配置 v%d\n", p.Name, c.Version)
	switch mode {
	case "local":
		header.WriteString("\n## 本机执行交接\n\n")
		if c.Root == "" {
			d.warn("缺少本机工作目录，请向负责人确认源码位置。")
		} else {
			fmt.Fprintf(&header, "工作目录：`%s`\n\n", c.Root)
		}
		header.WriteString("先检查目录、基线和授权。仅在确认可用的工作区执行，命令需逐条核对。需要在线接入 Handoff 时，由任务负责人在「智能体访问凭证」中另行提供任务地址和一小时令牌。\n")
		header.WriteString("\n在线读取（可选） · 在已配置 HANDOFF_TASK_URL 和 HANDOFF_TASK_TOKEN 的可信终端中，使用 Handoff 客户端运行 `node handoff-agent.mjs context`。授权仅适用于该任务，不包含系统登录或仓库权限。离线回交不需要此令牌。\n")
	case "remote":
		header.WriteString("\n## 跨设备交接\n\n在接收设备准备独立工作区，使用已授权的仓库和指定基线。文件相对于项目根目录，回环地址指接收设备自身。禁止将个人凭证写入仓库或回交材料。\n")
		if c.Repo == "" {
			d.warn("缺少仓库地址，请另行提供源码或选择离线包。")
		}
		if c.Branch == "" || c.Base == "" {
			d.warn("未完整指定分支与基线，请核对代码版本。")
		}
	case "zip": // TASK.md links to the separate evidence files.
	default:
		return d, errors.New("请选择本机、跨设备或离线交接")
	}
	if c.Test == "" {
		d.warn("项目尚未提供测试命令，请确认验收方法。")
	}
	if c.Login == "" {
		d.warn("尚未填写登录方式。需要登录时请先索取单独授权。")
	}
	if t.Account != "" {
		fmt.Fprintf(&header, "\n原执行账号别名：%s（仅供参考，不授予登录权限）\n", t.Account)
	}
	// Current kit is authoritative for ready tasks. Older results retain their own evidence.
	hasEnv := false
	var project, memory strings.Builder
	for _, s := range t.Kit {
		if strings.HasPrefix(s.ID, "EXECUTION-") {
			hasEnv = true
			continue
		}
		out := &memory
		if strings.HasPrefix(s.ID, "PROJECT-"+p.ID+"-v") {
			out = &project
		}
		fmt.Fprintf(out, "\n## %s · %s\n\n%s\n", s.Name, s.ID, s.Body)
	}
	if !hasEnv {
		header.WriteString("\n## 项目执行配置\n" + c.source().Body)
	}
	if n != len(t.Versions) {
		header.WriteString("\n目录与账号来自任务当前记录，历史依据请以对应版本快照为准。\n")
	}
	if mode == "zip" {
		var attached int
		for _, r := range c.Resources {
			if r.Kind == "access" {
				continue
			}
			if r.Hash == "" {
				d.warn("仅提供路径，未附文件 · " + r.Path)
				continue
			}
			if !validResourcePath(r.Path) {
				return d, errors.New("非法附件路径")
			}
			dir := "source/"
			if r.Kind == "reference" {
				dir = "references/"
			}
			rows, e := a.db.query("SELECT body FROM execution_files WHERE project=? AND hash=?", p.ID, r.Hash)
			if e != nil || len(rows) != 1 || digest(string(rows[0])) != r.Hash {
				return d, errors.New("附件已变更，请刷新后重试")
			}
			d.add(dir+r.Path, string(rows[0]))
			attached++
		}
		if attached == 0 {
			d.warn("本包只有交接文档。可由项目负责人在「项目配置」附上源码和参考资料。")
		}
		env, perms := c.sections(true)
		if project.Len() == 0 {
			project.WriteString("本任务未记录规划快照，请向负责人确认。")
		}
		if memory.Len() == 0 {
			memory.WriteString("未提供额外记忆，项目约定见 project.md。")
		}
		d.add(".handoff/project.md", "# "+p.Name+" · 任务规划快照\n"+project.String())
		d.add(".handoff/memory.md", "# 任务记忆\n"+memory.String())
		d.add(".handoff/environment.md", "# 执行环境\n"+env)
		d.add(".handoff/permissions.md", "# 授权与操作范围\n"+perms)
		if n > 0 {
			d.add(".handoff/previous.md", "# 修订记录\n\n"+strings.Join(t.Feedback, "\n\n")+"\n\n# 上一版\n\n"+t.Versions[n-1].Body)
		}
		d.add("RESULT.md", t.returnMarker()+"\n")
		if t.FileRun != "" {
			point, err := a.point(t)
			if err != nil {
				return d, err
			}
			point.addTo(t, &d)
			if repo := t.githubRepo(); repo != "" && ghsync.ValidCommit(point.Commit) {
				github = fmt.Sprintf("\n## GitHub 代码接续\n\n本批次使用交接提交 `%s`。请负责人在接手设备核对仓库和权限，进入客户端所在目录运行以下命令（Windows PowerShell，其他系统换用对应客户端）。\n\n```powershell\n.\\handoff-sync.exe -restore %s -commit %s\n```\n\n按客户端输出定位工作目录。仓库访问须单独授权，仍以任务文件范围为准。请先比对 source/ 副本，代码改动需另行提交，不会随任务自动回传。\n", point.Commit, repo, point.Commit)
			}
		}
	}
	for _, msg := range d.Warnings {
		fmt.Fprintf(&header, "\n> 注意：%s\n", msg)
	}
	var text string
	if t.Status == "ready" && n == len(t.Versions) && (!full || mode == "zip") {
		text = briefTask(t, p, *c, mode, d.Warnings)
	} else {
		text = renderHandoff(t, n, header.String())
	}
	d.Files = append([]packetFile{{"TASK.md", text + github}}, d.Files...)
	if mode != "local" && c.Root != "" {
		for i := range d.Files {
			f := &d.Files[i]
			if !strings.Contains(f.Name, "/") || strings.HasPrefix(f.Name, ".handoff/") {
				f.Text = strings.ReplaceAll(f.Text, c.Root, "[项目根目录]")
				f.Text = strings.ReplaceAll(f.Text, strings.ReplaceAll(c.Root, `\`, "/"), "[项目根目录]")
			}
		}
	}
	data, _ := json.Marshal(d.Files)
	d.Stamp = digest(string(data))
	return d, nil
}

func (a *App) servePackage(w http.ResponseWriter, r *http.Request, t Task, n int, user string) {
	q := r.URL.Query()
	mode := q.Get("mode")
	if mode == "" {
		mode = "local"
	}
	p, err := a.project(t.ProjectID)
	if err != nil || !p.allows(user) {
		http.NotFound(w, r)
		return
	}
	if mode == "zip" {
		if user != t.Owner && user != a.manager(p) {
			http.Error(w, "仅任务或项目负责人可打包附件", 403)
			return
		}
		if t.Status != "ready" || n != len(t.Versions) {
			http.Error(w, "仅可为待执行任务的最新版本制作离线包", 409)
			return
		}
	}
	d, err := a.assemblePacket(t, n, p, mode, q.Get("full") == "1")
	if err != nil {
		http.Error(w, err.Error(), 409)
		return
	}
	if q.Get("preview") == "1" {
		jsonOut(w, 200, d)
		return
	}
	if stamp := q.Get("stamp"); stamp != "" && stamp != d.Stamp || mode == "zip" && stamp == "" {
		http.Error(w, "请重新预览当前交接包后下载", 409)
		return
	}
	suffix := "-任务交接"
	if mode == "remote" {
		suffix = "-跨设备交接"
	}
	if mode == "zip" {
		suffix = "-离线交接"
	}
	if n > 0 {
		suffix += "-v" + strconv.Itoa(n)
	}
	if mode != "zip" {
		markdownDownload(w, t.Title, suffix, "handoff-v"+strconv.Itoa(n))
		fmt.Fprint(w, d.Files[0].Text)
		return
	}
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for _, f := range d.Files {
		out, e := z.Create(f.Name)
		if e == nil {
			_, e = out.Write([]byte(f.Text))
		}
		if e != nil {
			http.Error(w, "离线包生成失败", 500)
			return
		}
	}
	if z.Close() != nil {
		http.Error(w, "离线包生成失败", 500)
		return
	}
	attachmentName(w, t.Title, suffix, "handoff-offline-v"+strconv.Itoa(n), ".zip")
	w.Header().Set("Content-Type", "application/zip")
	w.Write(buf.Bytes())
}
