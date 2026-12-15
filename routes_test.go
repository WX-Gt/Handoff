package main

import "testing"

func TestAssignmentKit(t *testing.T) {
	t.Setenv("HANDOFF_MEMORY", "local")
	a, e := newApp(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer a.db.Close()
	for _, lane := range []string{"backend", "frontend"} {
		job, e := a.teamAction("planner", Request{Action: "create", Title: "统计", Criteria: "按状态计数", Lane: lane})
		if e != nil {
			t.Fatal(e)
		}
		job, e = a.teamAction("member", Request{Action: "claim", ID: job.ID, Executor: "spoof"})
		if e != nil {
			t.Fatal(e)
		}
		want := ""
		if job.Account != want || len(job.Kit) < 2 || job.Kit[1].ID != "BOARD-02" {
			t.Fatal(job)
		}
		stored, _ := a.get(job.ID)
		if stored.Account != want || len(stored.Kit) != len(job.Kit) {
			t.Fatal("lost claim snapshot")
		}
	}
}
