// Handoff client exposes the authenticated cluster on a loopback-only origin.
package main

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"handoff.local/demo/internal/gitdesk"
	"handoff.local/demo/internal/localworkspace"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"
)

const cookieName = "handoff_cluster"

func main() {
	server := flag.String("server", "", "HTTPS cluster origin")
	port := flag.Int("port", 8771, "local loopback port")
	open := flag.Bool("open", false, "sign in using JSON on stdin and open Edge")
	project := flag.String("project", "", "initial project")
	flag.Parse()
	if *port < 1 || *port > 65535 {
		log.Fatal("invalid local port")
	}
	local := fmt.Sprintf("127.0.0.1:%d", *port)
	target, err := url.Parse(*server)
	if err != nil || target.Scheme != "https" || target.Host == "" || target.User != nil || target.Path != "" || target.RawQuery != "" || target.Fragment != "" {
		log.Fatal("invalid cluster origin")
	}
	pair, err := tls.LoadX509KeyPair("client.pem", "client.key")
	if err != nil {
		log.Fatal(err)
	}
	pem, err := os.ReadFile("ca.pem")
	if err != nil {
		log.Fatal(err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(pem) {
		log.Fatal("invalid server CA")
	}
	tr := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, Certificates: []tls.Certificate{pair}, MinVersion: tls.VersionTLS13}, TLSHandshakeTimeout: 10 * time.Second, ResponseHeaderTimeout: 3 * time.Minute, IdleConnTimeout: time.Minute}
	if *open {
		if err := launch(tr, *server, *project, local); err != nil {
			log.Fatal(err)
		}
		return
	}
	proxy := &httputil.ReverseProxy{Transport: tr, Rewrite: func(r *httputil.ProxyRequest) {
		r.SetURL(target)
		r.Out.Host = local
		r.Out.Header.Del("Cookie")
		if c, err := r.In.Cookie(cookieName); err == nil {
			r.Out.AddCookie(c)
		}
	}}
	localGit := gitHandler(tr, *server)
	localPlanner := devicePlanner(tr, *server)
	var base string
	if home, e := os.UserConfigDir(); e == nil && filepath.IsAbs(home) {
		base = filepath.Join(home, "Handoff", "Transfers")
	}
	handoffs := deviceHandoff(tr, *server, base)
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != local || r.URL.IsAbs() || r.Method == "CONNECT" || r.Header.Get("Sec-Fetch-Site") == "cross-site" && r.Header.Get("Sec-Fetch-Mode") != "navigate" {
			http.Error(w, "local requests only", http.StatusForbidden)
			return
		}
		w.Header().Set("X-Frame-Options", "DENY")
		if r.URL.Path == "/api/local/handoff" {
			handoffs.ServeHTTP(w, r)
			return
		}
		if r.URL.Path == "/api/local/planning" {
			localPlanner.ServeHTTP(w, r)
			return
		}
		if r.URL.Path == "/api/git" || r.URL.Path == "/api/local/workspace" {
			localGit.ServeHTTP(w, r)
			return
		}
		proxy.ServeHTTP(w, r)
	})
	s := http.Server{Addr: local, Handler: handler, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: time.Minute}
	log.Fatal(s.ListenAndServe())
}

// Only the project ID and session travel to the coordinator. Commands, checkout
// paths, diffs and GitHub credentials stay on the Windows device.
func gitHandler(tr http.RoundTripper, server string) http.Handler {
	desk := gitdesk.New("cluster:" + server)
	desk.Hints = "git-folders"
	workspace := localworkspace.New("cluster:" + server)
	client := &http.Client{Transport: tr, Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		serve := desk.Serve
		if r.URL.Path == "/api/local/workspace" {
			serve = workspace.Serve
		}
		serve(w, r, func(id string) (string, string) {
			cookie, err := r.Cookie(cookieName)
			if err != nil || r.Header.Get("Content-Type") != "application/json" {
				return "", ""
			}
			req, err := http.NewRequestWithContext(r.Context(), "GET", server+"/api/git/access?project="+url.QueryEscape(id), nil)
			if err != nil {
				return "", ""
			}
			req.AddCookie(cookie)
			req.Header.Set("X-Handoff-Session", r.Header.Get("X-Handoff-Session"))
			res, err := client.Do(req)
			if err != nil {
				return "", ""
			}
			defer res.Body.Close()
			var access struct{ User, Project, SessionTag string }
			if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 4096)).Decode(&access) != nil || access.Project != id {
				return "", ""
			}
			return access.User, access.SessionTag
		})
	})
}

// A short-lived loopback redirect delivers only the session cookie to Edge.
// The account password and the cookie never appear in the browser URL.
func launch(tr http.RoundTripper, server, project, local string) error {
	client := http.Client{Transport: tr, Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Post(server+"/api/login", "application/json", io.LimitReader(os.Stdin, 4096))
	if err != nil {
		return err
	}
	defer res.Body.Close()
	var cookie *http.Cookie
	for _, c := range res.Cookies() {
		if c.Name == cookieName {
			cookie = c
		}
	}
	if res.StatusCode != 200 || cookie == nil {
		return errors.New("sign-in failed")
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer l.Close()
	var key [32]byte
	if _, err = rand.Read(key[:]); err != nil {
		return err
	}
	path := "/" + hex.EncodeToString(key[:])
	used := make(chan struct{})
	var once sync.Once
	s := http.Server{ReadHeaderTimeout: 4 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != l.Addr().String() || r.Method != "GET" || r.URL.Path != path {
			http.NotFound(w, r)
			return
		}
		ok := false
		once.Do(func() { ok = true; defer close(used) })
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		http.SetCookie(w, cookie)
		dest := "http://" + local + "/"
		if project != "" {
			dest += "?project=" + url.QueryEscape(project)
		}
		http.Redirect(w, r, dest, http.StatusSeeOther)
	})}
	done := make(chan error, 1)
	go func() { done <- s.Serve(l) }()
	edge := filepath.Join(os.Getenv("ProgramFiles(x86)"), "Microsoft", "Edge", "Application", "msedge.exe")
	if _, err = os.Stat(edge); err != nil {
		edge = filepath.Join(os.Getenv("ProgramFiles"), "Microsoft", "Edge", "Application", "msedge.exe")
	}
	profile := filepath.Join(os.Getenv("LOCALAPPDATA"), "Handoff", "PracticeEdge")
	if err := exec.Command(edge, "--no-first-run", "--user-data-dir="+profile, "--app=http://"+l.Addr().String()+path).Start(); err != nil {
		return err
	}
	select {
	case <-used:
		// Wait until the redirect has been flushed.
		return s.Shutdown(context.Background())
	case err := <-done:
		return err
	case <-time.After(time.Minute):
		return fmt.Errorf("browser sign-in timed out")
	}
}
