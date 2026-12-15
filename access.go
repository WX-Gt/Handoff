package main

import (
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
)

func (p Project) allows(user string) bool {
	return !p.Private || user != "" && (p.Creator == user || slices.Contains(p.Members, user))
}

func (a *App) accessible(id, user string) bool {
	p, err := a.project(id)
	return err == nil && p.allows(user)
}

func (a *App) projectsFor(user string) ([]Project, error) {
	rows, err := a.db.query("SELECT payload FROM projects ORDER BY rowid")
	if err != nil {
		return nil, err
	}
	out := make([]Project, 0, len(rows))
	counts, err := a.db.query("SELECT project||':'||field||':'||COUNT(*) FROM project_changes WHERE state='pending' GROUP BY project,field")
	if err != nil {
		return nil, err
	}
	pending := map[string]map[string]int{}
	for _, row := range counts {
		id, rest, _ := strings.Cut(string(row), ":")
		field, raw, _ := strings.Cut(rest, ":")
		if pending[id] == nil {
			pending[id] = map[string]int{}
		}
		pending[id][field], err = strconv.Atoi(raw)
		if err != nil {
			return nil, err
		}
	}
	for _, row := range rows {
		var p Project
		if err := json.Unmarshal(row, &p); err != nil {
			return nil, err
		}
		if p.allows(user) {
			p.Manager = a.manager(p)
			c, e := a.execution(p)
			if e != nil {
				return nil, e
			}
			p.Execution = &c
			p.Pending = pending[p.ID]
			out = append(out, p)
		}
	}
	return out, nil
}

// Called with a.mu held. Membership and grants change under the same lock.
func (a *App) validateAccess(p *Project, prev Project) error {
	if p.Private && p.ID == defaultProject {
		return errors.New("默认项目始终为工作区共享项目")
	}
	if prev.Private && !p.Private {
		return errors.New("私有项目不支持直接改为共享")
	}
	if !p.Private {
		p.Members = nil
		return nil
	}
	var members []string
	for _, name := range p.Members {
		name = strings.TrimSpace(name)
		if name == "" || name == p.Creator || slices.Contains(members, name) {
			continue
		}
		if len(members) >= 100 {
			return errors.New("最多添加 100 个成员")
		}
		rows, err := a.db.query("SELECT name FROM users WHERE name=?", name)
		if err != nil || len(rows) != 1 {
			return errors.New("请核对已注册的成员姓名：" + name)
		}
		members = append(members, name)
	}
	slices.Sort(members)
	p.Members = members
	if prev.ID == "" || (prev.Private && slices.Equal(prev.Members, members)) {
		return nil
	}
	tasks, err := a.matchingTasks(func(row taskSummary) bool { return row.ProjectID == p.ID && row.Status != "delivered" })
	if err != nil {
		return err
	}
	for _, x := range tasks {
		if (x.Owner != "" && !p.allows(x.Owner)) || (x.Recipient != "" && !p.allows(x.Recipient)) {
			return errors.New("请保留未交付任务的负责人和接收人：" + x.Title)
		}
	}
	// Invalidate previously issued capabilities before narrowing the audience.
	if prev.Private && slices.ContainsFunc(prev.Members, func(s string) bool { return !p.allows(s) }) || !prev.Private {
		ids, err := a.db.query("SELECT task FROM agent_tokens WHERE expires>unixepoch()")
		if err != nil {
			return err
		}
		for _, id := range ids {
			x, err := a.get(string(id))
			if err != nil {
				return err
			}
			if x.ProjectID == p.ID {
				if _, err = a.db.query("DELETE FROM agent_tokens WHERE task=?", x.ID); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// An independent task can change projects only before execution. Rebuild
// the kit under the destination project, preserving the original on failure.
func (a *App) moveTask(t Task, r Request) (Task, error) {
	if t.PlanPool != "" {
		return t, errors.New("规划任务已关联依赖，不能移动到其他项目")
	}
	if t.FileRun != "" {
		return t, errors.New("请先结束文件交接，再移动任务")
	}
	source, err := a.project(t.ProjectID)
	if err != nil || source.Private && source.Creator != r.Actor {
		return t, errors.New("私有项目仅创建人可以移出任务")
	}
	if r.Actor == "" || t.Creator != r.Actor || (t.Owner != "" && t.Owner != r.Actor) {
		return t, errors.New("仅发布人可移动未被其他人认领的任务")
	}
	if r.ProjectID == "" || r.ProjectID == t.ProjectID || (r.Phase != "now" && r.Phase != "next" && r.Phase != "later") {
		return t, errors.New("请选择其他项目和有效阶段")
	}
	if t.Parent != "" || len(t.Versions) > 0 || t.Proposal != nil || len(t.Receipts) > 0 || t.QueuedAt != "" || (t.Status != "open" && t.Status != "ready") {
		return t, errors.New("只能移动尚无候选、执行记录或分工建议的独立任务")
	}
	children, err := a.matchingTasks(func(row taskSummary) bool { return row.Parent == t.ID })
	if err != nil || len(children) > 0 {
		return t, errors.New("已有子任务，不能单独移动")
	}
	dest, err := a.project(r.ProjectID)
	if err != nil || !dest.allows(r.Actor) {
		return t, errors.New("目标项目不可用")
	}
	if t.Recipient != "" && !dest.allows(t.Recipient) {
		return t, errors.New("接收人不在目标项目内")
	}
	if a.hasGrant(t.ID) {
		return t, errors.New("移动前请先撤销任务的 Agent 凭证")
	}
	t.ProjectID = dest.ID
	t.Roadmap = nil
	t.Execution = nil
	r.ResourceKeys = nil
	if err := a.prepareExecution(&t, dest, r); err != nil {
		return t, err
	}
	t.Phase = r.Phase
	if t.Owner != "" {
		return a.assignTask(t, t.Owner, r)
	}
	return a.save(t)
}

func (a *App) hasGrant(id string) bool {
	rows, err := a.db.query("SELECT task FROM agent_tokens WHERE task=? AND expires>unixepoch()", id)
	return err != nil || len(rows) > 0
}
