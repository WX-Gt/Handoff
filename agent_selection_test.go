package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestMarkdownAgent(t *testing.T) {
	for _, lane := range []string{"document", "frontend", "backend"} {
		t.Run(lane, func(t *testing.T) {
			a := offlineApp(t)
			x := mustAct(t, a, Request{Action: "create", Lane: lane, Agent: "external", Title: "交接", Criteria: "检查回交", PromptPlan: &PromptPlan{Scene: "测试", Instructions: "核对权限"}})
			x = mustAct(t, a, Request{Action: "claim", ID: x.ID})
			x = mustAct(t, a, Request{Action: "refresh-kit", ID: x.ID})
			if x.Agent != "external" || x.Account != "" || x.Status != "ready" || len(x.Kit) == 0 {
				t.Fatal("expected offline assignment with project sources")
			}
			packet := handoffMarkdown(x, 0)
			for _, want := range []string{"通用文件交接", "核对权限", x.Kit[0].ID, x.returnMarker(), map[string]string{"document": "Markdown 正文", "frontend": "Team.tsx", "backend": "Go 源文件"}[lane]} {
				if !strings.Contains(packet, want) {
					t.Fatalf("missing %q", want)
				}
			}
			if _, err := a.teamAction("owner", Request{Action: "queue", ID: x.ID, Agent: "codex"}); err == nil {
				t.Fatal("manual task accepted into CLI queue")
			}
			q := Request{Action: "import-result", ID: x.ID, Report: x.returnMarker() + "\n第一稿"}
			if _, err := a.teamAction("other", q); err == nil {
				t.Fatal("non-owner imported")
			}
			mustAct(t, a, q)
			x = mustAct(t, a, Request{Action: "reject", ID: x.ID, Version: 1, Feedback: "补充验收"})
			if x.Status != "ready" || !strings.Contains(handoffMarkdown(x, 1), "补充验收") {
				t.Fatal("manual revision missing")
			}
			if _, err := a.teamAction("owner", q); err == nil {
				t.Fatal("replayed old result")
			}
			q.Report = x.returnMarker() + "\n修订稿"
			mustAct(t, a, q)
			x = mustAct(t, a, Request{Action: "approve", ID: x.ID, Version: 2})
			if x.Status != "delivered" || x.Agent != "external" {
				t.Fatal("manual delivery failed")
			}
		})
	}
}

func TestAgentSelection(t *testing.T) {
	a := offlineApp(t)
	for _, tc := range []struct{ lane, agent, account string }{
		{"frontend", "codex", "codex-local"}, {"backend", "claude", "claude-local"}, {"document", "claude", "claude-local"},
		{"frontend", "auto", ""}, {"document", "", ""}, {"backend", "", ""},
	} {
		var q Request
		if err := json.Unmarshal([]byte(fmt.Sprintf(`{"action":"create","title":"测试","criteria":"验收","lane":%q,"agent":%q}`, tc.lane, tc.agent)), &q); err != nil {
			t.Fatal(err)
		}
		x := mustAct(t, a, q)
		x = mustAct(t, a, Request{Action: "claim", ID: x.ID, Executor: "spoof"})
		if x.Account != tc.account {
			t.Fatalf("%s / %s -> %s", tc.lane, tc.agent, x.Account)
		}
		x = mustAct(t, a, Request{Action: "refresh-kit", ID: x.ID})
		if x.Account != tc.account {
			t.Fatal("refresh replaced agent")
		}
	}
	var bad Request
	json.Unmarshal([]byte(`{"action":"create","title":"测试","criteria":"验收","agent":"unknown"}`), &bad)
	if _, err := a.teamAction("owner", bad); err == nil {
		t.Fatal("unknown agent accepted")
	}
}

// Exercise both CLI protocols with a local executable, without model calls.
func TestAgentLaneMatrix(t *testing.T) {
	t.Setenv("HANDOFF_LEGACY_CLI", "1")
	dir := t.TempDir()
	bin := filepath.Join(dir, "fake-cli.exe")
	cmd := exec.Command(filepath.Join(runtime.GOROOT(), "bin", "go.exe"), "build", "-o", bin, "./testdata/fakecli")
	if data, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(data))
	}
	t.Setenv("HANDOFF_CLAUDE_EXE", bin)
	t.Setenv("HANDOFF_CODEX_EXE", bin)
	for _, agent := range []string{"codex", "claude"} {
		for _, lane := range []string{"document", "frontend", "backend"} {
			t.Run(agent+"-"+lane, func(t *testing.T) {
				a := offlineApp(t)
				a.solo = true
				if _, err := a.db.query("INSERT INTO users VALUES('owner','salt','hash')"); err != nil {
					t.Fatal(err)
				}
				var q Request
				json.Unmarshal([]byte(fmt.Sprintf(`{"action":"create","title":"matrix","criteria":"verify","agent":%q,"lane":%q,"promptPlan":{"scene":"测试","instructions":"test-plan"}}`, agent, lane)), &q)
				x := mustAct(t, a, q)
				x = mustAct(t, a, Request{Action: "queue", ID: x.ID})
				for i := 1; i <= 2; i++ {
					id, _ := a.board.next(agent == "codex")
					other, _ := a.board.next(agent != "codex")
					if id != x.ID || other != "" {
						t.Fatal("incorrect queue")
					}
					if !a.workOne(id) {
						t.Fatal("worker failed")
					}
					x, _ = a.get(id)
					if x.Status != "review" || len(x.Versions) != i {
						t.Fatal(x.Status, x.Error)
					}
					v := x.Versions[i-1]
					if !strings.Contains(v.Body, agent) || !strings.Contains(v.Body, lane) || len(v.Memory[map[string]string{"document": "研发", "frontend": "前端", "backend": "后端"}[lane]]) == 0 {
						t.Fatal("wrong CLI, role or artifact", v.Body)
					}
					if i == 1 {
						x = mustAct(t, a, Request{Action: "reject", ID: id, Version: 1, Feedback: "test-revision"})
					}
				}
				x = mustAct(t, a, Request{Action: "approve", ID: x.ID, Version: 2})
				log := historyOf(t, x, "published", "claimed", "queued", "generated", "rejected", "queued", "generated", "approved")
				if log[1].Source != "solo" || log[3].Source != agent || log[3].Version != 1 ||
					log[5].Source != "revision" || log[5].Version != 2 || log[6].Actor != agentSpecs[agent].Executor {
					t.Fatal("incorrect auto-claim, revision queue or generation event")
				}
				if !strings.HasSuffix(x.File, map[string]string{"document": ".md", "backend": ".go", "frontend": "-Team.tsx"}[lane]) {
					t.Fatal(x.File)
				}
				data, err := os.ReadFile(filepath.Join(a.dir, x.File))
				if err != nil || !strings.Contains(string(data), "revised") {
					t.Fatal(err, "wrong content")
				}
			})
		}
	}
}
