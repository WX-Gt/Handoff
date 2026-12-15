package main

import (
	"encoding/json"
	"testing"
)

func TestQueueSnapshot(t *testing.T) {
	t.Setenv("HANDOFF_LEGACY_CLI", "1")
	a := offlineApp(t)
	x := claimedLegacyBackend(t, a)
	if x.KitUpdated == "" {
		t.Fatal("claim did not timestamp the handoff")
	}
	current := mustAct(t, a, Request{Action: "refresh-kit", ID: x.ID})
	if current.KitUpdated == x.KitUpdated {
		t.Fatal("refresh did not replace the timestamp")
	}
	for _, tc := range []struct {
		stamp   string
		version int
	}{{x.KitUpdated, 0}, {current.KitUpdated, 1}} {
		raw, _ := json.Marshal(map[string]any{"action": "queue", "id": x.ID, "kitUpdated": tc.stamp, "version": tc.version})
		var q Request
		if err := json.Unmarshal(raw, &q); err != nil {
			t.Fatal(err)
		}
		if _, err := a.teamAction("owner", q); err == nil {
			t.Fatal("accepted a stale snapshot")
		}
		got, err := a.get(x.ID)
		if err != nil || got.Status != "ready" || got.QueuedAt != "" || len(got.Events) != len(current.Events) {
			t.Fatal("failed submission mutated the task", err)
		}
	}
	if got := mustAct(t, a, Request{Action: "queue", ID: x.ID, KitUpdated: current.KitUpdated}); got.Status != "queued" {
		t.Fatal("fresh snapshot was not queued")
	}
	legacy := claimedLegacyBackend(t, a)
	if got := mustAct(t, a, Request{Action: "queue", ID: legacy.ID}); got.Status != "queued" {
		t.Fatal("legacy client was not queued")
	}
}

func claimedLegacyBackend(t *testing.T, a *App) Task {
	t.Helper()
	x := mustAct(t, a, Request{Action: "create", Agent: "codex", Lane: "backend", Title: "接口说明", Criteria: "给出示例"})
	return mustAct(t, a, Request{Action: "claim", ID: x.ID})
}
