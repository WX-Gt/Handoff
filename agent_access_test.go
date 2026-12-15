package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestExternalTaskScope(t *testing.T) {
	a, e := newApp(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer a.db.Close()
	a.teamInit()
	t.Setenv("HANDOFF_MEMORY", "local")
	mk := func() Task {
		x, _ := a.teamAction("publisher", Request{Action: "create", Lane: "document", Title: "订单导出", Criteria: "权限"})
		x, e = a.teamAction("member", Request{Action: "claim", ID: x.ID})
		if e != nil {
			t.Fatal(e)
		}
		return x
	}
	x, y := mk(), mk()
	h := a.teamHandler()
	a.db.query("INSERT INTO sessions VALUES('member-cookie','member',unixepoch()+100)")
	a.db.query("INSERT INTO sessions VALUES('other-cookie','other',unixepoch()+100)")
	req := func(path, data, cookie, tok string, status int) map[string]any {
		t.Helper()
		method := "GET"
		if data != "" {
			method = "POST"
		}
		r := httptest.NewRequest(method, path, strings.NewReader(data))
		r.Header.Set("Content-Type", "application/json")
		if cookie != "" {
			r.AddCookie(&http.Cookie{Name: "handoff_team", Value: cookie})
		}
		if tok != "" {
			r.Header.Set("Authorization", "Bearer "+tok)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body.String())
		}
		var d map[string]any
		json.Unmarshal(w.Body.Bytes(), &d)
		return d
	}
	issue := fmt.Sprintf("{\"id\":%q,\"action\":\"issue\"}", x.ID)
	req("/api/grant", issue, "other-cookie", "", 403)
	k := req("/api/grant", issue, "member-cookie", "", 200)["token"].(string)
	url := "/api/agent/" + x.ID
	req(url, "", "", k, 200)
	req("/api/agent/"+y.ID, "", "", k, 403)
	req("/api/board", "", "", k, 401)
	req(url+"?memory=下载", "", "", k, 200)
	p := `{"action":"proposal","base":0,"key":"proposal01","text":"先整理需求"}`
	req(url, p, "", k, 200)
	req(url, `{"action":"approve","base":0,"key":"forbid001","text":"x"}`, "", k, 403)
	d := `{"action":"document-draft","base":0,"key":"deliver01","text":"v1"}`
	req(url, d, "", k, 200)
	if req(url, d, "", k, 200)["duplicate"] != true {
		t.Fatal("duplicate")
	}
	req(url, strings.Replace(d, "v1", "changed", 1), "", k, 409)
	saved, err := a.get(x.ID)
	if err != nil {
		t.Fatal(err)
	}
	log := historyOf(t, saved, "published", "claimed", "imported")
	raw, _ := json.Marshal(saved.Events)
	if log[2].Source != "agent-api" || log[2].Actor != "外部 Agent" || log[2].Version != 1 ||
		strings.Contains(string(raw), k) || strings.Contains(string(raw), "deliver01") || strings.Contains(string(raw), "member-cookie") {
		t.Fatal("agent receipt leaked or was misattributed")
	}
	a.teamAction("member", Request{Action: "reject", ID: x.ID, Version: 1, Feedback: "补异常"})
	req(url, strings.Replace(d, "deliver01", "deliver02", 1), "", k, 409)
	k2 := req("/api/grant", issue, "member-cookie", "", 200)["token"].(string)
	req(url, "", "", k, 403)
	a.db.query("UPDATE agent_tokens SET expires=0 WHERE task=?", x.ID)
	req(url, "", "", k2, 403)
	k3 := req("/api/grant", issue, "member-cookie", "", 200)["token"].(string)
	req("/api/grant", strings.Replace(issue, "issue", "revoke", 1), "member-cookie", "", 200)
	req(url, "", "", k3, 403)
}
