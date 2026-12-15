package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"strings"
	"time"
)

type MemoryProvider interface {
	Search(Task, string) ([]Source, error)
}
type localMemory struct{}

func (localMemory) Search(t Task, role string) ([]Source, error) {
	out := []Source{}
	// These order-export examples belong only to the original demo project.
	if projectID(t.ProjectID) != defaultProject {
		return out, nil
	}
	q := t.Title + t.Criteria + strings.Join(t.Feedback, " ")
	tags := map[string][]string{"P1": {"订单", "导出"}, "E1": {"异步", "导出", "任务编号"}, "E2": {"下载", "权限", "离职", "撤权"}}
	for _, s := range sources {
		if s.Role != role {
			continue
		}
		for _, tag := range tags[s.ID] {
			if strings.Contains(q, tag) {
				out = append(out, s)
				break
			}
		}
	}
	return out, nil
}

type mem0Memory struct{}

func (mem0Memory) Search(t Task, role string) ([]Source, error) {
	var out []Source
	if os.Getenv("MEM0_API_KEY") == "" || os.Getenv("HANDOFF_MEMORY_SCOPE") == "" {
		return nil, errors.New("Mem0 需要 MEM0_API_KEY 和 HANDOFF_MEMORY_SCOPE")
	}
	e := bridge(map[string]any{"op": "search", "projectId": t.ProjectID, "role": role, "query": role + "负责的工作：" + t.Title + "；验收：" + t.Criteria + "；反馈：" + strings.Join(t.Feedback, "；")}, &out)
	return out, e
}
func bridge(q map[string]any, v any) error {
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	b, _ := json.Marshal(q)
	cmd := exec.CommandContext(ctx, "node", "bridge.mjs")
	cmd.Stdin = bytes.NewReader(b)
	out, e := cmd.Output()
	if e != nil {
		return errors.New("适配器执行失败：" + q["op"].(string) + "；请检查 SDK、运行时和凭据配置")
	}
	return json.Unmarshal(out, v)
}
func selectedProvider() (MemoryProvider, string, error) {
	switch os.Getenv("HANDOFF_MEMORY") {
	case "", "local":
		return localMemory{}, "local", nil
	case "mem0":
		return mem0Memory{}, "mem0", nil
	}
	return nil, "", errors.New("未知记忆提供方")
}
