package gitdesk

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestCreateUncertainResponse(t *testing.T) {
	const repo = "https://github.com/tester/review.git"
	const private = `{"private":true,"clone_url":"https://github.com/tester/review.git"}`
	for _, tt := range []struct {
		name    string
		exists  bool
		after   string
		success bool
	}{
		{"recover", false, private, true},
		{"existing", true, private, false},
		{"public", false, strings.Replace(private, "true", "false", 1), false},
		{"different", false, strings.Replace(private, "tester", "other", 1), false},
		{"unreadable", false, "{", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			posts := 0
			tr := roundTrip(func(r *http.Request) (*http.Response, error) {
				status, body := 200, `{"login":"tester"}`
				switch r.Method + " " + r.URL.Path {
				case "GET /user":
				case "GET /repos/tester/review":
					if posts == 0 && !tt.exists {
						status = 404
					}
					body = tt.after
				case "POST /user/repos":
					posts++
					status, body = 502, "gateway"
				default:
					t.Fatal("unexpected GitHub call")
				}
				return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
			})
			got, err := CreatePrivate(context.Background(), tr, "example", "tester", "review")
			if (err == nil) != tt.success || (tt.success && got != repo) || posts != 1 && !tt.exists || posts != 0 && tt.exists {
				t.Fatalf("%q %v, POSTs: %d", got, err, posts)
			}
		})
	}
}
