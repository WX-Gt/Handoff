package main

import (
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Keep storage paths stable. filename* carries the actual UTF-8 download name.
func markdownDownload(w http.ResponseWriter, title, suffix, fallback string) {
	attachmentName(w, title, suffix, fallback, ".md")
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
}

func attachmentName(w http.ResponseWriter, title, suffix, fallback, ext string) {
	title = strings.Map(func(r rune) rune {
		switch {
		case unicode.IsControl(r) || unicode.In(r, unicode.Bidi_Control):
			return ' '
		case strings.ContainsRune("\\/:*?\"<>|", r):
			return '-'
		}
		return r
	}, title)
	parts := []rune(strings.Join(strings.Fields(title), " "))
	title = strings.Trim(string(parts[:min(len(parts), 80)]), " .-")
	if title == "" {
		title = "Handoff"
	}
	if !filepath.IsLocal(title + suffix + ext) {
		title = "Handoff-" + title
	}
	// Leave the version and extension intact even on 255-byte file systems.
	for len(title+suffix+ext) > 255 {
		_, size := utf8.DecodeLastRuneInString(title)
		title = title[:len(title)-size]
	}
	name := strings.ReplaceAll(url.QueryEscape(title+suffix+ext), "+", "%20")
	w.Header().Set("Content-Disposition", "attachment; filename=\""+fallback+ext+"\"; filename*=UTF-8''"+name)
}

func deliveryDownload(w http.ResponseWriter, t Task) {
	if filepath.Ext(t.File) == ".zip" {
		version := "-v" + strconv.Itoa(len(t.Versions))
		attachmentName(w, t.Title, "-开发交付"+version, "delivery"+version, ".zip")
		w.Header().Set("Content-Type", "application/zip")
		return
	}
	if filepath.Ext(t.File) == ".md" {
		version := "-v" + strconv.Itoa(len(t.Versions))
		markdownDownload(w, t.Title, "-交付物"+version, "delivery"+version)
	} else {
		w.Header().Set("Content-Disposition", "attachment; filename="+filepath.Base(t.File))
	}
}

func (a *App) exportHandoff(w http.ResponseWriter, r *http.Request, user string) {
	t, err := a.get(strings.TrimPrefix(r.URL.Path, "/handoff/"))
	if err != nil || !a.accessible(t.ProjectID, user) {
		http.NotFound(w, r)
		return
	}
	n := len(t.Versions)
	if value := r.URL.Query().Get("version"); value != "" {
		n, err = strconv.Atoi(value)
		if err != nil || n < 0 || n > len(t.Versions) || (n == 0 && len(t.Versions) > 0) {
			http.Error(w, "版本不存在", http.StatusBadRequest)
			return
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	a.servePackage(w, r, t, n, user)
}

func handoffMarkdown(t Task, n int) string {
	return renderHandoff(t, n, "")
}
func renderHandoff(t Task, n int, detail string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# 任务交接 · %s\n\n任务 ID：%s\n\n任务类型：%s · 预设 Agent：%s\n\n当前任务状态：%s · 结果版本：%d\n", t.Title, t.ID, promptSpecs[t.Lane].Label, agentSpecs[t.agentID()].Executor, t.Status, n)
	fmt.Fprintf(&b, "\n项目 ID：%s\n", projectID(t.ProjectID))
	b.WriteString(detail)
	if t.Owner != "" {
		fmt.Fprintf(&b, "\n负责人：%s\n", t.Owner)
	}
	if t.Parent != "" {
		fmt.Fprintf(&b, "\n父任务 ID：%s\n", t.Parent)
	}
	fmt.Fprintf(&b, "\n## 验收标准\n\n%s\n", t.Criteria)
	if p := t.PromptPlan; p != nil {
		fmt.Fprintf(&b, "\n## 发布人的要求 · %s\n\n%s\n\n%s\n", p.Scene, p.Instructions, p.Constraints)
	}
	var version *Draft
	if n > 0 {
		version = &t.Versions[n-1]
	}
	sources := func(entries []Source) {
		if len(entries) == 0 {
			b.WriteString("暂无已记录条目。\n")
			return
		}
		for _, s := range entries {
			fmt.Fprintf(&b, "\n### %s · %s\n\n来源编号：%s\n\n%s\n", s.Role, s.Name, s.ID, s.Body)
		}
	}
	if version != nil && version.Memory != nil {
		if version.Mode == "offline" {
			b.WriteString("\n## 本版导入时的交接依据\n\n仅记录当时提供的资料，外部 Agent 的实际引用请查阅交付物。\n")
		} else {
			b.WriteString("\n## 本版执行时的记忆快照\n")
		}
		roles := make([]string, 0, len(version.Memory))
		for role := range version.Memory {
			roles = append(roles, role)
		}
		sort.Strings(roles)
		for _, role := range roles {
			sources(version.Memory[role])
		}
	} else {
		b.WriteString("\n## 任务级交接依据\n\n")
		if version != nil {
			b.WriteString("本版没有独立的执行快照。以下为任务记录的资料。\n")
		}
		sources(t.Kit)
	}
	if t.Status == "ready" && n == len(t.Versions) && version != nil && version.Memory != nil {
		b.WriteString("\n## 下一版请使用以下当前交接依据\n")
		sources(t.Kit)
	}
	if len(t.Feedback) > 0 {
		b.WriteString("\n## 截至导出时的修订意见\n")
		for i, f := range t.Feedback {
			fmt.Fprintf(&b, "\n%d. %s\n", i+1, f)
		}
	}
	b.WriteString("\n## 交付结果\n\n")
	if version == nil {
		b.WriteString("尚无候选版本。\n")
	} else {
		status := "候选版本"
		if n == len(t.Versions) && t.Status == "delivered" {
			status = "已验收"
		}
		fmt.Fprintf(&b, "第 %d 版 · %s · %s · %s\n\n%s\n\n", n, status, version.Mode, version.At, version.Summary)
		if t.Lane == "document" {
			b.WriteString(version.Body)
		} else {
			fence := "```"
			for strings.Contains(version.Body, fence) {
				fence += "`"
			}
			lang := "tsx"
			if t.Lane == "backend" {
				lang = "go"
			}
			fmt.Fprintf(&b, "%s%s\n%s\n%s", fence, lang, version.Body, fence)
		}
	}
	b.WriteString("\n\n## 后续执行与回交\n\n接手时核对任务 ID、版本和验收标准。若缺少源码或其他附件，请向负责人列明所需材料。回交时附上任务 ID、基线版本、产物正文或文件、逐项验收结果、引用的依据编号和待确认问题。\n")
	if t.Status == "ready" && n == len(t.Versions) {
		format := promptSpecs[t.Lane].Offline
		if t.agentID() == "external" && t.PromptPlan != nil && t.PromptPlan.Template != "" {
			format = t.PromptPlan.Template
		}
		fmt.Fprintf(&b, "\n## 回交文件格式\n\n请新建 UTF-8 编码的 result.md，将以下标记原样放在文件第一行，去掉外层代码围栏。%s 文件总大小不超过 512 KiB。\n\n~~~text\n%s\n~~~\n", format, t.returnMarker())
	}
	return b.String()
}
