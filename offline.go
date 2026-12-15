package main

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

func resultHeader(id string, base int) string {
	return fmt.Sprintf("<!-- handoff-result v1 task=%s base=%d -->", id, base)
}

func (t Task) returnMarker() string {
	if t.FileRun != "" {
		return fmt.Sprintf("<!-- handoff-result v1 task=%s base=%d kit=%d run=%s -->", t.ID, len(t.Versions), t.KitRevision, t.FileRun)
	}
	if t.KitRevision == 0 {
		return resultHeader(t.ID, len(t.Versions))
	}
	return fmt.Sprintf("<!-- handoff-result v1 task=%s base=%d kit=%d -->", t.ID, len(t.Versions), t.KitRevision)
}
func importResult(t Task, report string) (Task, error) {
	if cleaned := strings.TrimRight(report, "\r\n"); strings.HasSuffix(cleaned, "\n"+doneLine) {
		report = strings.TrimSuffix(cleaned, doneLine)
	}
	if len(report) > 512<<10 {
		return t, errors.New("回交内容不能超过 512 KB")
	}
	header, body, ok := strings.Cut(strings.TrimPrefix(report, "\ufeff"), "\n")
	if !ok || strings.TrimSpace(header) != t.returnMarker() {
		return t, errors.New("任务编号、基线版本或交接依据不匹配，请使用最新交接包中的回交标记")
	}
	if t.Status != "ready" {
		return t, errors.New("只有已认领且等待执行的任务可以导入结果")
	}
	if strings.TrimSpace(body) == "" {
		return t, errors.New("请在回交标记下一行填写交付正文")
	}
	if t.Lane != "document" && fencedSource(body) {
		return t, errors.New("代码任务请直接填写源文件内容，去掉 Markdown 代码围栏")
	}
	t.Versions = append(t.Versions, Draft{Mode: "offline", Memory: map[string][]Source{"离线交接": t.Kit}, Provider: t.KitProvider, Summary: "离线回交 · 负责人导入", Body: body, At: time.Now().UTC().Format(time.RFC3339Nano)})
	t.AgentProgress = nil
	t.Status = "review"
	return t, nil
}

func fencedSource(body string) bool {
	body = strings.TrimSpace(body)
	return strings.HasPrefix(body, "```") || strings.HasPrefix(body, "~~~")
}
