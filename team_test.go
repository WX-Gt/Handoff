package main

import "testing"

func TestTeamOwnershipAndRevisionQueue(t *testing.T) {
	t.Setenv("HANDOFF_LEGACY_CLI", "1")
	a, e := newApp(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer a.db.Close()
	task, e := a.teamAction("planner", Request{Action: "create", Agent: "claude", Title: "前端", Criteria: "下载 TSX"})
	if e != nil || task.Creator != "planner" {
		t.Fatal(task, e)
	}
	task, e = a.teamAction("member", Request{Action: "claim", ID: task.ID, Owner: "planner"})
	if e != nil || task.Owner != "member" {
		t.Fatal(task, e)
	}
	if _, e = a.teamAction("planner", Request{Action: "queue", ID: task.ID}); e == nil {
		t.Fatal("non-owner queued work")
	}
	task.Versions = append(task.Versions, Draft{Body: "export default function Team(){}", Mode: "claude-code"})
	task.Status = "review"
	a.save(task)
	if _, e = a.teamAction("member", Request{Action: "approve", ID: task.ID, Version: 0}); e == nil {
		t.Fatal("old version approved")
	}
	task, e = a.teamAction("member", Request{Action: "reject", ID: task.ID, Version: 1, Feedback: "调整可读性"})
	if e != nil || task.Status != "queued" || len(task.Feedback) != 1 {
		t.Fatal(task, e)
	}
}
