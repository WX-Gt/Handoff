package main

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

func (a *App) initHandoff() error {
	return a.db.batch(
		statement{"CREATE TABLE IF NOT EXISTS agent_drafts(task TEXT PRIMARY KEY,base INTEGER NOT NULL,kit INTEGER NOT NULL,draft TEXT NOT NULL)", nil},
		statement{"CREATE TABLE IF NOT EXISTS file_runs(id TEXT PRIMARY KEY,task TEXT NOT NULL, active INTEGER NOT NULL,payload TEXT NOT NULL)", nil},
		statement{"CREATE TABLE IF NOT EXISTS work_log(id INTEGER PRIMARY KEY,task TEXT NOT NULL, payload TEXT NOT NULL)", nil},
		statement{"CREATE INDEX IF NOT EXISTS work_task ON work_log(task,id)", nil},
		statement{"CREATE TABLE IF NOT EXISTS lessons(task TEXT PRIMARY KEY,project TEXT NOT NULL,payload TEXT NOT NULL)", nil},
		statement{"CREATE INDEX IF NOT EXISTS lessons_project ON lessons(project)", nil},
	)
}

type lesson struct {
	Task     string `json:"task"`
	Version  int    `json:"version"`
	Revision int    `json:"revision"`
	Title    string `json:"title"`
	Lane     string `json:"lane"`
	Text     string `json:"text"`
	Tags     string `json:"tags"`
	By       string `json:"by"`
	At       string `json:"at"`
}

func (l lesson) name() string { return fmt.Sprintf("exp-%s-v%d-r%d", l.Task, l.Version, l.Revision) }
func (a *App) experienceAPI(w http.ResponseWriter, r *http.Request, u string) {
	var q struct {
		ID, Action, Text, Tags, Lane string
		Revision, Version            int
	}
	fail := func(s string) { jsonOut(w, 409, map[string]string{"error": s}) }
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&q) != nil {
		fail("请求无效")
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	t, e := a.get(q.ID)
	p, pe := a.project(t.ProjectID)
	if e != nil || pe != nil || !p.allows(u) || a.manager(p) != u || t.Status != "delivered" || len(t.Versions) == 0 || len(t.Versions) != q.Version {
		jsonOut(w, 403, map[string]string{"error": "仅项目负责人可以维护已验收版本的经验"})
		return
	}
	l := lesson{Task: t.ID, Title: t.Title, Lane: t.Lane, Version: q.Version}
	rows, e := a.db.query("SELECT payload FROM lessons WHERE task=? AND project=?", t.ID, p.ID)
	if e != nil || len(rows) > 0 && json.Unmarshal(rows[0], &l) != nil {
		fail("经验读取失败")
		return
	}
	if q.Action == "get" {
		jsonOut(w, 200, l)
		return
	}
	if l.Revision != q.Revision {
		fail("经验已更新，请重新打开任务")
		return
	}
	switch q.Action {
	case "save":
		q.Text = strings.TrimSpace(q.Text)
		q.Tags = strings.TrimSpace(q.Tags)
		if q.Text == "" || utf8.RuneCountInString(q.Text) > 1000 || utf8.RuneCountInString(q.Tags) > 160 || likelySecret.MatchString(q.Text+" "+q.Tags+" "+t.Title) || q.Lane != "" && q.Lane != t.Lane {
			fail("请检查经验内容、敏感信息或任务范围")
			return
		}
		l.Text, l.Tags, l.Lane = q.Text, q.Tags, q.Lane
	case "withdraw":
		l.Text, l.Tags = "", ""
	default:
		fail("未知操作")
		return
	}
	l.Revision++
	l.By = u
	l.At = time.Now().UTC().Format(time.RFC3339Nano)
	data, _ := json.Marshal(l)
	if _, e = a.db.query("INSERT OR REPLACE INTO lessons VALUES(?,?,?)", t.ID, p.ID, string(data)); e != nil {
		fail("经验保存失败")
		return
	}
	a.board.Lock()
	a.board.notify()
	a.board.Unlock()
	jsonOut(w, 200, l)
}
func (a *App) lessons(t Task) ([]lesson, error) {
	rows, e := a.db.query("SELECT payload FROM lessons WHERE project=? ORDER BY task", projectID(t.ProjectID))
	if e != nil {
		return nil, e
	}
	var out []lesson
	for _, b := range rows {
		var l lesson
		if json.Unmarshal(b, &l) != nil {
			return nil, errors.New("项目经验损坏")
		}
		if l.Task != t.ID && l.Text != "" && (l.Lane == "" || l.Lane == t.Lane) {
			out = append(out, l)
		}
	}
	return out, nil
}

var terms = regexp.MustCompile(`[a-z0-9_][a-z0-9_.-]+|[\p{Han}]+`)

func termSet(s string) map[string]bool {
	out := map[string]bool{}
	for _, v := range terms.FindAllString(strings.ToLower(s), -1) {
		if v[0] < 128 {
			out[v] = true
			continue
		}
		chars := []rune(v)
		for i := 1; i < len(chars); i++ {
			out[string(chars[i-1:i+1])] = true
		}
	}
	for _, k := range []string{"任务", "项目", "需要", "验收", "实现", "测试", "支持", "完成", "修改", "检查", "功能", "要求", "工作", "代码", "开发", "使用", "说明", "the", "and", "for", "test"} {
		delete(out, k)
	}
	return out
}

// ASCII tags must match complete identifiers. Chinese phrases have no word separators.
func tagMatch(query, tag string) bool {
	if utf8.RuneCountInString(tag) < 2 || !strings.Contains(query, tag) {
		return false
	}
	ascii := func(b byte) bool { return b >= 'a' && b <= 'z' || b >= '0' && b <= '9' }
	for start := 0; start < len(query); {
		i := strings.Index(query[start:], tag)
		if i < 0 {
			return false
		}
		i += start
		end := i + len(tag)
		if (i == 0 || !ascii(tag[0]) || (!ascii(query[i-1]) && query[i-1] != '.')) && (end == len(query) || !ascii(tag[len(tag)-1]) || !ascii(query[end])) {
			return true
		}
		start = i + 1
	}
	return false
}
func overlap(keys map[string]bool, s string) int {
	n := 0
	for k := range termSet(s) {
		if keys[k] {
			n++
		}
	}
	return n
}

//go:embed prompt-scenes.json
var scenesJSON []byte

var presetInstructions = func() map[string]bool {
	var scenes map[string][]PromptPlan
	if err := json.Unmarshal(scenesJSON, &scenes); err != nil {
		panic(err)
	}
	out := map[string]bool{}
	for _, lane := range scenes {
		for _, item := range lane {
			out[item.Instructions] = true
		}
	}
	return out
}()

func recallQuery(t Task) string {
	q := t.Title + " " + t.Criteria + " " + strings.Join(t.Feedback, " ")
	if t.PromptPlan != nil {
		if !presetInstructions[strings.TrimSpace(t.PromptPlan.Instructions)] {
			q += " " + t.PromptPlan.Instructions
		}
		q += " " + t.PromptPlan.Constraints
	}
	if t.Execution != nil {
		for _, r := range t.Execution.Resources {
			if r.Kind != "access" {
				q += " " + r.Path
			}
		}
	}
	return q
}
func (a *App) relatedExperience(t Task, p Project, hits map[string]float64) ([]Source, error) {
	rows, e := a.lessons(t)
	if e != nil {
		return nil, e
	}
	query := strings.ToLower(recallQuery(t))
	keys := termSet(query)
	type match struct {
		source Source
		score  int
	}
	var matches []match
	for _, l := range rows {
		inTitle := overlap(keys, l.Title)
		inText := overlap(keys, l.Text)
		score := min(8, inText) + 2*min(6, inTitle)
		if inTitle > 0 && inText > 0 {
			score += 2
		}
		reason := "正文相关"
		if inTitle > 0 {
			reason = "标题相关"
		}
		for _, tag := range strings.FieldsFunc(strings.ToLower(l.Tags), func(c rune) bool { return strings.ContainsRune(" ,，、;；\n", c) }) {
			if tagMatch(query, tag) {
				score += 16
				reason = "命中 " + tag
				break
			}
		}
		// A lexical hash collision alone must never admit a lesson.
		if sim := hits[l.name()]; (sim > 0.08 && score >= 2) || (sim > 0.50 && os.Getenv("HANDOFF_MEMU") == "semantic") {
			score += int(min(1.0, sim) * 10)
			reason += " · memU"
		}
		if score < 2 {
			continue
		}
		if l.Lane == t.Lane {
			score++
		}
		matches = append(matches, match{Source{l.name(), t.role(), fmt.Sprintf("已验收经验 · %s v%d · %s", l.Title, l.Version, reason), l.Text}, score})
	}
	sort.SliceStable(matches, func(i, j int) bool { return matches[i].score > matches[j].score })
	var out []Source
	seen := map[string]bool{}
	for _, m := range matches {
		body := strings.Join(strings.Fields(strings.ToLower(m.source.Body)), " ")
		if seen[body] {
			continue
		}
		seen[body] = true
		out = append(out, m.source)
		if len(out) == 4 {
			break
		}
	}
	// Retrieve relevant passages beyond the fixed project summary as well.
	for _, field := range []struct{ name, body string }{{"记忆", p.Memory}, {"架构", p.Architecture}} {
		runes := []rune(field.body)
		if len(runes) <= 1400 {
			continue
		}
		var parts []match
		for i := 1340; i < len(runes); i += 360 {
			text := string(runes[i:min(i+420, len(runes))])
			if score := overlap(keys, text); score > 0 {
				parts = append(parts, match{Source{fmt.Sprintf("REF-%s-v%d-%d", field.name, p.Revision, i), "项目", "项目" + field.name + " · 相关节选", text}, score})
			}
		}
		sort.SliceStable(parts, func(i, j int) bool { return parts[i].score > parts[j].score })
		for _, m := range parts[:min(len(parts), 2)] {
			out = append(out, m.source)
		}
	}
	return out, nil
}
