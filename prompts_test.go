package main

import (
	"strings"
	"testing"
)

func TestPublishedPrompt(t *testing.T) {
	a, err := newApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	for _, lane := range []string{"document", "backend", "frontend"} {
		task, err := a.action(Request{Action: "create", Lane: lane, Agent: promptSpecs[lane].DefaultAgent, Title: "评估", Criteria: "提供依据", PromptPlan: &PromptPlan{Scene: "自定义", Instructions: "保留 {{.Other}} 字面值", Constraints: "标记假设", Template: "客户端内容"}})
		if err != nil {
			t.Fatal(err)
		}
		stored, err := a.get(task.ID)
		if err != nil {
			t.Fatal(err)
		}
		if stored.PromptPlan.Template != promptSpecs[lane].Template {
			t.Fatal("模板快照错误")
		}
		result, err := promptSpecs[lane].renderTask(stored, promptFields{Title: stored.Title, Criteria: stored.Criteria, Memory: "资料一"})
		if err != nil {
			t.Fatal(err)
		}
		for _, part := range []string{"评估", "提供依据", "资料一", "保留 {{.Other}} 字面值", "补充约束：标记假设"} {
			if !strings.Contains(result.String(), part) {
				t.Errorf("%s 缺失 %s", lane, part)
			}
		}
	}
}
