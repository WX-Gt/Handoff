package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func offlineApp(t *testing.T) *App {
	t.Helper()
	t.Setenv("HANDOFF_MEMORY", "local")
	t.Setenv("HANDOFF_WRITEBACK_DIR", t.TempDir())
	a, err := newApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.db.Close)
	if err = a.teamInit(); err != nil {
		t.Fatal(err)
	}
	return a
}
func mustAct(t *testing.T, a *App, q Request) Task {
	t.Helper()
	x, err := a.teamAction("owner", q)
	if err != nil {
		t.Fatalf("%s: %v", q.Action, err)
	}
	return x
}
func claimed(t *testing.T, a *App, lane, parent string) Task {
	t.Helper()
	x := mustAct(t, a, Request{Action: "create", Title: "接口说明", Criteria: "给出示例", Parent: parent, Lane: lane})
	return mustAct(t, a, Request{Action: "claim", ID: x.ID})
}
func TestOfflineRoundTrip(t *testing.T) {
	for _, tc := range []struct{ lane, ext, body string }{{"document", ".md", "## 修订结果\n\n正文"}, {"frontend", "-Team.tsx", "export default function Demo(){return <div/>}"}, {"backend", ".go", "package demo\n"}} {
		t.Run(tc.lane, func(t *testing.T) {
			a := offlineApp(t)
			x := claimed(t, a, tc.lane, "")
			h := resultHeader(x.ID, 0)
			if !strings.Contains(handoffMarkdown(x, 0), h) {
				t.Fatal("missing marker")
			}
			bad := []string{resultHeader("wrong", 0) + "\n正文", h + "\n ", h + "\n" + strings.Repeat("x", 512<<10)}
			if tc.lane != "document" {
				bad = append(bad, h+"\n```go\npackage demo\n```", h+"\n~~~\nsource\n~~~")
			}
			for _, s := range bad {
				if _, err := a.teamAction("owner", Request{Action: "import-result", ID: x.ID, Report: s}); err == nil {
					t.Fatal("bad report accepted", len(s))
				}
			}
			q := Request{Action: "import-result", ID: x.ID, Report: "\ufeff" + h + "\r\n" + tc.body}
			if _, err := a.teamAction("other", q); err == nil {
				t.Fatal("nonowner imported")
			}
			x = mustAct(t, a, q)
			if x.Status != "review" || x.Versions[0].Body != tc.body || strings.Contains(handoffMarkdown(x, 1), h) {
				t.Fatal(x)
			}
			if _, err := a.teamAction("owner", q); err == nil {
				t.Fatal("duplicate")
			}
			x = mustAct(t, a, Request{Action: "reject", ID: x.ID, Version: 1, Feedback: "补充约束"})
			if x.Status != "ready" || !strings.Contains(handoffMarkdown(x, 1), "补充约束") {
				t.Fatal(x)
			}
			if _, err := a.teamAction("owner", q); err == nil {
				t.Fatal("stale")
			}
			q.Report = resultHeader(x.ID, 1) + "\n" + tc.body
			mustAct(t, a, q)
			x = mustAct(t, a, Request{Action: "approve", ID: x.ID, Version: 2})
			b, err := os.ReadFile(filepath.Join(a.dir, x.File))
			if err != nil || !strings.HasSuffix(x.File, tc.ext) || !strings.Contains(string(b), tc.body) || strings.Contains(string(b), "handoff-result") {
				t.Fatal(x.File, err)
			}
			if tc.lane == "document" {
				p, err := os.ReadFile(filepath.Join(os.Getenv("HANDOFF_WRITEBACK_DIR"), x.Published))
				if err != nil || string(p) != string(b) {
					t.Fatal("writeback mismatch")
				}
			} else if string(b) != tc.body || x.Published != "" {
				t.Fatal("code changed")
			}
		})
	}
}
func TestRefreshKit(t *testing.T) {
	a := offlineApp(t)
	parent := claimed(t, a, "document", "")
	x := claimed(t, a, "document", parent.ID)
	sibling := claimed(t, a, "document", parent.ID)
	q := Request{Action: "refresh-kit", ID: x.ID}
	if _, err := a.teamAction("other", q); err == nil {
		t.Fatal("nonowner refreshed")
	}
	mustAct(t, a, Request{Action: "import-result", ID: x.ID, Report: resultHeader(x.ID, 0) + "\n初稿"})
	if _, err := a.teamAction("owner", q); err == nil {
		t.Fatal("refreshed during review")
	}
	mustAct(t, a, Request{Action: "reject", ID: x.ID, Version: 1, Feedback: "引用新约定"})
	mustAct(t, a, Request{Action: "import-result", ID: sibling.ID, Report: resultHeader(sibling.ID, 0) + "\n新约定ABC"})
	mustAct(t, a, Request{Action: "approve", ID: sibling.ID, Version: 1})
	q.Version = 1
	old := resultHeader(x.ID, 1) + "\n过期稿"
	if _, err := a.db.query("INSERT INTO agent_tokens VALUES(?,?,unixepoch()+60)", x.ID, "hash"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.teamAction("owner", q); err == nil {
		t.Fatal("refresh with outstanding credential")
	}
	if _, err := a.db.query("DELETE FROM agent_tokens WHERE task=?", x.ID); err != nil {
		t.Fatal(err)
	}
	y := mustAct(t, a, q)
	if len(y.Kit) != len(x.Kit)+1 || len(y.Versions) != 1 || len(y.Versions[0].Memory["离线交接"]) != len(x.Kit) || !strings.Contains(handoffMarkdown(y, 1), "新约定ABC") {
		t.Fatal(y)
	}
	if _, err := a.teamAction("owner", Request{Action: "import-result", ID: x.ID, Report: old}); err == nil {
		t.Fatal("old packet accepted")
	}
	t.Setenv("HANDOFF_MEMORY", "invalid")
	if _, err := a.teamAction("owner", q); err == nil {
		t.Fatal("missing provider ignored")
	}
	z, err := a.get(x.ID)
	if err != nil || handoffMarkdown(z, 1) != handoffMarkdown(y, 1) {
		t.Fatal("failed refresh replaced snapshot")
	}
	historyOf(t, z, "published", "claimed", "imported", "rejected", "refreshed")
}

func TestFailedToManual(t *testing.T) {
	a := offlineApp(t)
	x := claimed(t, a, "backend", "")
	q := Request{Action: "prepare-manual", ID: x.ID}
	if _, err := a.teamAction("owner", q); err == nil {
		t.Fatal("not failed")
	}
	x.Status = "failed"
	x.Error = "timeout"
	x.QueuedAt = "old"
	x.StartedAt = "old"
	x.Progress = "old"
	if _, err := a.save(x); err != nil {
		t.Fatal(err)
	}
	if _, err := a.teamAction("other", q); err == nil {
		t.Fatal("nonowner")
	}
	y := mustAct(t, a, q)
	if y.Status != "ready" || y.Error+y.QueuedAt+y.StartedAt+y.Progress != "" || len(y.Kit) != len(x.Kit) {
		t.Fatal(y)
	}
	z := mustAct(t, a, Request{Action: "import-result", ID: x.ID, Report: y.returnMarker() + "\npackage demo\n"})
	if z.Status != "review" {
		t.Fatal(z)
	}
}
