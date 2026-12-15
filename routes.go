package main

import (
	_ "embed"
	"encoding/json"
	"strings"
)

//go:embed agent-specs.json
var agentJSON []byte

type agentSpec struct {
	Executor string
	Account  string
	Args     []string
}

var agentSpecs = func() map[string]agentSpec {
	var specs map[string]agentSpec
	if err := json.Unmarshal(agentJSON, &specs); err != nil {
		panic(err)
	}
	return specs
}()

func (t Task) agentID() string {
	if t.Agent != "" {
		return t.Agent
	}
	// Older tasks only recorded the local account at claim time.
	if t.Account == "claude-local" {
		return "claude"
	}
	if t.Account == "codex-local" {
		return "codex"
	}
	return promptSpecs[t.Lane].DefaultAgent
}

func (t Task) usesLocalCLI() bool {
	id := t.agentID()
	return id == "codex" || id == "claude"
}

func (t Task) role() string {
	switch t.Lane {
	case "document":
		return "研发"
	case "backend":
		return "后端"
	default:
		return "前端"
	}
}

func (d Draft) localCandidate() bool {
	if d.Work != nil {
		return true
	}
	switch d.Mode {
	case "claude-code", "claude-backend", "claude-document", "codex", "codex-document", "codex-frontend":
		return true
	}
	return false
}

func claimKit(t Task, creatorReview bool) (string, []Source, string, error) {
	role, account := t.role(), agentSpecs[t.agentID()].Account
	p, n, e := selectedProvider()
	if e != nil {
		return "", nil, "", e
	}
	m, e := p.Search(t, role)
	if e != nil {
		return "", nil, "", e
	}
	policy := "认领人负责最终验收；不同成员共享任务池，但发布人不能替认领人批准。"
	if creatorReview {
		policy = "认领人负责执行，任务发布人负责验收和退回。Agent 只能提交候选版本。"
	}
	if t.Remote {
		policy = "成员在自己的设备上执行，目标发布人审核并单独确认合入。"
	}
	m = append(m, Source{"TEAM-01", role, "项目决策 · 验收权限", policy})
	if projectID(t.ProjectID) == defaultProject && strings.Contains(t.Title+t.Criteria, "统计") {
		m = append(m, Source{"BOARD-02", role, "接口约定 · 看板统计", "统计字段 counts，按原始 status 计数；不能把 review 计入 delivered。"})
	}
	return account, m, n, nil
}
