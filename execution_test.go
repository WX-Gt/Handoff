package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"testing"
)

func TestExecutionPackaging(t *testing.T) {
	a, req := accessFixture(t)
	t.Setenv("QA_TOKEN", "private-value-never-read")
	p, e := a.saveProject("owner", Project{Name: "示范", Private: true, Members: []string{"bob"}, Architecture: "项目架构"})
	if e != nil {
		t.Fatal(e)
	}
	c := executionProfile{Root: `E:\Example`, Repo: "https://example.com/d.git", Branch: "main", Base: "v1", Stack: "Go", Setup: "go mod download", Start: "go run .", Test: "go test ./...", Services: "http://localhost:8768", Login: "授权测试账号", Rules: "不发布", Resources: []executionResource{
		{Path: "src/test.go", Kind: "source", Lane: "backend", Agent: "external", Write: true},
		{Path: "src/helper.go", Kind: "source"},
		{Path: "说明.md", Kind: "reference"}, {Path: "UI.tsx", Kind: "source", Lane: "frontend"},
		{Path: "other.md", Kind: "reference", Agent: "codex"}, {Path: "QA_TOKEN", Kind: "access", Note: "只读测试"},
	}}
	raw, _ := json.Marshal(map[string]any{"projectId": p.ID, "profile": c, "uploads": map[string]string{"src/test.go": "package demo", "说明.md": "文档资料", "UI.tsx": "private frontend", "other.md": "codex only"}})
	req("bob", "/api/execution", string(raw), 403)
	req("owner", "/api/execution", string(raw), 200)
	req("owner", "/api/execution", string(raw), 409)
	q := Request{ProjectID: p.ID, Action: "create", Lane: "backend", Agent: "external", Title: "下载", Criteria: "回交", ExecutionVersion: 1, ResourceKeys: []string{"source:src/test.go", "reference:说明.md", "access:QA_TOKEN"}}
	q.ResourceKeys = append(q.ResourceKeys, "source:src/helper.go")
	x := mustAct(t, a, q)
	q.ResourceKeys = []string{"source:UI.tsx"}
	if _, err := a.teamAction("owner", q); err == nil {
		t.Fatal("lane mismatch")
	}
	x, e = a.teamAction("bob", Request{Action: "claim", ID: x.ID})
	if e != nil {
		t.Fatal(e)
	}
	route := "/handoff/" + x.ID + "?version=0"
	local := req("bob", route, "", 200)
	full := req("bob", route+"&full=1", "", 200)
	if !strings.Contains(local, x.returnMarker()) || strings.Contains(local, "尚无候选版本") || !strings.Contains(full, "任务级交接依据") || len(local) >= len(full) {
		t.Fatal("unexpected handoff format", local, full)
	}
	remote := req("bob", route+"&mode=remote", "", 200)
	if !strings.Contains(local, c.Root) || strings.Contains(remote, c.Root) || !strings.Contains(remote, "QA_TOKEN") || !strings.Contains(remote, c.Repo) || strings.Contains(remote, "private-value-never-read") {
		t.Fatal(local, remote)
	}
	route += "&mode=zip"
	req("eve", route+"&preview=1", "", 404)
	req("bob", route, "", 409)
	req("bob", route+"&stamp=changed", "", 409)
	var preview packet
	if json.Unmarshal([]byte(req("bob", route+"&preview=1", "", 200)), &preview) != nil {
		t.Fatal("preview")
	}
	data := []byte(req("bob", route+"&stamp="+preview.Stamp, "", 200))
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, f := range z.File {
		in, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(in)
		in.Close()
		if err != nil {
			t.Fatal(err)
		}
		files[f.Name] = string(body)
		for _, hidden := range []string{c.Root, "private frontend", "codex only", "private-value-never-read"} {
			if strings.Contains(string(body), hidden) {
				t.Fatal("leak", f.Name, hidden)
			}
		}
	}
	if len(files) != 8 || files["source/src/test.go"] != "package demo" || files["references/说明.md"] != "文档资料" || files["RESULT.md"] != x.returnMarker()+"\n" || !strings.Contains(files[".handoff/project.md"], p.Architecture) || !strings.Contains(files[".handoff/permissions.md"], "QA_TOKEN") || !strings.Contains(files[".handoff/environment.md"], c.Test) {
		t.Fatal(files)
	}
	if perms := files[".handoff/permissions.md"]; !strings.Contains(perms, "仅路径，未附文件 · `src/helper.go`") || !strings.Contains(perms, "已附文件 · `src/test.go`") {
		t.Fatal("missing file status", perms)
	}
	if _, err = importResult(x, files["RESULT.md"]+"package demo"); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(files["TASK.md"], "package demo") || strings.Contains(files["TASK.md"], c.Test) || !strings.Contains(files["TASK.md"], ".handoff/permissions.md") {
		t.Fatal("task brief must link to details")
	}
	c.Version = 1
	c.Resources = nil
	if _, err = a.saveExecution(p, c, nil); err != nil {
		t.Fatal(err)
	}
	req("bob", route+"&stamp="+preview.Stamp, "", 409)
	newer, err := a.teamAction("bob", Request{Action: "refresh-kit", ID: x.ID})
	if err != nil || newer.returnMarker() == x.returnMarker() {
		t.Fatal(err)
	}
	if _, err = importResult(newer, files["RESULT.md"]+"stale"); err == nil {
		t.Fatal("old marker accepted")
	}
}

func TestRecognizedConfigurationCommit(t *testing.T) {
	a, req := accessFixture(t)
	req("owner", "/api/projects", `{"name":"invalid","execution":{"repo":"https://secret:password@invalid.example/"}}`, 409)
	if strings.Contains(req("owner", "/api/projects", "", 200), "invalid") {
		t.Fatal("partial project")
	}
	var p Project
	raw := req("owner", "/api/projects", `{"name":"scan","execution":{"stack":"Go","test":"go test ./..."}}`, 200)
	if json.Unmarshal([]byte(raw), &p) != nil || p.Execution == nil || p.Execution.Version != 1 || p.Execution.Stack != "Go" {
		t.Fatal(raw)
	}
	payload := fmt.Sprintf(`{"projectId":"%s","profile":{"version":1,"stack":"changed"},"architecture":"新架构","revision":1}`, p.ID)
	req("bob", "/api/execution", payload, 403)
	req("owner", "/api/execution", strings.Replace(payload, `"revision":1`, `"revision":0`, 1), 409)
	cfg, _ := a.execution(p)
	if cfg.Stack != "Go" {
		t.Fatal("configuration changed on stale approval")
	}
	req("owner", "/api/execution", payload, 200)
	current, _ := a.project(p.ID)
	cfg, _ = a.execution(p)
	if current.Revision != 2 || current.Architecture != "新架构" || cfg.Version != 2 || cfg.Stack != "changed" {
		t.Fatal(current, cfg)
	}
}

func TestExecutionRejectsUnsafeResources(t *testing.T) {
	a, req := accessFixture(t)
	p, _ := a.project(defaultProject)
	for _, path := range []string{"../escape.go", `folder\evil.txt`, ".env", "sub/.git/config", "data-sim/secret.txt", "C:/Users/u/a.go", "a/../b", "file.txt:stream", "key.pem", "aux.txt", "secrets.json"} {
		if validResourcePath(path) {
			t.Errorf("unsafe path: %s", path)
		}
	}
	for _, profile := range []executionProfile{
		{Repo: "https://u:pass@example.com/demo"},
		{Login: "password=unsafe-value"},
		{Resources: []executionResource{{Kind: "access", Path: "KEY=cleartext", Note: "secret"}}},
		{Resources: []executionResource{{Kind: "source", Path: "main.go", Hash: "not-stored"}}},
	} {
		if _, err := a.saveExecution(p, profile, nil); err == nil {
			t.Fatal("unsafe config accepted")
		}
	}
	for _, body := range []string{"password: supersecret", "-----BEGIN PRIVATE KEY-----", "a\x00b", strings.Repeat("x", 513<<10)} {
		c := executionProfile{Resources: []executionResource{{Kind: "reference", Path: "test.txt"}}}
		if _, err := a.saveExecution(p, c, map[string]string{"test.txt": body}); err == nil {
			t.Fatal("unsafe attachment accepted")
		}
	}
	x := claimed(t, a, "document", "")
	req("bob", fmt.Sprintf("/handoff/%s?mode=zip&preview=1", x.ID), "", 403)
}
