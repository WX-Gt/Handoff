// Local test double for the two CLI protocols. No credentials or network needed.
package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"time"
)

func main() {
	switch os.Args[1] {
	case "run":
		all := strings.Join(os.Args, " ")
		for _, flag := range []string{"--pull=never", "--network=none", "--read-only", "--cap-drop=ALL", "target=/src,readonly"} {
			if !strings.Contains(all, flag) {
				os.Exit(1)
			}
		}
		if !strings.HasSuffix(all, "go test ./...") && !strings.HasSuffix(all, "node --test") {
			os.Exit(1)
		}
		return
	case "--version":
		fmt.Println("test 1.2.3 secret")
		return
	case "auth":
		if os.Getenv("FAKE_CHECK_MODE") == "logout" {
			fmt.Println(`{"loggedIn":false}`)
			os.Exit(1)
		}
		fmt.Println(`{"loggedIn":true,"email":"secret"}`)
		return
	case "login":
		if os.Getenv("FAKE_CHECK_MODE") == "logout" {
			fmt.Fprintln(os.Stderr, "Not logged in")
			os.Exit(1)
		}
		fmt.Fprintln(os.Stderr, "Logged in secret")
		return
	case "app-server":
		scanner := bufio.NewScanner(os.Stdin)
		if !scanner.Scan() || !strings.Contains(scanner.Text(), "initialize") {
			os.Exit(1)
		}
		fmt.Println(`{"id":1,"result":{}}`)
		if !scanner.Scan() || !scanner.Scan() || !strings.Contains(scanner.Text(), "account/rateLimits/read") {
			os.Exit(1)
		}
		fmt.Println(`{"id":2,"result":{"rateLimitsByLimitId":{"codex":{"primary":{"windowDurationMins":300,"usedPercent":25},"secondary":{"windowDurationMins":10080,"usedPercent":0}}}}}`)
		return
	}
	data, err := io.ReadAll(os.Stdin)
	if err != nil {
		panic(err)
	}
	input := string(data)
	if strings.HasPrefix(input, "HANDOFF_PROJECT_PLAN\n") {
		switch os.Getenv("FAKE_PLANNER_FAILURE") {
		case "timeout":
			fmt.Println(`{"type":"error","message":"Reconnecting... 2/5 (request timed out) private-sentinel"}`)
			fmt.Println(`{"type":"turn.failed","error":{"message":"request timed out"}}`)
			os.Exit(1)
		case "login":
			fmt.Fprintln(os.Stderr, "Not logged in. Run codex login. private-sentinel")
			os.Exit(1)
		case "quota":
			fmt.Println(`{"type":"turn.failed","error":{"message":"You've hit your usage limit. private-sentinel"}}`)
			os.Exit(1)
		case "empty":
			os.WriteFile(os.Args[len(os.Args)-2], nil, 0600)
			return
		case "recover":
			fmt.Println(`{"type":"error","message":"Reconnecting... 2/5 (request timed out)"}`)
		}
		base := regexp.MustCompile(`"base":"([0-9a-f]{24})"`).FindStringSubmatch(input)
		if len(base) != 2 || !strings.Contains(input, "规划演练") {
			os.Exit(1)
		}
		result := fmt.Sprintf(`{"base":"%s","goal":"图书管理","requirements":"借阅与归还","architecture":"前后端分层","memory":"接口优先","now":"- 借阅合同","next":"- 验证接口","later":"- 灰度","risks":"权限边界","jobs":[{"key":"T1","title":"借阅合同","phase":"now","lane":"document","agent":"external","role":"产品","effort":"半天","needs":[],"criteria":"列出案例"}]}`, base[1])
		if os.Args[1] == "exec" {
			if os.WriteFile(os.Args[len(os.Args)-2], []byte(result), 0600) != nil {
				os.Exit(1)
			}
		} else {
			fmt.Print(result)
		}
		return
	}
	if strings.HasPrefix(input, "HANDOFF_ROADMAP_DRAFT\n") {
		base := regexp.MustCompile(`"base":"([0-9a-f]{24})"`).FindStringSubmatch(input)
		if len(base) != 2 || !strings.Contains(input, "交接文件样例") || !strings.Contains(input, "验证经验召回") {
			os.Exit(1)
		}
		result := fmt.Sprintf(`{"base":"%s","changes":[{"phase":"now","reason":"仍有经验召回任务","content":"- 完成经验召回验证"},{"phase":"later","reason":"交付文件已验收","content":"- 复盘交付文件"}]}`, base[1])
		if os.Args[1] == "exec" {
			if err := os.WriteFile(os.Args[len(os.Args)-2], []byte(result), 0600); err != nil {
				panic(err)
			}
		} else {
			fmt.Print(result)
		}
		return
	}
	if strings.HasPrefix(input, "HANDOFF_TASK_DRAFT\n") {
		if strings.Contains(input, "QA_TOKEN") || !strings.Contains(input, "搜索") {
			os.Exit(1)
		}
		body := "按任务标题搜索，检查无结果提示。"
		if strings.Contains(input, "键盘") {
			body += " 支持键盘操作。"
		}
		s := `{"title":"给看板添加搜索","criteria":"` + body + `","lane":"frontend","phase":"now","action":"create","resourceKeys":["access:QA_TOKEN"]}`
		if os.Args[1] == "exec" {
			if os.WriteFile(os.Args[len(os.Args)-2], []byte(s), 0600) != nil {
				os.Exit(1)
			}
		} else {
			fmt.Print(s)
		}
		return
	}
	if strings.HasPrefix(input, "HANDOFF_PLAN\n") {
		if !strings.Contains(input, "test-plan") || strings.Contains(input, "QA_TOKEN") {
			panic("plan context")
		}
		s := `[{"title":"分析后端","criteria":"核对入口","lane":"backend","resources":["access:QA_TOKEN"],"claim":true,"agent":"external"},{"title":"前端说明","criteria":"确认交互","lane":"document"}]`
		if os.Args[1] == "exec" {
			if err := os.WriteFile(os.Args[len(os.Args)-2], []byte(s), 0600); err != nil {
				panic(err)
			}
		} else {
			fmt.Print(s)
		}
		return
	}
	if strings.HasPrefix(input, "HANDOFF_WORKSPACE develop") && strings.Contains(input, "Runner 验收") {
		if !strings.Contains(input, "TEAM-01") || !strings.Contains(input, "GOAL-") {
			panic("missing project context")
		}
		if os.Args[1] == "exec" && strings.Contains(input, "quota.go") && !strings.Contains(input, "Status.tsx") {
			if os.WriteFile(os.Args[len(os.Args)-2], []byte(`{"report":"核对额度","edits":[{"path":"quota.go","before":"return -1","after":"return 7"}]}`), 0600) != nil {
				os.Exit(1)
			}
		} else if os.Args[1] == "-p" && strings.Contains(input, "Status.tsx") && !strings.Contains(input, "quota.go") {
			fmt.Print(`{"report":"更新提示","edits":[{"path":"Status.tsx","before":"待接入","after":"可使用"}]}`)
		} else {
			panic("agent mismatch")
		}
		return
	}
	if strings.HasPrefix(input, "HANDOFF_WORKSPACE ") {
		if !strings.Contains(input, "TEAM-01") || !strings.Contains(input, "app.go") || !strings.Contains(input, "func original()") && !strings.Contains(input, "func updated()") {
			panic("workspace evidence missing")
		}
		s := "已检查 app.go，未写入。"
		if strings.HasPrefix(input, "HANDOFF_WORKSPACE develop") {
			s = `{"report":"修改了两个文件","edits":[{"path":"app.go","before":"func original()","after":"func updated()"},{"path":"meta.json","before":"{}","after":"{\"done\":true}"}]}`
			if strings.Contains(input, "再修订") {
				s = `{"report":"按意见修订","edits":[{"path":"app.go","before":"func updated()","after":"func revised()"}]}`
			}
		}
		if os.Args[1] == "exec" {
			if err := os.WriteFile(os.Args[len(os.Args)-2], []byte(s), 0600); err != nil {
				panic(err)
			}
		} else {
			fmt.Print(s)
		}
		return
	}
	if strings.HasPrefix(input, "HANDOFF_ARCHITECTURE\n") {
		if !strings.Contains(input, "src/App.tsx") || strings.Contains(input, "not-for-agent") {
			panic("unexpected inventory")
		}
		s := "前端入口为 src/App.tsx，具体职责待确认。"
		if os.Args[1] == "exec" {
			if err := os.WriteFile(os.Args[len(os.Args)-2], []byte(s), 0600); err != nil {
				panic(err)
			}
		} else {
			fmt.Print(s)
		}
		return
	}
	if strings.HasPrefix(input, "HANDOFF_PROJECT_CHANGE\n") {
		if !strings.Contains(input, "验证通过") {
			panic("missing approved material")
		}
		body := `{"title":"补充回交检查","content":"复核验收结果。","reason":"已验证回交。"}`
		if os.Args[1] == "exec" {
			if err := os.WriteFile(os.Args[len(os.Args)-2], []byte(body), 0600); err != nil {
				panic(err)
			}
		} else {
			fmt.Print(body)
		}
		return
	}
	if code, ok := strings.CutPrefix(input, "Do not use tools. Reply with exactly this code and nothing else: "); ok && len(code) == 20 && strings.HasPrefix(code, "HANDOFF_") {
		switch os.Getenv("FAKE_CHECK_MODE") {
		case "badreply":
			code = "secret"
		case "slow":
			time.Sleep(5 * time.Second)
		}
		if os.Args[1] == "exec" {
			if err := os.WriteFile(os.Args[len(os.Args)-2], []byte(code), 0600); err != nil {
				panic(err)
			}
		} else {
			fmt.Println(`{"type":"rate_limit_event","rate_limit_info":{"rateLimitType":"five_hour","utilization":0.25}}`)
			fmt.Println(`{"type":"rate_limit_event","rate_limit_info":{"rateLimitType":"seven_day","utilization":0}}`)
			fmt.Printf(`{"type":"result","result":%q}`, code)
		}
		return
	}
	if !strings.Contains(input, "test-plan") || !strings.Contains(input, "TEAM-01") {
		panic("incomplete prompt")
	}
	agent := "claude"
	if os.Args[1] == "exec" {
		agent = "codex"
	} else if os.Args[1] != "-p" {
		panic("unexpected command")
	}
	lane := "document"
	if strings.Contains(input, "Return ONLY Go source") {
		lane = "backend"
	}
	if strings.Contains(input, "Return ONLY the complete revised Team.tsx") {
		lane = "frontend"
	}
	content := agent + "-" + lane
	if strings.Contains(input, "test-revision") {
		if !strings.Contains(input, content) {
			panic("revision missing prior body")
		}
		content += "-revised"
	}
	switch lane {
	case "backend":
		content = "package main\n// " + content
	case "frontend":
		content = "export default function Team(){return <p>" + content + "</p>}"
	}
	if agent == "codex" {
		fmt.Println(`{"type":"turn.completed"}`)
		if err := os.WriteFile(os.Args[len(os.Args)-2], []byte(content), 0600); err != nil {
			panic(err)
		}
	} else {
		fmt.Print(content)
	}
}
