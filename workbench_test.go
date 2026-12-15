package main

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWorkbenchScope(t *testing.T) {
	a, e := newApp(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer a.db.Close()
	p := Project{ID: "demo", Name: "private", Creator: "owner", Private: true, Members: []string{"peer"}}
	l := lesson{Task: "source", Title: "validated", Version: 1, Revision: 2, Text: "reusable", Lane: "document"}
	if e = a.db.batch(
		statement{"INSERT INTO projects VALUES(?,?,?)", []string{p.ID, p.Name, asJSON(p)}},
		statement{"INSERT INTO lessons VALUES(?,?,?)", []string{l.Task, p.ID, asJSON(l)}},
		statement{"INSERT INTO lessons VALUES(?,?,?)", []string{"other", "default", asJSON(lesson{Text: "outside"})}},
	); e != nil {
		t.Fatal(e)
	}
	for _, task := range []Task{
		{ID: "source", ProjectID: p.ID, Owner: "owner", Status: "delivered"},
		{ID: "followup", ProjectID: p.ID, Owner: "owner", Status: "ready", Kit: []Source{{ID: l.name()}}},
		{ID: "external", ProjectID: "default", Owner: "owner", Status: "ready", Kit: []Source{{ID: l.name()}}},
		{ID: "remote", ProjectID: p.ID, Owner: "owner", Remote: true, Status: "ready"},
	} {
		a.board.update(task)
		if e = a.db.batch(workEntry(task, checkpoint{Progress: "private-" + task.ID, Draft: "never-include"})); e != nil {
			t.Fatal(e)
		}
	}
	for _, user := range []string{"owner", "peer", "outsider"} {
		rec := httptest.NewRecorder()
		a.workbenchAPI(rec, httptest.NewRequest("GET", "/api/workbench?project=demo", nil), user)
		body := rec.Body.String()
		if user == "outsider" {
			if rec.Code != 404 || strings.Contains(body, "reusable") {
				t.Fatal(body)
			}
			continue
		}
		var res workbench
		if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
			t.Fatal(err)
		}
		if rec.Code != 200 || len(res.Lessons) != 1 || len(res.Lessons[0].UsedBy) != 1 || res.Lessons[0].UsedBy[0] != "followup" || !strings.Contains(body, "reusable") || strings.Contains(body, "outside") || strings.Contains(body, "never-include") || strings.Contains(body, "private-remote") || strings.Contains(body, "private-external") {
			t.Fatal(body)
		}
		if (user == "owner") != strings.Contains(body, "private-followup") {
			t.Fatal(body)
		}
	}
}
