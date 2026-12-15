package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

func poolID(p *planPool) string {
	if p == nil {
		return ""
	}
	return p.ID
}
func (a *App) planPool(id string) (*planPool, error) {
	rows, err := a.db.query("SELECT payload FROM project_plans WHERE project=?", id)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	var pool planPool
	if err = json.Unmarshal(rows[0], &pool); err != nil {
		return nil, err
	}
	return &pool, nil
}

// Save the pool and the versioned project fields in the same transaction.
// Already published work keeps its identity and history across re-planning.
func (a *App) acceptPlan(user string, p Project, q planningRequest) (planPool, error) {
	d := q.Draft
	pool := planPool{ID: token()[:32], Revision: p.Revision + 1, Engine: q.Engine, Requirements: d.Requirements, Risks: d.Risks, Jobs: d.Jobs, IDs: map[string]string{}}
	for _, j := range pool.Jobs {
		pool.IDs[j.Key] = digest(pool.ID + "/" + j.Key)[:32]
	}
	p.Goal, p.Memory, p.Architecture = d.Goal, d.Memory, d.Architecture
	p.Now, p.Next, p.Later = d.Now, d.Next, d.Later
	write := statement{"INSERT INTO project_plans(project,payload) VALUES(?,?) ON CONFLICT(project) DO UPDATE SET payload=excluded.payload", []string{p.ID, asJSON(pool)}}
	_, err := a.saveProjectLocked(user, p, "主 Agent 规划 · "+q.Engine, "", write)
	return pool, err
}

func (a *App) publishPlanned(user string, p Project, pool *planPool, q planningRequest) ([]string, error) {
	if pool == nil || q.Pool != pool.ID || pool.Revision != p.Revision {
		return nil, errors.New("任务池与规划版本不一致，请先复核规划")
	}
	if len(q.Keys) == 0 || len(q.Keys) > len(pool.Jobs) {
		return nil, errors.New("请选择要发布的任务")
	}
	guard := "plan-publish:" + p.ID
	if a.busy[guard] {
		return nil, errors.New("任务正在发布，请稍后查看")
	}
	a.busy[guard] = true
	defer delete(a.busy, guard)
	c, err := a.execution(p)
	if err != nil {
		return nil, err
	}
	byKey := map[string]plannedJob{}
	for _, j := range pool.Jobs {
		byKey[j.Key] = j
	}
	var tasks []Task
	var ids []string
	for _, key := range q.Keys {
		j, ok := byKey[key]
		if !ok {
			return nil, errors.New("任务编号不存在或重复")
		}
		delete(byKey, key)
		id := pool.IDs[key]
		ids = append(ids, id)
		if existing, e := a.get(id); e == nil {
			if existing.ProjectID != p.ID || existing.PlanPool != pool.ID {
				return nil, errors.New("任务关联异常")
			}
			continue
		}
		var dependencies []string
		for _, dep := range j.Needs {
			t, e := a.get(pool.IDs[dep])
			if e != nil || t.ProjectID != p.ID || t.PlanPool != pool.ID || t.Status != "delivered" || t.WorkMode == developMode && t.MergedAt == "" {
				return nil, fmt.Errorf("%s 需要先完成并验收 %s，代码变更还需合入", key, dep)
			}
			dependencies = append(dependencies, t.ID)
		}
		// Recommendations never switch the executor or grant write access.
		t := Task{ID: id, PlanPool: pool.ID, Prerequisites: dependencies, ProjectID: p.ID, Creator: user, Phase: j.Phase, Title: j.Title, Criteria: j.Criteria, Lane: j.Lane, Agent: "external", Status: "open", Roadmap: []string{digest(j.Title)[:24]}, Versions: []Draft{}, Feedback: []string{}}
		t.Criteria += fmt.Sprintf("\n\n建议分工 · %s / %s　预计工作量 · %s", j.Role, j.Agent, j.Effort)
		r := Request{Action: "create", Actor: user, member: user, ExecutionVersion: c.Version, ResourceKeys: []string{}}
		if err := a.prepareExecution(&t, p, r); err != nil {
			return nil, err
		}
		r.record(&t, "published", "planning", 0)
		tasks = append(tasks, t)
	}
	if len(tasks) == 0 {
		return ids, nil
	}
	if a.solo {
		for i, t := range tasks {
			t.Recipient = user
			t, err = a.prepareAssignment(t, user, Request{Action: "create", Actor: user, member: user, ExecutionVersion: c.Version, ResourceKeys: []string{}}, true)
			if err != nil {
				return nil, err
			}
			tasks[i] = t
		}
	}
	// Assignment may unlock the application while consulting a memory provider.
	latest, e := a.project(p.ID)
	if e != nil || latest.Revision != pool.Revision || a.manager(latest) != user {
		return nil, errors.New("规划已变化，未发布任务")
	}
	config, e := a.execution(latest)
	if e != nil || config.Version != c.Version {
		return nil, errors.New("项目配置已变化，请重新核对后发布")
	}
	if err := a.writeGroup(tasks, true); err != nil {
		return nil, errors.New("任务池写入失败，本批次未发布")
	}
	return ids, nil
}

// The offline starter uses explicit templates, never impersonates a model.
func localPlan(p Project, base, instructions string) blueprint {
	first := func(v, fallback string) string {
		if strings.TrimSpace(v) != "" {
			return v
		}
		return fallback
	}
	goal := first(p.Goal, first(instructions, p.Name+" · 完成首个可验证的用户流程"))
	focus := briefText(goal, 48)
	jobs := []plannedJob{{"T1", "now", "document", "明确首版范围与验收样例", "围绕「" + focus + "」列出使用者、核心操作、输入输出、失败示例与不在首版的功能。逐项确认成功条件。", "external", "产品负责人", "半天", []string{}}}
	var needs []string
	for i, s := range rulePlan(goal + " " + instructions) {
		k := fmt.Sprintf("T%d", i+2)
		role, agent := "技术负责人", "external"
		if s.Lane == "frontend" {
			role, agent = "前端开发", "claude"
		}
		if s.Lane == "backend" {
			role, agent = "后端开发", "codex"
		}
		jobs = append(jobs, plannedJob{k, "now", s.Lane, s.Title, s.Criteria, agent, role, "1 至 2 天", []string{"T1"}})
		needs = append(needs, k)
	}
	jobs = append(jobs, plannedJob{fmt.Sprintf("T%d", len(jobs)+1), "next", "document", "复核端到端交付", "逐项复现首版验收样例，记录结果、缺陷和剩余风险，附可复核的操作步骤。", "external", "测试负责人", "半天", needs})
	now, next := p.Now, p.Next
	for _, j := range jobs {
		field := &now
		if j.Phase == "next" {
			field = &next
		}
		if !strings.Contains(*field, j.Title) {
			*field = strings.TrimSpace(*field + "\n- " + j.Title)
		}
	}
	return blueprint{base, goal, "优先验证「" + focus + "」。待澄清目标用户、权限边界与可接受的失败方式。\n" + instructions,
		first(p.Architecture, "交互层负责输入和反馈，业务层集中校验规则，存储层保存结果。先约定请求、响应和错误格式，再按验收样例联调。"),
		first(p.Memory, "所有交付附复现步骤和验证结果，变更范围或接口前由负责人确认。"), now, next, first(p.Later, "- 依据首版反馈评估扩展需求、可靠性和维护成本"), "本地模板的分工与工期未经团队确认。发布前核对资源、技术边界与验收样例。", jobs}
}
