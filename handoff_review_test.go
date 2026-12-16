package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHandoffNeedsHumanDecisions(t *testing.T) {
	a, req := accessFixture(t)
	x := claimed(t, a, "document", "")
	post := func(user, action string, seq int, text string, status int) map[string]any {
		t.Helper()
		receipt := ""
		if action == "confirm-submit" {
			receipt, text = text, ""
		}
		out := req(user, "/api/file-handoff", asJSON(map[string]any{"action": action, "id": x.ID, "run": x.FileRun, "kitUpdated": x.KitUpdated, "seq": seq, "text": text, "receipt": receipt}), status)
		var v map[string]any
		json.Unmarshal([]byte(out), &v)
		return v
	}
	post("owner", "create", 0, "", 200)
	x, _ = a.get(x.ID)
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(a.dir, x.folder(), name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	result := func(body string) { write("RESULT.md", x.returnMarker()+"\n"+body+"\n"+doneLine); a.pollFolder(x.ID) }
	ready := func() {
		t.Helper()
		v, _ := a.get(x.ID)
		if v.Status != "ready" || len(v.Versions) != 0 {
			t.Fatal("automatic submission")
		}
	}
	write("DRAFT.md", "先核对接口")
	result("抢跑")
	ready()
	if _, err := a.teamAction("owner", Request{Action: "import-result", ID: x.ID, Report: x.returnMarker() + "\n绕过"}); err == nil {
		t.Fatal("manual bypass")
	}
	post("owner", "confirm-submit", 1, "", 409)
	post("bob", "confirm-plan", 1, "别人的方案", 403)
	post("owner", "confirm-plan", 0, "旧方案", 409)
	post("owner", "confirm-plan", 1, "改为先核对接口和边界", 200)
	post("owner", "confirm-plan", 1, "重复", 409)
	a.pollFolder(x.ID)
	post("owner", "confirm-submit", 1, "", 409)
	result("新稿")
	ready()
	v := post("owner", "inspect-result", 2, "", 200)
	if !strings.Contains(asJSON(v), "新稿") {
		t.Fatal("no preview")
	}
	result("最终稿")
	post("owner", "confirm-submit", 2, "", 409)
	post("bob", "confirm-submit", 3, "", 403)
	ready()
	post("owner", "confirm-submit", 3, "", 409)
	post("owner", "confirm-submit", 3, v["receipt"].(string), 409)
	final := post("owner", "inspect-result", 3, "", 200)
	post("owner", "confirm-submit", 3, final["receipt"].(string), 200)
	post("owner", "confirm-submit", 3, "", 409)
	got, _ := a.get(x.ID)
	if got.Status != "review" || len(got.Versions) != 1 || strings.TrimSpace(got.Versions[0].Body) != "最终稿" {
		t.Fatal("did not preserve reviewed version")
	}
}

func TestFileHandoffSeparateReviewer(t *testing.T) {
	t.Setenv("HANDOFF_REVIEW_BY_CREATOR", "1")
	a, req := accessFixture(t)
	x, err := a.teamAction("bob", Request{Action: "create", Title: "团队验收", Criteria: "核对", Lane: "document"})
	if err != nil {
		t.Fatal(err)
	}
	x, err = a.teamAction("owner", Request{Action: "claim", ID: x.ID})
	if err != nil {
		t.Fatal(err)
	}
	q := fileRequest{ID: x.ID, KitUpdated: x.KitUpdated}
	call := func(user, action string, status int) string {
		t.Helper()
		q.Action = action
		return req(user, "/api/file-handoff", asJSON(q), status)
	}
	call("owner", "create", 200)
	x, _ = a.get(x.ID)
	q.Run = x.FileRun
	q.Text = "核对权限、运行测试"
	call("bob", "confirm-plan", 403)
	call("owner", "confirm-plan", 200)
	q.Text = x.returnMarker() + "\n手动回交"
	if _, err = a.teamAction("owner", Request{Action: "import-result", ID: x.ID, Report: q.Text}); err == nil {
		t.Fatal("manual preview bypass")
	}
	var preview map[string]string
	if err = json.Unmarshal([]byte(call("owner", "inspect-result", 200)), &preview); err != nil {
		t.Fatal(err)
	}
	q.Receipt = preview["receipt"]
	q.Text += "变更"
	call("owner", "confirm-submit", 409)
	q.Text = x.returnMarker() + "\n手动回交"
	call("owner", "confirm-submit", 200)
	approval := Request{Action: "approve", ID: x.ID, Version: 1}
	if _, err = a.teamAction("owner", approval); err == nil {
		t.Fatal("self approval")
	}
	x, err = a.teamAction("bob", approval)
	if err != nil || x.Status != "delivered" || x.Versions[0].Body != "手动回交" || len(x.Versions[0].Memory["执行方案"]) != 1 {
		t.Fatal(x.Status, err)
	}
}
