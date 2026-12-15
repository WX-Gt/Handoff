package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// Inspect the same JSON shape delivered to the task detail page.
type observedEvent struct {
	Kind, Actor, Source, At string
	Version                 int
}

func historyOf(t *testing.T, x Task, expected ...string) []observedEvent {
	t.Helper()
	b, err := json.Marshal(x)
	if err != nil {
		t.Fatal(err)
	}
	var data struct{ Events []observedEvent }
	if err = json.Unmarshal(b, &data); err != nil {
		t.Fatal(err)
	}
	var kinds []string
	for _, event := range data.Events {
		kinds = append(kinds, event.Kind)
		if _, err = time.Parse(time.RFC3339Nano, event.At); err != nil || event.Source == "" || event.Actor == "" {
			t.Fatalf("incomplete event %q", event.Kind)
		}
	}
	if !reflect.DeepEqual(kinds, expected) {
		t.Fatalf("event order %v, expected %v", kinds, expected)
	}
	return data.Events
}

func TestTimelineRoundTrip(t *testing.T) {
	a := offlineApp(t)
	if _, err := a.db.query("INSERT INTO users VALUES('reader','salt','hash')"); err != nil {
		t.Fatal(err)
	}
	create := Request{Action: "create", Actor: "private-spoof", Title: "private-title", Criteria: "private-criteria", Lane: "document", Agent: "external", Recipient: "reader", PromptPlan: &PromptPlan{Scene: "private-scene", Instructions: "private-prompt"}}
	x, err := a.teamAction("author", create)
	if err != nil {
		t.Fatal(err)
	}
	id := x.ID
	x = mustAct(t, a, Request{Action: "claim", ID: id, Owner: "private-owner"})
	for i := 0; i < 2; i++ {
		x = mustAct(t, a, Request{Action: "refresh-kit", ID: id})
	}
	imported := Request{Action: "import-result", ID: id, Report: x.returnMarker() + "\nprivate-body"}
	reject := func(user string, q Request) {
		t.Helper()
		if _, err := a.teamAction(user, q); err == nil {
			t.Fatalf("unexpected success: %s", q.Action)
		}
	}
	reject("author", imported)
	reject("owner", Request{Action: "queue", ID: id})
	x = mustAct(t, a, imported)
	reject("owner", imported)
	reject("owner", Request{Action: "reject", ID: id, Version: 1})
	x = mustAct(t, a, Request{Action: "reject", ID: id, Version: 1, Feedback: "private-feedback"})
	reject("owner", imported)
	x = mustAct(t, a, Request{Action: "import-result", ID: id, Report: x.returnMarker() + "\nprivate-result"})
	approve := Request{Action: "approve", ID: id, Version: 2}
	reject("author", approve)
	reject("owner", Request{Action: "approve", ID: id, Version: 1})
	dest := os.Getenv("HANDOFF_WRITEBACK_DIR")
	file := filepath.Join(t.TempDir(), "file")
	if err = os.WriteFile(file, []byte("occupied"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HANDOFF_WRITEBACK_DIR", file)
	reject("owner", approve)
	x, err = a.get(id)
	if err != nil || x.Status != "review" {
		t.Fatal("failed writeback changed task")
	}
	steps := []string{"published", "claimed", "refreshed", "imported", "rejected", "imported"}
	historyOf(t, x, steps...)
	t.Setenv("HANDOFF_WRITEBACK_DIR", dest)
	mustAct(t, a, approve)
	reject("owner", approve)
	read := Request{Action: "read", ID: id, Actor: "private-spoof"}
	reject("owner", read)
	for i := 0; i < 2; i++ {
		x, err = a.teamAction("reader", read)
		if err != nil {
			t.Fatal(err)
		}
	}
	steps = append(steps, "approved", "read")
	log := historyOf(t, x, steps...)
	for i, version := range []int{0, 0, 0, 1, 1, 2, 2, 2} {
		if log[i].Version != version {
			t.Fatalf("wrong version at index %d", i)
		}
	}
	if log[0].Actor != "author" || log[1].Actor != "owner" || log[3].Source != "markdown" || log[6].Actor != "owner" || log[7].Actor != "reader" {
		t.Fatal("wrong actor or source")
	}
	var payload map[string]json.RawMessage
	b, _ := json.Marshal(x)
	json.Unmarshal(b, &payload)
	if strings.Contains(string(payload["events"]), "private-") || strings.Contains(string(payload["events"]), "handoff-result") {
		t.Fatal("event retained private fields")
	}
	if strings.Contains(string(a.board.snapshot()), `"events"`) {
		t.Fatal("summary contains events")
	}
}

func TestTimelineWorkerFailure(t *testing.T) {
	t.Setenv("HANDOFF_LEGACY_CLI", "1")
	a := offlineApp(t)
	t.Setenv("HANDOFF_CODEX_EXE", filepath.Join(t.TempDir(), "missing-private-executable.exe"))
	x := claimedLegacyBackend(t, a)
	queue := Request{Action: "queue", ID: x.ID}
	mustAct(t, a, queue)
	if _, err := a.teamAction("owner", queue); err == nil {
		t.Fatal("double queue")
	}
	if !a.workOne(x.ID) {
		t.Fatal("worker did not save failure")
	}
	x = mustAct(t, a, Request{Action: "prepare-manual", ID: x.ID})
	historyOf(t, x, "published", "claimed", "queued", "failed", "manual")
	raw, _ := json.Marshal(x.Events)
	if strings.Contains(string(raw), "private-executable") {
		t.Fatal("worker error leaked")
	}
}

func TestTimelineRestartAndLegacy(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HANDOFF_MEMORY", "local")
	open := func() *App {
		a, err := newApp(dir)
		if err != nil {
			t.Fatal(err)
		}
		if err = a.teamInit(); err != nil {
			t.Fatal(err)
		}
		return a
	}
	a := open()
	old, err := a.save(Task{ID: "old", Lane: "document", Status: "ready", Owner: "owner", Creator: "unknown"})
	if err != nil {
		t.Fatal(err)
	}
	historyOf(t, old)
	old = mustAct(t, a, Request{Action: "import-result", ID: old.ID, Report: old.returnMarker() + "\nlegacy update"})
	x := claimedLegacyBackend(t, a)
	x = mustAct(t, a, Request{Action: "queue", ID: x.ID})
	a.db.Close()
	a = open()
	defer a.db.Close()
	loaded, err := a.get(old.ID)
	if err != nil {
		t.Fatal(err)
	}
	historyOf(t, loaded, "imported")
	restored, err := a.get(x.ID)
	if err != nil {
		t.Fatal(err)
	}
	want := historyOf(t, x, "published", "claimed", "queued")
	got := historyOf(t, restored, "published", "claimed", "queued")
	if !reflect.DeepEqual(got, want) || got[2].Version != 1 {
		t.Fatal("queue event not restored")
	}
}
