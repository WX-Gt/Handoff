package main

import (
	"context"
	"encoding/json"
	"handoff.local/demo/internal/wire"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUniversalFlow(t *testing.T) {
	a := offlineApp(t)
	for _, agent := range []string{"", "auto"} {
		x := mustAct(t, a, Request{Action: "create", Agent: agent, Lane: "frontend", Title: "页面", Criteria: "验证授权"})
		x = mustAct(t, a, Request{Action: "claim", ID: x.ID})
		if x.Agent != "external" || x.Account != "" {
			t.Fatalf("unexpected CLI binding %s", x.Account)
		}
		if _, e := a.teamAction("owner", Request{Action: "queue", ID: x.ID}); e == nil {
			t.Fatal("automatic CLI")
		}
	}
}
func TestFilePlan(t *testing.T) {
	a := offlineApp(t)
	p, _ := a.project("default")
	plan, e := a.planGoal(context.Background(), "owner", p, dispatchRequest{Goal: "完善页面和接口"})
	var q dispatchRequest
	if e != nil || json.Unmarshal([]byte(asJSON(plan)), &q) != nil || len(q.Steps) < 2 {
		t.Fatal(e, plan)
	}
	for _, s := range q.Steps {
		if s.Agent != "external" || s.Mode != "" {
			t.Fatal(s)
		}
	}
}
func TestRecallPrecision(t *testing.T) {
	a := offlineApp(t)
	for i, l := range []lesson{
		{Task: "a", Title: "表格", Tags: "go", Text: "表格布局"},
		{Task: "b", Title: "网关", Tags: "回调", Text: "核验签名"},
		{Task: "c", Title: "支付回调", Tags: "回调", Text: "核验签名"},
		{Task: "d", Title: "登录", Text: "身份授权"},
		{Task: "e", Title: "支付", Tags: "支付", Text: "对账记录", Lane: "frontend"},
	} {
		if _, err := a.db.query("INSERT INTO lessons VALUES(?,?,?)", l.Task, "default", asJSON(l)); err != nil {
			t.Fatal(i, err)
		}
	}
	result, e := a.relatedExperience(Task{Title: "Django 支付回调", Lane: "backend"}, Project{}, nil)
	if e != nil || len(result) != 1 || !strings.Contains(result[0].ID, "exp-c-") {
		t.Fatal(result, e)
	}
	result, _ = a.relatedExperience(Task{Title: "Go 编译", Lane: "backend"}, Project{}, nil)
	if len(result) != 1 || !strings.Contains(result[0].ID, "exp-a-") {
		t.Fatal(result)
	}
}
func TestWorkLog(t *testing.T) {
	a, req := accessFixture(t)
	x := claimed(t, a, "document", "")
	post := func(act string, seq int) string {
		out := req("owner", "/api/file-handoff", asJSON(fileRequest{ID: x.ID, Run: x.FileRun, KitUpdated: x.KitUpdated, Action: act, Seq: seq}), 200)
		x, _ = a.get(x.ID)
		return out
	}
	post("create", 0)
	write := func(name, value string) {
		if err := os.WriteFile(filepath.Join(a.dir, x.folder(), name), []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
		a.pollFolder(x.ID)
	}
	write("DRAFT.md", "不要记录草稿原文")
	c, _ := a.point(x)
	if c.Seq != 1 {
		t.Fatal("lost draft-only change", c)
	}
	write("PROGRESS.md", x.progressHeader()+"\n第一步")
	post("rotate", 2)
	write("PROGRESS.md", x.progressHeader()+"\n第二步")
	req("owner", "/api/file-handoff", asJSON(fileRequest{ID: x.ID, Run: x.FileRun, KitUpdated: x.KitUpdated, Action: "confirm-plan", Seq: 3, Text: "验证流程"}), 200)
	write("RESULT.md", x.returnMarker()+"\n已完成\n"+doneLine)
	q := fileRequest{ID: x.ID, Run: x.FileRun, KitUpdated: x.KitUpdated, Action: "inspect-result", Seq: 4}
	var preview map[string]string
	json.Unmarshal([]byte(req("owner", "/api/file-handoff", asJSON(q), 200)), &preview)
	q.Action, q.Receipt = "confirm-submit", preview["receipt"]
	req("owner", "/api/file-handoff", asJSON(q), 200)
	x, _ = a.get(x.ID)
	if x.Status != "review" {
		t.Fatal(x.Status)
	}
	var entries []struct {
		Progress string
		Seq      int
	}
	data := post("history", 0)
	if json.Unmarshal([]byte(data), &entries) != nil || len(entries) != 4 || entries[0].Progress != "第二步" || entries[1].Progress != "第二步" || entries[2].Progress != "第一步" || strings.Contains(data, "不要记录草稿原文") {
		t.Fatal(data)
	}
	req("bob", "/api/file-handoff", asJSON(fileRequest{ID: x.ID, Action: "history"}), 403)
}

func TestDefaultAPIRejectsCLI(t *testing.T) {
	t.Setenv("HANDOFF_LEGACY_CLI", "")
	_, req := accessFixture(t)
	req("owner", "/api/action", asJSON(Request{Action: "create", Lane: "document", Title: "测试", Criteria: "测试", Agent: "codex"}), 409)
	req("owner", "/api/agent-check", "{}", 404)
	req("owner", "/api/architecture-draft", "{}", 404)
}
func TestRecallCases(t *testing.T) {
	t.Setenv("HANDOFF_MEMU", "offline")
	a := offlineApp(t)
	defer a.memu.close()
	rows := []lesson{
		{Task: "a", Tags: "支付回调", Title: "支付网关", Text: "验签后检查幂等键"},
		{Task: "b", Tags: "导出", Title: "撤权校验", Text: "下载前复查权限"},
		{Task: "c", Tags: "Go", Title: "Go 构建", Text: "固定工具链"},
		{Task: "d", Tags: "OAuth", Title: "登录授权", Text: "回调地址必须一致"},
		{Task: "e", Tags: "错误处理", Title: "错误处理", Text: "展示可重试提示"},
		{Task: "f", Tags: "退款", Title: "退款审核", Text: "检查审批单", Lane: "frontend"},
		{Task: "g", Tags: "orders.go", Title: "订单模块", Text: "独立接口"},
	}
	for _, l := range rows {
		if _, err := a.db.query("INSERT INTO lessons VALUES(?,?,?)", l.Task, "default", asJSON(l)); err != nil {
			t.Fatal(err)
		}
	}
	for _, withIndex := range []bool{false, true} {
		if withIndex && os.Getenv("HANDOFF_MEMU_TEST") != "1" {
			continue
		}
		for _, tc := range []struct{ title, want string }{
			{"支付回调", "a"}, {"导出报表", "b"}, {"撤权校验", "b"}, {"Go 编译", "c"}, {"Django 编译", ""}, {"OAuth 登录", "d"}, {"OAuth2 接入", ""}, {"退款", ""}, {"调整页脚", ""}, {"src/orders.go", "g"}, {"修正错误处理", "e"},
		} {
			task := Task{ID: "target", Title: tc.title, Lane: "backend", PromptPlan: &PromptPlan{Instructions: "按验收标准实现核心行为，明确输入边界与错误处理。"}}
			var hits map[string]float64
			if withIndex {
				hits = a.memuScores(task)
				if hits == nil {
					t.Fatal("memU unavailable")
				}
			}
			got, err := a.relatedExperience(task, Project{}, hits)
			if err != nil || tc.want == "" && len(got) != 0 || tc.want != "" && (len(got) != 1 || !strings.HasPrefix(got[0].ID, "exp-"+tc.want+"-")) {
				t.Errorf("memU=%v %s want %s got %v", withIndex, tc.title, tc.want, got)
			}
		}
	}
}

func TestOldQueueReturnsToHandoff(t *testing.T) {
	t.Setenv("HANDOFF_LEGACY_CLI", "")
	t.Setenv("HANDOFF_CODEX_EXE", filepath.Join(t.TempDir(), "unavailable.exe"))
	a := offlineApp(t)
	x := claimedLegacyBackend(t, a)
	x = mustAct(t, a, Request{Action: "queue", ID: x.ID})
	a.workOne(x.ID)
	got, e := a.get(x.ID)
	if e != nil || got.Status != "ready" || got.Owner != x.Owner || got.Account != x.Account || len(got.Kit) != len(x.Kit) {
		t.Fatal(got.Status, e)
	}
}

func TestRemoteCheckpointBoundaries(t *testing.T) {
	a, req := accessFixture(t)
	x := claimed(t, a, "document", "")
	post := func(action string, want int) string {
		out := req("owner", "/api/file-handoff", asJSON(fileRequest{ID: x.ID, Action: action, Run: x.FileRun, KitUpdated: x.KitUpdated}), want)
		x, _ = a.get(x.ID)
		return out
	}
	post("create", 200)
	post("pair", 409)
	a.links = syncHub{"localhost", "pin", map[string]*syncSession{}}
	var info struct{ Code string }
	if json.Unmarshal([]byte(post("pair", 200)), &info) != nil || info.Code == "" {
		t.Fatal("pair")
	}
	first, e := a.exchangeFiles(x.ID, digest(info.Code), wire.SyncRequest{Action: "pair"})
	if e != nil {
		t.Fatal(e)
	}
	files := map[string]string{"RESULT.md": first.Files["RESULT.md"], "DRAFT.md": "草稿", "PROGRESS.md": first.Files["PROGRESS.md"]}
	send := func(seq int) error {
		_, e := a.exchangeFiles(x.ID, digest(first.Token), wire.SyncRequest{Action: "push", Files: files, Seq: seq})
		return e
	}
	files[".handoff/project.md"] = "unexpected"
	if send(0) == nil {
		t.Fatal("unlisted input")
	}
	delete(files, ".handoff/project.md")
	if send(0) != nil || send(0) != nil {
		t.Fatal("retry failed")
	}
	files["DRAFT.md"] = "stale"
	if send(0) == nil {
		t.Fatal("stale base accepted")
	}
	if _, e := a.teamAction("owner", Request{Action: "import-result", ID: x.ID, Report: x.returnMarker() + "\n旧机"}); e == nil {
		t.Fatal("second writer")
	}
	p, _ := a.project(x.ProjectID)
	cfg, _ := a.execution(p)
	cfg.Rules = "权限收紧"
	if _, e := a.saveExecution(p, cfg, nil); e != nil {
		t.Fatal(e)
	}
	if send(1) == nil {
		t.Fatal("access change did not invalidate remote write")
	}
	req("owner", "/api/file-handoff", asJSON(fileRequest{ID: x.ID, Action: "recover", Run: x.FileRun, KitUpdated: x.KitUpdated, Seq: 1}), 200)
	x, _ = a.get(x.ID)
	c, _ := a.point(x)
	if x.SyncRun || x.Execution.Rules != "权限收紧" || c.Draft != "草稿" {
		t.Fatal("failed to recover after permission change")
	}
}

func TestTemplateAndExistingPlanning(t *testing.T) {
	t.Setenv("HANDOFF_PROJECT_TEMPLATE", "handoff")
	a := offlineApp(t)
	p, e := a.project("default")
	if e != nil || !strings.Contains(p.Architecture, "TASK.md") || !strings.Contains(p.Architecture, "memU") {
		t.Fatal("outdated project description", e)
	}
	if _, err := a.db.query("INSERT INTO users VALUES('owner','salt','hash')"); err != nil {
		t.Fatal(err)
	}
	p.Architecture = "保留项目原有架构"
	if _, e = a.saveProject("owner", p); e != nil {
		t.Fatal(e)
	}
	reopened, e := newApp(a.dir)
	if e != nil {
		t.Fatal(e)
	}
	defer reopened.db.Close()
	p, e = reopened.project("default")
	if e != nil || p.Architecture != "保留项目原有架构" {
		t.Fatal("project was replaced", e)
	}
}
