package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Progress is visible in the task. A resumable draft is only returned to the
// task-scoped agent and never copied into board snapshots or work_log.
type agentProgress struct {
	Seq      int    `json:"seq"`
	At       string `json:"at"`
	Text     string `json:"text"`
	HasDraft bool   `json:"hasDraft"`
}

type agentWrite struct {
	Action, Key, Text, Summary, Tests string
	Base, KitRevision, Seq            *int
	Draft                             *string
}
type AgentReceipt struct {
	Hash    string
	Version int
	Seq     int `json:"seq,omitempty"`
}

func (t Task) agentSeq() int {
	if t.AgentProgress == nil {
		return 0
	}
	return t.AgentProgress.Seq
}
func (a *App) agentPoint(t Task) (checkpoint, error) {
	var c checkpoint
	p := t.AgentProgress
	if p == nil {
		return c, nil
	}
	c.Seq, c.At, c.Progress = p.Seq, p.At, p.Text
	if p.HasDraft {
		rows, e := a.db.query("SELECT draft FROM agent_drafts WHERE task=? AND base=? AND kit=?", t.ID, fmt.Sprint(len(t.Versions)), fmt.Sprint(t.KitRevision))
		if e != nil || len(rows) != 1 {
			return c, errors.New("草稿不可用")
		}
		c.Draft = string(rows[0])
	}
	return c, nil
}

func (q agentWrite) signature() string {
	// Preserve retries from clients that predate the additional fields.
	if (q.Action == "proposal" || q.Action == "document-draft") && q.Summary == "" && q.Tests == "" && q.Draft == nil && q.Seq == nil && q.KitRevision == nil {
		return digest(fmt.Sprintf("%s:%d:%s", q.Action, *q.Base, q.Text))
	}
	raw, _ := json.Marshal(q)
	return digest(string(raw))
}

func (q agentWrite) validate(token string) error {
	if q.Base == nil || *q.Base < 0 || len(strings.TrimSpace(q.Key)) < 8 || len(q.Key) > 128 || strings.TrimSpace(q.Text) == "" {
		return errors.New("需要非负 base、8 至 128 字节的 key 和非空 text")
	}
	if q.Draft != nil && q.Action != "checkpoint" {
		return errors.New("仅 checkpoint 接收 draft")
	}
	if q.Action != "submit" && (q.Tests != "" || q.Summary != "") {
		return errors.New("仅 submit 接收 summary 和 tests")
	}
	limit := 512 << 10
	switch q.Action {
	case "progress", "checkpoint":
		limit = 32 << 10
	case "proposal", "document-draft":
		limit = 128 << 10
	}
	if len(q.Text) > limit || len(q.Summary) > 2048 || len(q.Tests) > 64<<10 || q.Draft != nil && len(*q.Draft) > 512<<10 {
		return errors.New("正文、进度、草稿、摘要或验证记录过长")
	}
	fields := []string{q.Key, q.Text, q.Summary, q.Tests}
	if q.Draft != nil {
		fields = append(fields, *q.Draft)
	}
	for _, value := range fields {
		if strings.ContainsRune(value, 0) || strings.Contains(value, token) || likelySecret.MatchString(value) {
			return errors.New("请移除凭据、疑似密钥或二进制内容")
		}
	}
	return nil
}

// Caller holds a.mu. Persist progress, private draft, journal and receipt in
// one transaction before notifying any browser of a board revision.
func (a *App) writeAgent(t Task, q agentWrite, token string) (int, any) {
	switch q.Action {
	case "proposal", "document-draft", "progress", "checkpoint", "submit":
	default:
		return agentFailure(403, "外部 Agent 不能派单或验收")
	}
	if err := q.validate(token); err != nil {
		return agentFailure(400, err.Error())
	}
	sig := q.signature()
	if old, ok := t.Receipts[q.Key]; ok {
		if old.Hash != sig {
			return agentFailure(409, "同一个 key 对应不同内容")
		}
		return 200, map[string]any{"version": old.Version, "duplicate": true, "seq": old.Seq, "status": t.Status}
	}
	if *q.Base != len(t.Versions) || t.Status != "ready" || q.KitRevision != nil && *q.KitRevision != t.KitRevision || q.Seq != nil && *q.Seq != t.agentSeq() {
		return agentFailure(409, "请重新读取任务状态、资料版本和检查点序号")
	}
	if q.Action != "proposal" && (t.FileRun != "" || t.SyncRun || t.WorkMode != "") {
		return agentFailure(409, "任务正在使用文件交接或隔离工作区，请通过原通道回交")
	}
	if q.Action == "document-draft" && t.Lane != "document" {
		return agentFailure(409, "此入口仅接收研发评估文档")
	}
	update := q.Action == "progress" || q.Action == "checkpoint"
	// Progress traffic must not exhaust the delivery receipt allowance.
	logCount := 0
	for _, receipt := range t.Receipts {
		if receipt.Seq > 0 {
			logCount++
		}
	}
	if update && logCount >= 1024 || !update && len(t.Receipts)-logCount >= 128 {
		return agentFailure(409, "该任务的记录数量达到上限")
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	receipt := AgentReceipt{Hash: sig}
	var writes []statement
	switch q.Action {
	case "proposal":
		t.Proposal = &Proposal{q.Text, *q.Base, now, q.Key}
	case "progress", "checkpoint":
		c, e := a.agentPoint(t)
		if e != nil {
			return agentFailure(500, "读取检查点失败")
		}
		c.Seq++
		c.At, c.Progress = now, q.Text
		if q.Draft != nil {
			c.Draft = *q.Draft
			writes = append(writes, statement{"INSERT OR REPLACE INTO agent_drafts(task,base,kit,draft) VALUES(?,?,?,?)", []string{t.ID, fmt.Sprint(*q.Base), fmt.Sprint(t.KitRevision), c.Draft}})
		}
		receipt.Seq = c.Seq
		t.AgentProgress = &agentProgress{c.Seq, c.At, c.Progress, c.Draft != ""}
		writes = append(writes, workEntry(t, c))
	case "submit", "document-draft":
		if t.Lane != "document" && fencedSource(q.Text) {
			return agentFailure(400, "代码任务请直接提交源文件正文，去掉 Markdown 围栏")
		}
		v := Draft{Summary: q.Summary, Tests: q.Tests, Body: q.Text, Mode: "agent-api", At: now, Memory: map[string][]Source{"任务授权快照": t.Kit}, Provider: t.KitProvider}
		if v.Summary == "" {
			v.Summary = "外部 Agent 提交"
		}
		if q.Action == "document-draft" {
			v.Mode = "external-main"
		}
		if p := t.AgentProgress; p != nil {
			v.Memory["接续记录"] = []Source{{"PROGRESS-" + t.ID, "项目", "Agent 最近进度", p.Text}}
		}
		t.Versions = append(t.Versions, v)
		t.Status = "review"
		t.AgentProgress = nil
		t.record("imported", "外部 Agent", "agent-api", len(t.Versions))
		writes = append(writes, statement{"DELETE FROM agent_drafts WHERE task=?", []string{t.ID}})
	}
	if t.Receipts == nil {
		t.Receipts = map[string]AgentReceipt{}
	}
	receipt.Version = len(t.Versions)
	t.Receipts[q.Key] = receipt
	writes = append(writes, statement{"UPDATE tasks SET payload=? WHERE id=?", []string{asJSON(t), t.ID}})
	if err := a.db.batch(writes...); err != nil {
		return agentFailure(500, "任务更新未保存")
	}
	a.board.update(t)
	return 200, map[string]any{"version": receipt.Version, "status": t.Status, "seq": receipt.Seq}
}
