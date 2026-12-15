package main

import "testing"

func TestCreatorReview(t *testing.T) {
	t.Setenv("HANDOFF_REVIEW_BY_CREATOR", "1")
	a, e := newApp(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer a.db.Close()
	task, e := a.teamAction("发布人", Request{Action: "create", Lane: "document", Title: "验收", Criteria: "可复查"})
	if e != nil {
		t.Fatal(e)
	}
	task, e = a.teamAction("执行人", Request{Action: "claim", ID: task.ID})
	if e != nil {
		t.Fatal(e)
	}
	for v := 1; v <= 2; v++ {
		task, e = a.teamAction("执行人", Request{Action: "import-result", ID: task.ID, Report: task.returnMarker() + "\n报告"})
		if e != nil {
			t.Fatal(e)
		}
		for _, act := range []string{"approve", "reject"} {
			if _, err := a.teamAction("执行人", Request{Action: act, ID: task.ID, Version: v, Feedback: "退回"}); err == nil {
				t.Fatal("self review")
			}
		}
		act := "reject"
		if v == 2 {
			act = "approve"
		}
		task, e = a.teamAction("发布人", Request{Action: act, ID: task.ID, Version: v, Feedback: "增加明细"})
		if e != nil {
			t.Fatal(e)
		}
	}
	if task.Status != "delivered" {
		t.Fatal(task.Status)
	}
}
