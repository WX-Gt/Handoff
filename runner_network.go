package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"os"
	"time"
)

// A separate TLS listener exposes only the runner protocol. The web UI,
// registration, cookies and the personal workspace stay on loopback.
func (a *App) startRunners() {
	address := os.Getenv("HANDOFF_RUNNER_ADDR")
	if address == "" || a.solo {
		return
	}
	listener, err := a.runnerListener(address)
	if err != nil {
		fmt.Println("Runner 未启动", err)
		return
	}
	srv := http.Server{Handler: http.HandlerFunc(a.runnerAPI), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 3 * time.Minute, IdleTimeout: 45 * time.Second, MaxHeaderBytes: 8192}
	go func() {
		if e := srv.Serve(listener); e != nil {
			fmt.Println("Runner 已停止", e)
		}
	}()
	go func() {
		for now := range time.Tick(10 * time.Second) {
			a.mu.Lock()
			a.sweepRunners(now)
			a.mu.Unlock()
		}
	}()
}
func (a *App) runnerListener(address string) (net.Listener, error) {
	if a.solo {
		return nil, fmt.Errorf("个人模式不支持成员设备")
	}
	l, pin, err := privateTLS(address)
	if err != nil {
		return nil, err
	}
	a.runners = runnerHub{Address: l.Addr().String(), Pin: pin, codes: map[string]invitation{}, devices: map[string]*device{}, runs: map[string]*lease{}}
	return l, nil
}

func privateTLS(address string) (net.Listener, string, error) {
	host, _, err := net.SplitHostPort(address)
	ip := net.ParseIP(host)
	if err != nil || (!ip.IsPrivate() && !ip.IsLoopback()) {
		return nil, "", fmt.Errorf("请指定内网网卡 IP 和端口")
	}
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, "", err
	}
	now := time.Now()
	c := &x509.Certificate{SerialNumber: big.NewInt(now.UnixNano()), NotBefore: now.Add(-time.Minute), NotAfter: now.AddDate(1, 0, 0), IPAddresses: []net.IP{ip}, KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, c, c, pub, key)
	if err != nil {
		return nil, "", err
	}
	l, err := tls.Listen("tcp", address, &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}})
	if err != nil {
		return nil, "", err
	}
	return l, digest(string(der)), nil
}
