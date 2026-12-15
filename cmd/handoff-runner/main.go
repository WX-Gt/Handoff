// handoff-runner is an outbound, project-scoped client. It has no listening
// socket and accepts no executable names, arguments or paths from the host.
package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"time"
	"unicode"

	"handoff.local/demo/internal/agentcli"
	"handoff.local/demo/internal/wire"
)

type client struct {
	http       *http.Client
	url, token string
}

func connect(address, pin string) (*client, error) {
	host, _, e := net.SplitHostPort(address)
	ip := net.ParseIP(host)
	hash, e2 := hex.DecodeString(pin)
	if e != nil || e2 != nil || len(hash) != 32 || (!ip.IsPrivate() && !ip.IsLoopback()) {
		return nil, errors.New("请核对宿主机内网地址与证书指纹")
	}
	// Trust exactly the ephemeral certificate confirmed in the host UI.
	cfg := &tls.Config{MinVersion: tls.VersionTLS13, InsecureSkipVerify: true, VerifyConnection: func(s tls.ConnectionState) error {
		if len(s.PeerCertificates) != 1 {
			return errors.New("证书不匹配")
		}
		leaf := s.PeerCertificates[0]
		v := sha256.Sum256(leaf.Raw)
		if !bytes.Equal(v[:], hash) {
			return errors.New("宿主机证书指纹已变化，请重新配对")
		}
		roots := x509.NewCertPool()
		roots.AddCert(leaf)
		_, err := leaf.Verify(x509.VerifyOptions{Roots: roots, DNSName: host})
		return err
	}}
	return &client{http: &http.Client{Transport: &http.Transport{TLSClientConfig: cfg}, Timeout: 170 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, url: "https://" + address + "/runner"}, nil
}
func (c *client) call(ctx context.Context, q wire.Request) (wire.Reply, error) {
	var out wire.Reply
	body, _ := json.Marshal(q)
	req, err := http.NewRequestWithContext(ctx, "POST", c.url, bytes.NewReader(body))
	if err != nil {
		return out, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.token)
	resp, err := c.http.Do(req)
	if err != nil {
		return out, err
	}
	defer resp.Body.Close()
	if err = json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&out); err != nil {
		return out, err
	}
	if out.Error != "" {
		return out, errors.New(out.Error)
	}
	if resp.StatusCode != 200 {
		return out, errors.New("服务器拒绝请求")
	}
	return out, nil
}

var args = map[string][]string{
	"codex":  {"exec", "--json", "--skip-git-repo-check", "--ephemeral", "--sandbox", "read-only", "-o"},
	"claude": {"-p", "--tools", "", "--no-session-persistence", "--output-format", "text"},
}

func (c *client) check(ctx context.Context, live bool, profile *wire.Profile) error {
	agents := map[string]agentcli.Check{}
	for _, id := range []string{"codex", "claude"} {
		status := agentcli.Probe(ctx, id, live, args[id])
		agents[id] = status
		fmt.Printf("%s · CLI %s · 登录 %s · 额度 %s\n", id, status.CLI, status.Login, status.Quota)
	}
	_, e := c.call(ctx, wire.Request{Action: "heartbeat", Agents: agents, Profile: profile})
	return e
}
func (c *client) run(ctx context.Context, job wire.Job, wait time.Duration) error {
	if job.State == "open" {
		if _, err := c.call(ctx, wire.Request{Action: "claim", ID: job.ID}); err != nil {
			return err
		}
		fmt.Println("已认领", job.ID)
	}
	deadline := time.Now().Add(wait)
	var res wire.Reply
	for {
		r, e := c.call(ctx, wire.Request{Action: "start", ID: job.ID})
		if e == nil {
			res = r
			break
		}
		if !strings.HasPrefix(e.Error(), "等待宿主机授权") || time.Now().After(deadline) {
			return e
		}
		fmt.Println("等待宿主机授权", job.ID)
		time.Sleep(5 * time.Second)
	}
	send := func(stage string) {
		fmt.Println(stage)
		_, _ = c.call(ctx, wire.Request{Action: "progress", ID: job.ID, Lease: res.Lease, Stage: stage})
	}
	var raw []byte
	dir, err := os.MkdirTemp("", "handoff-runner-")
	if err == nil {
		defer os.RemoveAll(dir)
		send("generating")
		limited, cancel := context.WithTimeout(ctx, 12*time.Minute)
		defer cancel()
		run := agentcli.RunCodex
		if job.Agent == "claude" {
			run = agentcli.RunClaude
		}
		if job.Agent != res.Agent || args[job.Agent] == nil || !strings.HasPrefix(res.Prompt, "HANDOFF_WORKSPACE "+job.Mode+"\n") {
			err = errors.New("任务信息不一致")
		} else {
			raw, err = run(limited, dir, args[job.Agent], strings.NewReader(res.Prompt), func(s string) { fmt.Println(s) })
		}
	}
	send("returning")
	if len(raw) > 1<<20 {
		err = errors.New("候选超过 1 MiB")
	}
	if err != nil {
		raw = nil
		fmt.Fprintln(os.Stderr, err)
	}
	reply, e := c.call(ctx, wire.Request{Action: "finish", ID: job.ID, Lease: res.Lease, Output: string(raw), Failed: err != nil})
	if e == nil {
		fmt.Println(job.ID, reply.State, "已回传，等待发布人验收")
	}
	return e
}
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, s)
}
func start() error {
	address := flag.String("server", "", "宿主机 IP:端口")
	pin := flag.String("pin", "", "宿主机证书 SHA-256")
	task := flag.String("task", "", "只认领并执行指定任务 ID")
	wait := flag.Duration("wait", 0, "等待文件授权的最长时间，如 5m")
	skills := flag.String("skills", "", "更新专长，需同时填写可用时间和任务上限")
	availability := flag.String("available", "", "可用时间，含时区")
	capacity := flag.Int("capacity", 0, "可并行任务数")
	live := flag.Bool("live", false, "启动时对已登录的 Agent 发送测试请求，可能消耗额度")
	hostname, _ := os.Hostname()
	name := flag.String("device", hostname, "展示的设备名称")
	flag.Parse()
	c, err := connect(*address, *pin)
	if err != nil {
		return err
	}
	scanner := bufio.NewScanner(os.Stdin)
	fmt.Println("请输入本人在「成员与设备」生成的一次性登录码")
	if !scanner.Scan() {
		return errors.New("需要登录码")
	}
	c.token = strings.TrimSpace(scanner.Text())
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r, err := c.call(ctx, wire.Request{Action: "login", Device: *name})
	if err != nil {
		return err
	}
	c.token = r.Token
	defer func() {
		short, stop := context.WithTimeout(ctx, 4*time.Second)
		defer stop()
		c.call(short, wire.Request{Action: "logout"})
	}()
	fmt.Println("已登录", clean(r.Member), "· 项目", clean(r.Project))
	go func() {
		tick := time.NewTicker(15 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				short, stop := context.WithTimeout(ctx, 10*time.Second)
				_, e := c.call(short, wire.Request{Action: "heartbeat"})
				stop()
				if e != nil {
					fmt.Fprintln(os.Stderr, "心跳失败", e)
				}
			}
		}
	}()
	var profile *wire.Profile
	if *skills != "" || *availability != "" || *capacity != 0 {
		if *skills == "" || *availability == "" || *capacity < 1 {
			return errors.New("更新档案时请同时提供 -skills、-available 和 -capacity")
		}
		profile = &wire.Profile{Skills: *skills, Availability: *availability, Capacity: *capacity}
	}
	if e := c.check(ctx, *live, profile); e != nil {
		return e
	}
	for {
		list, e := c.call(ctx, wire.Request{Action: "list"})
		if e != nil {
			return e
		}
		choices := map[string]wire.Job{}
		for i, j := range list.Jobs {
			fmt.Printf("%d · %s · %s · %s · %s · %s · 发布人 %s\n", i+1, j.ID, j.State, j.Agent, j.Mode, clean(j.Title), clean(j.Creator))
			choices[j.ID] = j
			choices[fmt.Sprint(i+1)] = j
		}
		if *task != "" {
			j, ok := choices[*task]
			if !ok || j.ID != *task {
				return errors.New("指定任务不在可执行列表")
			}
			return c.run(ctx, j, *wait)
		}
		fmt.Println("输入 claim 编号 认领，run 编号 认领并执行，回车刷新，check 检测，quit 退出")
		if !scanner.Scan() {
			return scanner.Err()
		}
		fields := strings.Fields(scanner.Text())
		if len(fields) == 0 {
			continue
		}
		if fields[0] == "quit" {
			return nil
		}
		if fields[0] == "check" {
			if e = c.check(ctx, false, nil); e != nil {
				return e
			}
			continue
		}
		if len(fields) != 2 || choices[fields[1]].ID == "" {
			fmt.Println("请核对命令和任务编号")
			continue
		}
		job := choices[fields[1]]
		switch fields[0] {
		case "claim":
			_, e = c.call(ctx, wire.Request{Action: "claim", ID: job.ID})
		case "run":
			e = c.run(ctx, job, *wait)
			if e == nil {
				e = c.check(ctx, false, nil)
			}
		default:
			fmt.Println("不支持的操作")
		}
		if e != nil {
			fmt.Fprintln(os.Stderr, e)
		}
	}
}
func main() {
	if err := start(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
