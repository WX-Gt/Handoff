package main

import (
	"strings"
	"testing"
)

func TestPortableHandoff(t *testing.T) {
	task := Task{ID: "example", Lane: "document", Criteria: "核对权限", Kit: []Source{{ID: "K", Body: "初始资料"}}}
	before := handoffMarkdown(task, 0)
	if !strings.Contains(before, "尚无候选版本") || !strings.Contains(before, "初始资料") {
		t.Fatal(before)
	}
	task.Status = "delivered"
	task.Versions = []Draft{{Body: "第一稿", Memory: map[string][]Source{"研发": {{ID: "V1", Body: "第一版依据"}}}}, {Body: "第二稿"}}
	first := handoffMarkdown(task, 1)
	if !strings.Contains(first, "第一版依据") || strings.Contains(first, "第二稿") || strings.Contains(first, "已验收") {
		t.Fatal(first)
	}
	latest := handoffMarkdown(task, 2)
	if !strings.Contains(latest, "已验收") || !strings.Contains(latest, "第二稿") {
		t.Fatal(latest)
	}
}
