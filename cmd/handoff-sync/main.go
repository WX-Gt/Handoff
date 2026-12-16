// handoff-sync mirrors one assigned task. GitHub transfers are separate,
// explicitly invoked operations and never start an Agent.
package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"crypto/tls"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"handoff.local/demo/internal/wire"
	"io"
	"maps"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type client struct {
	http         *http.Client
	address, key string
}

func (c *client) send(q wire.SyncRequest) (wire.SyncReply, error) {
	var out wire.SyncReply
	b, err := json.Marshal(q)
	if err != nil {
		return out, err
	}
	req, err := http.NewRequest("POST", c.address, bytes.NewReader(b))
	if err != nil {
		return out, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.key)
	r, err := c.http.Do(req)
	if err != nil {
		return out, err
	}
	defer r.Body.Close()
	if err = json.NewDecoder(io.LimitReader(r.Body, 64<<20)).Decode(&out); err != nil {
		return out, err
	}
	if r.StatusCode == 403 {
		return out, errRevoked
	}
	if r.StatusCode != 200 {
		return out, errors.New(out.Error)
	}
	return out, nil
}

var errRevoked = errors.New("本设备已失去写入权，请检查原机。未同步的文件保留在本目录")

func run() error {
	addr := flag.String("server", "", "内网地址")
	pin := flag.String("pin", "", "原机证书 SHA-256")
	publish := flag.String("publish", "", "从当前仓库向 GitHub HTTPS 地址推送交接快照")
	restore := flag.String("restore", "", "从 GitHub HTTPS 地址恢复到独立工作目录")
	commit := flag.String("commit", "", "要恢复的交接提交号")
	flag.Parse()
	if *publish != "" || *restore != "" || *commit != "" {
		if *addr != "" || *pin != "" || flag.NArg() != 0 || *publish != "" && (*restore != "" || *commit != "") {
			return errors.New("请分别运行 GitHub 推送、恢复或内网同步命令")
		}
		if *publish != "" {
			return gitDir(".").publish(*publish, os.Stdin, os.Stdout)
		}
		path, err := restoreGitHub(".", *restore, *commit)
		if err == nil {
			fmt.Printf("已核对提交 %s\n项目工作目录：%s\n请按任务授权范围交给 Agent。\n", *commit, path)
		}
		return err
	}
	host, _, e := net.SplitHostPort(*addr)
	ip := net.ParseIP(host)
	if e != nil || !ip.IsLoopback() && !ip.IsPrivate() || len(*pin) != 64 {
		return errors.New("请使用原机给出的命令")
	}
	// The self-signed certificate is verified against the full SHA-256 pin
	// supplied via the original workbench, before any pairing secret is sent.
	tr := &http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS13, InsecureSkipVerify: true, VerifyConnection: func(state tls.ConnectionState) error {
		if len(state.PeerCertificates) != 1 || fmt.Sprintf("%x", sha256.Sum256(state.PeerCertificates[0].Raw)) != *pin {
			return errors.New("原机证书不匹配")
		}
		return nil
	}}}
	defer tr.CloseIdleConnections()
	fmt.Println("输入一次性配对码")
	code, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	c := client{&http.Client{Timeout: 45 * time.Second, Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, "https://" + *addr + "/sync", strings.TrimSpace(code)}
	init, e := c.send(wire.SyncRequest{Action: "pair"})
	if e != nil {
		return e
	}
	c.key = init.Token
	dir, e := os.MkdirTemp(".", "handoff-")
	if e != nil {
		return e
	}
	root, e := os.OpenRoot(dir)
	if e != nil {
		return e
	}
	defer root.Close()
	if e = wire.Materialize(root, init.Files); e != nil {
		return e
	}
	last := map[string]string{}
	for _, name := range init.Writable {
		last[name] = init.Files[name]
	}
	path, e := filepath.Abs(filepath.Join(dir, "TASK.md"))
	if e != nil {
		return e
	}
	fmt.Printf("请读取「%s」，先在 DRAFT.md 提出方案并暂停。收到认领人确认的执行提示词后再执行，更新 PROGRESS.md 并按约定填写 RESULT.md，等认领人确认送审。\n", path)
	fmt.Println("请保持本窗口运行。只同步进度、草稿、结果和授权修改的附件。")
	seq := init.Seq
	var pending map[string]string
	var ping time.Time
	for range time.Tick(3 * time.Second) {
		if pending == nil {
			files, e := wire.Load(root, init.Writable)
			if e != nil {
				fmt.Println("等待修复", e)
				continue
			}
			if !maps.Equal(last, files) {
				pending = files
			}
		}
		if pending == nil && time.Since(ping) < 12*time.Second {
			continue
		}
		q := wire.SyncRequest{Action: "ping", Seq: seq}
		if pending != nil {
			q.Action = "push"
			q.Files = pending
		}
		reply, e := c.send(q)
		if errors.Is(e, errRevoked) {
			return e
		}
		if e != nil {
			if reply.Error != "" {
				pending = nil
				fmt.Println("未写入，请修正文件", e)
			} else {
				fmt.Println("连接中断，将自动重试", e)
			}
			continue
		}
		ping = time.Now()
		if reply.Done {
			fmt.Println("已回交，等待验收")
			return nil
		}
		if pending != nil {
			last = pending
			pending = nil
			seq = reply.Seq
			fmt.Println("已同步检查点", seq)
		}
	}
	return nil
}
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
