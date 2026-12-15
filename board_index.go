package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

type taskSummary struct {
	lessonIDs    []string
	LastActivity string `json:"lastActivity,omitempty"`
	InHandoff    bool   `json:"inHandoff,omitempty"`
	SyncRun      bool   `json:"syncRun,omitempty"`
	Remote       bool   `json:"remote,omitempty"`
	Returns      int    `json:"-"`
	DispatchID   string `json:"dispatchId,omitempty"`
	PlannedMode  string `json:"plannedMode,omitempty"`
	KitUpdated   string `json:"kitUpdated,omitempty"`
	Progress     string `json:"progress,omitempty"`
	StartedAt    string `json:"startedAt,omitempty"`
	Duration     int64  `json:"duration,omitempty"`
	Tests        string `json:"tests,omitempty"`
	WorkMode     string `json:"workMode,omitempty"`
	MergedAt     string `json:"mergedAt,omitempty"`
	changedPaths []string
	Agent        string   `json:"agent"`
	ProjectID    string   `json:"projectId"`
	Phase        string   `json:"phase"`
	Roadmap      []string `json:"roadmap,omitempty"`
	ID           string   `json:"id"`
	Title        string   `json:"title"`
	Owner        string   `json:"owner"`
	Creator      string   `json:"creator"`
	Status       string   `json:"status"`
	Lane         string   `json:"lane"`
	Recipient    string   `json:"recipient,omitempty"`
	ReadAt       string   `json:"readAt,omitempty"`
	ApprovedAt   string   `json:"approvedAt,omitempty"`
	Parent       string   `json:"parent,omitempty"`
	VersionCount int      `json:"versionCount"`
	Revision     uint64   `json:"revision"`
}

type boardIndex struct {
	projectStamp string
	sync.RWMutex
	order    []string
	rows     map[string]taskSummary
	queued   map[string]string
	changed  chan struct{}
	revision uint64
	cached   []byte
}

func (a *App) initBoard() error {
	b := &a.board
	b.projectStamp = time.Now().UTC().Format(time.RFC3339Nano)
	b.rows = make(map[string]taskSummary)
	b.queued = make(map[string]string)
	b.changed = make(chan struct{})
	// Build the disposable index once from the authoritative SQLite records.
	rows, err := a.db.query("SELECT id FROM tasks ORDER BY rowid")
	if err != nil {
		return err
	}
	for _, id := range rows {
		t, err := a.get(string(id))
		if err != nil {
			return err
		}
		b.update(t)
	}
	return nil
}

func (b *boardIndex) update(t Task) {
	b.Lock()
	defer b.Unlock()
	if _, ok := b.rows[t.ID]; !ok {
		b.order = append(b.order, t.ID)
	}
	b.rows[t.ID] = taskSummary{InHandoff: t.FileRun != "" && t.Status == "ready", SyncRun: t.SyncRun, Remote: t.Remote, Returns: len(t.Feedback), Roadmap: t.Roadmap, Agent: t.agentID(), ProjectID: projectID(t.ProjectID), Phase: t.Phase, ID: t.ID, Title: t.Title, Owner: t.Owner, Creator: t.Creator, Status: t.Status, Lane: t.Lane, Recipient: t.Recipient, ReadAt: t.ReadAt, ApprovedAt: t.ApprovedAt, Parent: t.Parent, VersionCount: len(t.Versions), Revision: b.revision + 1}
	row := b.rows[t.ID]
	if len(t.Events) > 0 {
		row.LastActivity = t.Events[len(t.Events)-1].At
	}
	if t.Status == "ready" && t.AgentProgress != nil {
		row.LastActivity = t.AgentProgress.At
	}
	for _, source := range t.Kit {
		if strings.HasPrefix(source.ID, "exp-") {
			row.lessonIDs = append(row.lessonIDs, source.ID)
		}
	}
	b.rows[t.ID] = row
	if t.DispatchID != "" {
		row := b.rows[t.ID]
		row.DispatchID, row.PlannedMode, row.KitUpdated = t.DispatchID, t.PlannedMode, t.KitUpdated
		if t.Status == "running" {
			row.Progress, row.StartedAt = t.Progress, t.StartedAt
		}
		if t.Status == "failed" {
			row.Progress = t.Error
		}
		if n := len(t.Versions); n > 0 && (t.Status == "review" || t.Status == "delivered") {
			v := t.Versions[n-1]
			if v.localCandidate() {
				begin, e := time.Parse(time.RFC3339Nano, t.StartedAt)
				end, f := time.Parse(time.RFC3339Nano, v.At)
				if e == nil && f == nil && end.After(begin) {
					row.Duration = end.Sub(begin).Milliseconds()
				}
			}
			if v.Work != nil && len(v.Work.Checks) > 0 {
				row.Tests = v.Work.Checks[len(v.Work.Checks)-1]
			}
		}
		b.rows[t.ID] = row
	}
	if t.WorkMode != "" {
		row := b.rows[t.ID]
		row.WorkMode, row.MergedAt = t.WorkMode, t.MergedAt
		if n := len(t.Versions); t.MergedAt != "" && n > 0 && t.Versions[n-1].Work != nil {
			for _, c := range t.Versions[n-1].Work.Changes {
				row.changedPaths = append(row.changedPaths, c.Path)
			}
		}
		b.rows[t.ID] = row
	}
	if t.Status == "queued" && t.usesLocalCLI() {
		b.queued[t.ID] = t.QueuedAt
	} else {
		delete(b.queued, t.ID)
	}
	b.notify()
}

// Caller holds the board write lock.
func (b *boardIndex) notify() {
	b.revision++
	b.cached = nil
	close(b.changed)
	b.changed = make(chan struct{})
}

func (b *boardIndex) snapshot() []byte { return b.visibleSnapshot(nil) }
func (b *boardIndex) visibleSnapshot(allowed map[string]bool) []byte {
	b.Lock()
	defer b.Unlock()
	if b.cached == nil || allowed != nil {
		items := make([]taskSummary, 0, len(b.order))
		counts := map[string]int{}
		for i := len(b.order) - 1; i >= 0; i-- {
			row := b.rows[b.order[i]]
			if allowed != nil && !allowed[row.ProjectID] {
				continue
			}
			items = append(items, row)
			counts[row.Status]++
		}
		data, _ := json.Marshal(map[string]any{"projectStamp": b.projectStamp, "tasks": items, "counts": counts, "memory": os.Getenv("HANDOFF_MEMORY")})
		if allowed != nil {
			return data
		}
		b.cached = data
	}
	return b.cached
}

func (b *boardIndex) next(codex bool) (string, <-chan struct{}) {
	b.RLock()
	defer b.RUnlock()
	id := ""
	for key, at := range b.queued {
		if (b.rows[key].Agent == "codex") == codex && (id == "" || at < b.queued[id]) {
			id = key
		}
	}
	return id, b.changed
}

func (a *App) events(w http.ResponseWriter, r *http.Request) {
	flush, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "stream unavailable", 500)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	ticker := time.NewTicker(25 * time.Second)
	defer ticker.Stop()
	for {
		a.board.RLock()
		changed, rev := a.board.changed, a.board.revision
		a.board.RUnlock()
		if _, err := fmt.Fprintf(w, "data: %d\n\n", rev); err != nil {
			return
		}
		flush.Flush()
	wait:
		for {
			select {
			case <-r.Context().Done():
				return
			case <-changed:
				if a.user(r) == "" {
					return
				}
				break wait
			case <-ticker.C:
				if a.user(r) == "" {
					return
				}
				if _, err := fmt.Fprint(w, ": keepalive\n\n"); err != nil {
					return
				}
				flush.Flush()
			}
		}
	}
}

func (a *App) matchingTasks(match func(taskSummary) bool) ([]Task, error) {
	b := &a.board
	b.RLock()
	var ids []string
	for i := len(b.order) - 1; i >= 0; i-- {
		id := b.order[i]
		if match(b.rows[id]) {
			ids = append(ids, id)
		}
	}
	b.RUnlock()
	var tasks []Task
	for _, id := range ids {
		t, err := a.get(id)
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, t)
	}
	return tasks, nil
}
