package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGitAccessOnEveryAction(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Method != "GET" || r.RequestURI != "/api/git/access?project=demo" || r.Header.Get("Cookie") != cookieName+"=session" || r.Header.Get("X-Handoff-Session") != "tag" || r.ContentLength != 0 {
			t.Error("authorization request forwarded extra data or missed the session")
		}
		switch calls {
		case 1:
			w.Write([]byte(`{"user":"owner","project":"demo","sessionTag":"tag"}`))
		case 2:
			w.Write([]byte(`{"user":"owner","project":"wrong","sessionTag":"tag"}`))
		case 3:
			w.Write([]byte(`{"user":"owner","project":"demo","sessionTag":"other"}`))
		default:
			w.WriteHeader(403)
		}
	}))
	defer srv.Close()
	h := gitHandler(srv.Client().Transport, srv.URL)
	for i, want := range []int{403, 200, 403, 403, 403} {
		r := httptest.NewRequest("POST", "http://127.0.0.1:8771/api/git", strings.NewReader(`{"projectId":"demo","action":"status","root":"private-path","message":"local-only"}`))
		if i > 0 {
			r.Header.Set("Origin", "http://127.0.0.1:8771")
		}
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Handoff-Session", "tag")
		r.AddCookie(&http.Cookie{Name: cookieName, Value: "session"})
		r.AddCookie(&http.Cookie{Name: "other", Value: "private"})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want || calls != i {
			t.Fatalf("step %d: status %d, authorization calls %d", i, w.Code, calls)
		}
	}
}
