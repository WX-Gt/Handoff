package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestProjectPlanningLifecycle(t *testing.T) {
	a, _ := accessFixture(t)
	a.solo = false
	p, e := a.saveProject("owner", Project{Name: "规划测试", Private: true, Members: []string{"bob"}, Goal: "借阅接口和前端页面", Memory: "hidden memory", Architecture: "模块化架构"})
	if e != nil {
		t.Fatal(e)
	}
	c, writes, err := a.executionWrites(p, executionProfile{Resources: []executionResource{{Kind: "source", Path: "app.go"}}}, map[string]string{"app.go": "// selected source\npackage demo"})
	if err != nil || a.db.batch(writes...) != nil {
		t.Fatal("fixture", err)
	}
	q := planningRequest{ProjectID: p.ID, Revision: p.Revision, Action: "preview", Engine: "local"}
	call := func(user string, want int, via bool) string {
		t.Helper()
		const origin = "http://127.0.0.1:8771"
		r := httptest.NewRequest("POST", origin+"/api/planning", strings.NewReader(asJSON(q)))
		r.Header.Set("Origin", origin)
		r.Header.Set("Content-Type", "application/json")
		if via {
			r.Header.Set("X-Handoff-Session", digest("handoff-tab:"+user))
		}
		r.AddCookie(&http.Cookie{Name: a.cookieName(), Value: user})
		w := httptest.NewRecorder()
		a.teamHandler().ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s expected %d got %d: %s", q.Action, want, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	send := func(n int) string { t.Helper(); return call("owner", n, true) }
	call("owner", 403, false)
	call("bob", 403, true)
	call("eve", 403, true)
	raw := send(200)
	if strings.Contains(raw, "hidden memory") || strings.Contains(raw, "selected source") || !strings.Contains(raw, "模块化架构") {
		t.Fatal(raw)
	}
	q.Files = []string{"../app.go"}
	send(400)
	q.Files = []string{"app.go"}
	q.Memory = true
	raw = send(200)
	if !strings.Contains(raw, "selected source") || !strings.Contains(raw, "hidden memory") {
		t.Fatal(raw)
	}
	var preview struct{ Base string }
	json.Unmarshal([]byte(raw), &preview)
	q.Base = preview.Base
	q.Action = "generate"
	var d blueprint
	if json.Unmarshal([]byte(send(200)), &d) != nil || len(d.Jobs) != 4 {
		t.Fatal(d)
	}
	q.Engine = "external"
	q.Reply = asJSON(d)
	send(200)
	q.Reply = strings.Replace(q.Reply, `"jobs":`, `"action":"publish","jobs":`, 1)
	send(400)
	q.Reply = ""
	q.Action = "accept"
	q.Draft = d
	q.Base = "outdated"
	send(409)
	q.Base = preview.Base
	q.Draft.Jobs[0].Needs = []string{"T2"}
	send(400)
	q.Draft.Jobs[0].Needs = nil
	q.Draft.Risks = "password=supersecret"
	send(400)
	q.Draft.Risks = "需确认验收人"
	if old, _ := a.project(p.ID); old.Revision != 1 {
		t.Fatal("preview modified project")
	}
	var pool planPool
	if json.Unmarshal([]byte(send(200)), &pool) != nil || pool.Revision != 2 || len(pool.IDs) != 4 {
		t.Fatal(pool)
	}
	send(409)
	if persisted, e := a.planPool(p.ID); e != nil || persisted.ID != pool.ID {
		t.Fatal("pool not persisted")
	}
	q = planningRequest{Action: "publish", ProjectID: p.ID, Revision: 2, Pool: pool.ID, Keys: []string{"T1", "T2"}}
	send(409)
	if _, err := a.get(pool.IDs["T1"]); err == nil {
		t.Fatal("partial batch")
	}
	q.Keys = []string{"T1"}
	call("bob", 403, true)
	send(200)
	send(200)
	one, err := a.get(pool.IDs["T1"])
	if err != nil || one.Status != "open" || one.Agent != "external" || one.Execution.Version != c.Version {
		t.Fatal(one, err)
	}
	q.Keys = []string{"T2", "T3"}
	send(409)
	one.Status = "delivered"
	one.WorkMode = developMode
	one.Versions = []Draft{{Body: "approved evidence"}}
	if _, err = a.save(one); err != nil {
		t.Fatal(err)
	}
	send(409)
	one.MergedAt = "merged"
	if _, err = a.save(one); err != nil {
		t.Fatal(err)
	}
	send(200)
	two, err := a.action(Request{ID: pool.IDs["T2"], Action: "claim", Actor: "bob", Owner: "bob", member: "bob"})
	if err != nil || !strings.Contains(asJSON(two.Kit), "approved evidence") {
		t.Fatalf("missing dependency evidence: %v %s", err, asJSON(two.Kit))
	}
	updated, _ := a.project(p.ID)
	updated.Now = "变更规划"
	if _, err = a.saveProject("owner", updated); err != nil {
		t.Fatal(err)
	}
	q.Revision = 3
	q.Action = "reconfirm"
	call("bob", 403, true)
	send(200)
	q.Action = "publish"
	send(200)
	q.Action = "reconfirm"
	send(409)
}

func TestPlanningReplyValidation(t *testing.T) {
	d := localPlan(Project{Name: "X", Goal: "接口"}, "abc", "")
	if _, err := parseBlueprint(asJSON(d), "abc"); err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(*plannedJob){
		func(j *plannedJob) { j.Needs = []string{"T1", "T1"} },
		func(j *plannedJob) { j.Needs = []string{"unknown"} },
		func(j *plannedJob) { j.Agent = "custom" },
		func(j *plannedJob) { j.Phase = "earlier" },
		func(j *plannedJob) { j.Key = "T1" },
		func(j *plannedJob) { j.Criteria = "" },
	} {
		x := d.Jobs[1]
		change(&d.Jobs[1])
		if _, err := parseBlueprint(asJSON(d), "abc"); err == nil {
			t.Fatal("accepted invalid task")
		}
		d.Jobs[1] = x
	}
}
