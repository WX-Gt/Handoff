package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResumeAfterRestart(t *testing.T) {
	a, req := accessFixture(t)
	task := claimed(t, a, "document", "")
	post := func(q fileRequest, status int) string {
		t.Helper()
		q.ID = task.ID
		q.KitUpdated = task.KitUpdated
		q.Run = task.FileRun
		return req("owner", "/api/file-handoff", asJSON(q), status)
	}
	post(fileRequest{Action: "create"}, 200)
	task, _ = a.get(task.ID)
	dir := filepath.Join(a.dir, task.folder())
	if err := os.WriteFile(filepath.Join(dir, "PROGRESS.md"), []byte(task.progressHeader()+"\n已完成资料核对"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "DRAFT.md"), []byte("第一份草稿"), 0600); err != nil {
		t.Fatal(err)
	}
	a.pollFolder(task.ID)
	// Reopen the same persisted state without relying on any in-memory app data.
	reopened, err := newApp(a.dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.db.Close()
	if err = reopened.teamInit(); err != nil {
		t.Fatal(err)
	}
	restored, err := reopened.get(task.ID)
	if err != nil || restored.FileRun != task.FileRun {
		t.Fatal("missing batch", err)
	}
	point, err := reopened.point(restored)
	if err != nil || point.Draft != "第一份草稿" || point.Seq != 1 {
		t.Fatal(point, err)
	}
	if err := os.Rename(dir, dir+"-moved"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(post(fileRequest{Action: "status"}, 200), "目录不可用") {
		t.Fatal("expected missing directory warning")
	}
	post(fileRequest{Action: "recover", Seq: 1}, 200)
	task, _ = a.get(task.ID)
	if old := restored.returnMarker(); old == task.returnMarker() {
		t.Fatal("recovery reused old marker")
	}
	p, _ := a.project(task.ProjectID)
	packet, err := a.assemblePacket(task, 0, p, "zip", true)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, f := range packet.Files {
		if f.Name == "DRAFT.md" {
			f.Text = "设备 B 的新草稿"
		}
		if f.Name == "PROGRESS.md" {
			f.Text = task.progressHeader() + "\n下一步验证设备 B"
		}
		out, e := w.Create(f.Name)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = out.Write([]byte(f.Text)); e != nil {
			t.Fatal(e)
		}
	}
	if err = w.Close(); err != nil {
		t.Fatal(err)
	}
	post(fileRequest{Action: "restore", Seq: 1, Archive: buf.Bytes()}, 200)
	task, _ = a.get(task.ID)
	c, err := a.point(task)
	if err != nil || c.Seq != 2 || c.Draft != "设备 B 的新草稿" || c.Progress != "下一步验证设备 B" {
		t.Fatal(c, err)
	}
	data, err := os.ReadFile(filepath.Join(a.dir, task.folder(), "DRAFT.md"))
	if err != nil || string(data) != c.Draft {
		t.Fatal("not materialized", err)
	}
}

func TestFileRefreshAndBounds(t *testing.T) {
	a, req := accessFixture(t)
	p, err := a.saveProject("owner", Project{Name: "接续", Private: true})
	if err != nil {
		t.Fatal(err)
	}
	c := executionProfile{Resources: []executionResource{{Kind: "source", Path: "src/a.go", Write: true}, {Kind: "source", Path: "src/b.go"}}}
	if _, err = a.saveExecution(p, c, map[string]string{"src/a.go": "package a", "src/b.go": "package b"}); err != nil {
		t.Fatal(err)
	}
	x := mustAct(t, a, Request{Action: "create", ProjectID: p.ID, Title: "修订", Criteria: "核对", Lane: "backend"})
	x = mustAct(t, a, Request{Action: "claim", ID: x.ID})
	call := func(action string, seq, status int, z []byte) {
		t.Helper()
		req("owner", "/api/file-handoff", asJSON(fileRequest{Action: action, ID: x.ID, Run: x.FileRun, Seq: seq, KitUpdated: x.KitUpdated, Archive: z}), status)
		x, _ = a.get(x.ID)
	}
	call("create", 0, 200, nil)
	route := "/handoff/" + x.ID + "?version=0&mode=zip"
	var d packet
	json.Unmarshal([]byte(req("owner", route+"&preview=1", "", 200)), &d)
	z := []byte(req("owner", route+"&stamp="+d.Stamp, "", 200))
	if _, err = a.teamAction("owner", Request{ID: x.ID, Action: "queue"}); err == nil {
		t.Fatal("concurrent executor")
	}
	for name, text := range map[string]string{"src/a.go": "package changed", "src/b.go": "package forbidden"} {
		if err := os.WriteFile(filepath.Join(a.dir, x.folder(), "source", name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	call("save", 0, 200, nil)
	call("restore", 1, 409, z)
	prev := x.FileRun
	p.Memory = "新约定"
	if _, err = a.saveProject("owner", p); err != nil {
		t.Fatal(err)
	}
	x = mustAct(t, a, Request{ID: x.ID, Action: "refresh-kit"})
	if x.FileRun == prev || x.FileRun == "" {
		t.Fatal("folder rotation")
	}
	for name, text := range map[string]string{"source/src/a.go": "package changed", "source/src/b.go": "package b", ".handoff/project.md": "新约定"} {
		data, e := os.ReadFile(filepath.Join(a.dir, x.folder(), name))
		if e != nil || !strings.Contains(string(data), text) {
			t.Fatal(name, string(data), e)
		}
	}
	call("stop", 1, 200, nil)
	if x.FileRun != "" {
		t.Fatal("active")
	}
}

func TestMemUSemanticProtocol(t *testing.T) {
	if os.Getenv("HANDOFF_MEMU_TEST") != "1" {
		t.Skip("opt in with HANDOFF_MEMU_TEST=1")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var q struct{ Input []string }
		if r.URL.Path != "/v1/embeddings" || r.Header.Get("Authorization") != "Bearer isolated" || json.NewDecoder(r.Body).Decode(&q) != nil {
			t.Error("embedding request")
			w.WriteHeader(400)
			return
		}
		var data []map[string]any
		for i := range q.Input {
			data = append(data, map[string]any{"object": "embedding", "embedding": []float64{1.0, 0.0}, "index": i})
		}
		jsonOut(w, 200, map[string]any{"object": "list", "data": data, "model": "local", "usage": map[string]int{"prompt_tokens": 1, "total_tokens": 1}})
	}))
	defer server.Close()
	t.Setenv("HANDOFF_MEMU", "semantic")
	t.Setenv("HANDOFF_EMBEDDING_KEY", "isolated")
	t.Setenv("HANDOFF_EMBEDDING_URL", server.URL+"/v1")
	t.Setenv("MEMU_HTTP_PROXY", "")
	a := offlineApp(t)
	defer a.memu.close()
	for _, id := range []string{"one", "two"} {
		l := lesson{Task: id, Lane: "document", Version: 1, Revision: 1, Title: "变更", Text: "使用已生成文件"}
		if _, e := a.db.query("INSERT INTO lessons VALUES(?,?,?)", id, id, asJSON(l)); e != nil {
			t.Fatal(e)
		}
		task := Task{ID: "test", Title: "生成报告", ProjectID: id, Lane: "document"}
		scores := a.memuScores(task)
		if len(scores) != 1 || scores[l.name()] < 0.9 {
			t.Fatal(scores)
		}
	}
}

func TestFileRoundTrip(t *testing.T) {
	a, req := accessFixture(t)
	x := claimed(t, a, "document", "")
	call := func(action string, seq, status int, zip []byte) string {
		t.Helper()
		body := asJSON(fileRequest{ID: x.ID, Run: x.FileRun, KitUpdated: x.KitUpdated, Action: action, Seq: seq, Archive: zip})
		req("bob", "/api/file-handoff", body, 403)
		return req("owner", "/api/file-handoff", body, status)
	}
	first := call("create", 0, 200, nil)
	x, _ = a.get(x.ID)
	if x.FileRun == "" || !strings.Contains(first, "TASK.md") {
		t.Fatal(first)
	}
	save := func(name, body string) {
		t.Helper()
		if e := os.WriteFile(filepath.Join(a.dir, x.folder(), name), []byte(body), 0600); e != nil {
			t.Fatal(e)
		}
	}
	old := x.returnMarker()
	save("DRAFT.md", "阶段稿")
	save("PROGRESS.md", x.progressHeader()+"\n下一步做验证")
	save("RESULT.md", old+"\n仅半份")
	a.pollFolder(x.ID)
	x, _ = a.get(x.ID)
	if x.Status != "ready" || !strings.Contains(call("status", 0, 200, nil), "下一步做验证") {
		t.Fatal(x.Status)
	}
	call("rotate", 0, 409, nil)
	call("rotate", 1, 200, nil)
	x, _ = a.get(x.ID)
	if _, err := importResult(x, old+"\n过期"); err == nil {
		t.Fatal("accepted previous run")
	}
	url := "/handoff/" + x.ID + "?version=0&mode=zip"
	var d packet
	if err := json.Unmarshal([]byte(req("owner", url+"&preview=1", "", 200)), &d); err != nil || !strings.Contains(asJSON(d), "阶段稿") {
		t.Fatal(err, d)
	}
	data := []byte(req("owner", url+"&stamp="+d.Stamp, "", 200))
	call("restore", 1, 200, data)
	x, _ = a.get(x.ID)
	call("restore", 2, 409, data)
	confirm := func(action string, seq int) {
		q := fileRequest{ID: x.ID, Run: x.FileRun, KitUpdated: x.KitUpdated, Action: action, Seq: seq}
		if action == "confirm-plan" {
			q.Text = "核对接口"
		} else {
			q.Action = "inspect-result"
			var preview map[string]string
			json.Unmarshal([]byte(req("owner", "/api/file-handoff", asJSON(q), 200)), &preview)
			q.Receipt, q.Action = preview["receipt"], action
		}
		req("owner", "/api/file-handoff", asJSON(q), 200)
	}
	confirm("confirm-plan", 2)
	save("RESULT.md", old+"\n过时\n"+doneLine)
	call("save", 2, 409, nil)
	save("RESULT.md", x.returnMarker()+"\r\n正式结果\r\n"+doneLine+"\r\n")
	a.pollFolder(x.ID)
	a.pollFolder(x.ID)
	confirm("confirm-submit", 3)
	x, _ = a.get(x.ID)
	if x.Status != "review" || len(x.Versions) != 1 || strings.TrimSpace(x.Versions[0].Body) != "正式结果" || len(x.Versions[0].Memory["接续记录"]) != 1 {
		t.Fatal(x)
	}
}
func TestApprovedRecall(t *testing.T) {
	a, req := accessFixture(t)
	t.Setenv("HANDOFF_MEMU", "off")
	x := claimed(t, a, "document", "")
	url := "/api/experience"
	q := asJSON(map[string]any{"action": "save", "id": x.ID, "version": 1, "tags": "撤权", "lane": "document", "text": "旧链接即时作废"})
	req("owner", url, q, 403)
	mustAct(t, a, Request{Action: "import-result", ID: x.ID, Report: x.returnMarker() + "\n处理撤权"})
	mustAct(t, a, Request{Action: "approve", ID: x.ID, Version: 1})
	req("bob", url, q, 403)
	req("owner", url, q, 200)
	req("owner", url, q, 409)
	makeTask := func(lane, title string) Task {
		y := mustAct(t, a, Request{Action: "create", Title: title, Lane: lane, Criteria: "验证"})
		return mustAct(t, a, Request{Action: "claim", ID: y.ID})
	}
	y := makeTask("document", "撤权")
	if !strings.Contains(asJSON(y.Kit), "旧链接即时作废") || strings.Contains(asJSON(makeTask("backend", "撤权").Kit), "旧链接即时作废") || strings.Contains(asJSON(makeTask("document", "颜色").Kit), "旧链接即时作废") {
		t.Fatal(y.Kit)
	}
	req("owner", url, asJSON(map[string]any{"action": "withdraw", "revision": 1, "version": 1, "id": x.ID}), 200)
	y = mustAct(t, a, Request{Action: "refresh-kit", ID: y.ID})
	if strings.Contains(asJSON(y.Kit), "旧链接即时作废") {
		t.Fatal("withdrawn")
	}
	z, e := a.relatedExperience(y, Project{Memory: strings.Repeat("甲", 1800) + "撤权由管理员控制"}, nil)
	if e != nil || !strings.Contains(asJSON(z), "撤权由管理员控制") {
		t.Fatal(z, e)
	}
}
func TestMemUIntegration(t *testing.T) {
	if os.Getenv("HANDOFF_MEMU_TEST") != "1" {
		t.Skip("opt in with HANDOFF_MEMU_TEST=1")
	}
	t.Setenv("HANDOFF_MEMU", "offline")
	a := offlineApp(t)
	defer a.memu.close()
	l := lesson{Task: "abc", Lane: "document", Version: 1, Title: "下载权限", Revision: 1, Text: "撤权后禁止下载"}
	if _, e := a.db.query("INSERT INTO lessons VALUES(?,?,?)", l.Task, "default", asJSON(l)); e != nil {
		t.Fatal(e)
	}
	task := Task{Title: "撤权后禁止下载", Lane: "document", ProjectID: "default"}
	for i := 0; i < 2; i++ {
		scores := a.memuScores(task)
		if scores[l.name()] < 0.5 {
			t.Fatal(scores)
		}
	}
	task.ProjectID = "another"
	if scores := a.memuScores(task); len(scores) != 0 {
		t.Fatal("cross project", scores)
	}
}
