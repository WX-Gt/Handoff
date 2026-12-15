package main

import "testing"

func TestSoloAgentAssignment(t *testing.T) {
	a, err := newApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	a.solo = true
	if err = a.teamInit(); err != nil {
		t.Fatal(err)
	}
	if _, err = a.db.query("INSERT INTO users VALUES('owner','salt','hash')"); err != nil {
		t.Fatal(err)
	}
	if _, err = a.db.query("INSERT INTO users VALUES('other','salt','hash')"); err == nil {
		t.Fatal("second personal account accepted")
	}
	t.Setenv("HANDOFF_MEMORY", "local")
	parent, err := a.teamAction("owner", Request{Action: "create", Lane: "document", Title: "研发评估", Criteria: "列出验收条件"})
	if err != nil {
		t.Fatal(err)
	}
	for lane, account := range map[string]string{"frontend": "claude-local", "backend": "codex-local"} {
		task, err := a.teamAction("owner", Request{Action: "create", Parent: parent.ID, Lane: lane, Agent: promptSpecs[lane].DefaultAgent, Title: "实现子任务", Criteria: "交付源码"})
		if err != nil || task.Owner != "owner" || task.Recipient != "owner" || task.Account != account || len(task.Kit) == 0 || task.Status != "ready" {
			t.Fatal(task, err)
		}
		if _, err = a.teamAction("owner", Request{Action: "queue", ID: task.ID}); err != nil {
			t.Fatal(err)
		}
	}
}
