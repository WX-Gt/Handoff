package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWorkspaceOnlyForwardsAuthorization(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Method != "GET" || r.RequestURI != "/api/git/access?project=demo" || r.ContentLength != 0 || r.Header.Get("Cookie") != cookieName+"=session" || r.Header.Get("X-Handoff-Session") != "tag" {
			t.Error("workspace data sent to coordinator")
		}
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()
	h := gitHandler(srv.Client().Transport, srv.URL)
	for i, body := range []string{`{"action":"pick","root":"C:/private","projectId":"demo"}`, `{"action":"bind","ticket":"local-only","projectId":"demo"}`} {
		r := httptest.NewRequest("POST", "http://127.0.0.1:8771/api/local/workspace", strings.NewReader(body))
		r.Header.Set("Origin", "http://127.0.0.1:8771")
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Handoff-Session", "tag")
		r.AddCookie(&http.Cookie{Name: cookieName, Value: "session"})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != []int{400, 403}[i] || calls != i {
			t.Fatalf("status %d calls %d", w.Code, calls)
		}
	}
}
