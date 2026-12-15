package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
)

type libraryItem struct {
	lesson
	UsedBy []string `json:"usedBy"`
}
type journalItem struct {
	order    int64
	Task     string `json:"task"`
	At       string `json:"at"`
	Device   string `json:"device"`
	Version  int    `json:"version"`
	Seq      int    `json:"seq"`
	Progress string `json:"progress"`
}
type workbench struct {
	Lessons []libraryItem `json:"lessons"`
	Recent  []journalItem `json:"recent"`
}

func (a *App) workbenchAPI(w http.ResponseWriter, r *http.Request, user string) {
	w.Header().Set("Cache-Control", "no-store")
	a.mu.Lock()
	p, err := a.project(r.URL.Query().Get("project"))
	if err != nil || !p.allows(user) {
		a.mu.Unlock()
		jsonOut(w, 404, map[string]string{"error": "项目不存在或无权访问"})
		return
	}
	data, err := a.workbenchData(p, user)
	a.mu.Unlock()
	if err != nil {
		jsonOut(w, 500, map[string]string{"error": "工作台读取失败，请重试"})
		return
	}
	jsonOut(w, 200, data)
}

// Count references in current task kits, never searches or assumed Agent usage.
func (a *App) workbenchData(p Project, user string) (workbench, error) {
	out := workbench{Lessons: []libraryItem{}, Recent: []journalItem{}}
	used := map[string][]string{}
	var owned []string
	a.board.RLock()
	for _, id := range a.board.order {
		t := a.board.rows[id]
		if t.ProjectID != p.ID {
			continue
		}
		for _, key := range t.lessonIDs {
			used[key] = append(used[key], id)
		}
		// Same visibility as the per-task history action.
		if t.Owner == user && !t.Remote && (t.DispatchID != id || t.VersionCount != 0) {
			owned = append(owned, id)
		}
	}
	a.board.RUnlock()
	rows, err := a.db.query("SELECT payload FROM lessons WHERE project=?", p.ID)
	if err != nil {
		return out, err
	}
	manager := a.manager(p) == user
	for _, payload := range rows {
		var l lesson
		if err := json.Unmarshal(payload, &l); err != nil {
			return out, err
		}
		if l.Text == "" && !manager {
			continue
		}
		out.Lessons = append(out.Lessons, libraryItem{l, append([]string{}, used[l.name()]...)})
	}
	sort.Slice(out.Lessons, func(i, j int) bool { return out.Lessons[i].At > out.Lessons[j].At })
	// Bound SQLite parameters on older Windows versions. Only return summaries.
	const limit = 30
	for len(owned) > 0 {
		n := min(400, len(owned))
		marks := strings.TrimSuffix(strings.Repeat("?,", n), ",")
		q := fmt.Sprintf("SELECT id || char(10) || task || char(10) || payload FROM work_log WHERE task IN (%s) ORDER BY id DESC LIMIT %d", marks, limit)
		rows, err := a.db.query(q, owned[:n]...)
		if err != nil {
			return out, err
		}
		owned = owned[n:]
		for _, row := range rows {
			fields := strings.SplitN(string(row), "\n", 3)
			if len(fields) != 3 {
				return out, fmt.Errorf("invalid work log")
			}
			order, err := strconv.ParseInt(fields[0], 10, 64)
			if err != nil {
				return out, err
			}
			var entry journalItem
			if err = json.Unmarshal([]byte(fields[2]), &entry); err != nil {
				return out, err
			}
			entry.Task, entry.order = fields[1], order
			if text := []rune(entry.Progress); len(text) > 900 {
				entry.Progress = string(text[:900]) + "…"
			}
			out.Recent = append(out.Recent, entry)
		}
		sort.Slice(out.Recent, func(i, j int) bool { return out.Recent[i].order > out.Recent[j].order })
		out.Recent = out.Recent[:min(limit, len(out.Recent))]
	}
	return out, nil
}
