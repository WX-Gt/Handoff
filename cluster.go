package main

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// The cluster listener is opt-in. Only provisioned devices can reach the login page.
func serveCluster(s *http.Server, dir, port string) error {
	ip := net.ParseIP(os.Getenv("HANDOFF_TEAM_IP"))
	if ip == nil || !ip.IsPrivate() {
		return errors.New("HANDOFF_TEAM_IP must be a private interface address")
	}
	pem, err := os.ReadFile(filepath.Join(dir, "ca.pem"))
	if err != nil {
		return err
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(pem) {
		return errors.New("invalid client CA")
	}
	s.Addr = net.JoinHostPort(ip.String(), port)
	s.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS13, ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: pool}
	s.IdleTimeout = 90 * time.Second
	s.ReadTimeout = 60 * time.Second
	return s.ListenAndServeTLS(filepath.Join(dir, "server.pem"), filepath.Join(dir, "server.key"))
}
