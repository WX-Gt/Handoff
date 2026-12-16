package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestDesktopHandoff(t *testing.T) {
	a, req := accessFixture(t)
	task := claimed(t, a, "document", "")
	call := func(q fileRequest, status int) map[string]any {
		t.Helper()
		q.ID, q.Run, q.KitUpdated = task.ID, task.FileRun, task.KitUpdated
		out := req("owner", "/api/file-handoff", asJSON(q), status)
		var v map[string]any
		if err := json.Unmarshal([]byte(out), &v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	call(fileRequest{Action: "create"}, 200)
	task, _ = a.get(task.ID)
	key := token()
	v := call(fileRequest{Action: "mount", Device: key}, 200)
	files := v["files"].(map[string]any)
	if files["TASK.md"] == nil {
		t.Fatal("no task")
	}
	call(fileRequest{Action: "mount", Device: token()}, 409)
	names := map[string]string{}
	for _, k := range syncNames(task) {
		names[k] = files[k].(string)
	}
	names["PROGRESS.md"] = task.progressHeader() + "\n本机进度"
	q := fileRequest{Action: "publish-device", Device: key, Files: names}
	call(q, 200)
	call(q, 409)
	if err := os.WriteFile(filepath.Join(a.dir, task.folder(), "RESULT.md"), []byte(task.returnMarker()+"\n旧目录\n"+doneLine), 0600); err != nil {
		t.Fatal(err)
	}
	a.pollFolder(task.ID)
	info := call(fileRequest{Action: "status"}, 200)
	if info["path"] != "" || info["progress"] != "本机进度" || info["device"] != true {
		t.Fatal(info)
	}
	q.Seq = 1
	call(fileRequest{Action: "confirm-plan", Seq: 1, Text: "先验证接口"}, 200)
	names["RESULT.md"] = task.returnMarker() + "\n本机回交\n" + doneLine
	q.Files["extra"] = "unauthorized"
	call(q, 409)
	delete(q.Files, "extra")
	if call(q, 200)["done"] != false {
		t.Fatal("premature submission")
	}
	preview := call(fileRequest{Action: "inspect-result", Seq: 2}, 200)
	call(fileRequest{Action: "confirm-submit", Seq: 2, Receipt: preview["receipt"].(string)}, 200)
	got, _ := a.get(task.ID)
	if got.Status != "review" || len(got.Versions) != 1 || got.Versions[0].Body != "本机回交\n" {
		t.Fatal("unexpected delivery")
	}
}
