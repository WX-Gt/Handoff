package main

import "time"

// An event is persisted with the same SQLite write as its task transition.
// Do not add request bodies, grant keys, free-form error strings or draft text.
type DeliveryEvent struct {
	Kind        string `json:"kind"`
	At          string `json:"at"`
	Actor       string `json:"actor"`
	Source      string `json:"source"`
	Version     int    `json:"version,omitempty"`
	KitRevision int    `json:"kitRevision,omitempty"`
}

func (t *Task) record(kind, actor, source string, version int) {
	event := DeliveryEvent{Kind: kind, Actor: actor, Source: source, Version: version}
	if kind == "refreshed" {
		event.KitRevision = t.KitRevision
		// Refresh is the only repeatable transition with no change of state.
		// Keep the first record of consecutive refreshes of the same snapshot.
		if n := len(t.Events); n > 0 {
			last := t.Events[n-1]
			if last.Kind == kind && last.Actor == actor && last.Source == source &&
				last.Version == version && last.KitRevision == t.KitRevision {
				return
			}
		}
	}
	event.At = time.Now().UTC().Format(time.RFC3339Nano)
	t.Events = append(t.Events, event)
}

// Only teamAction can set member. Legacy requests have no verified identity.
func (r Request) record(t *Task, kind, source string, version int) {
	if r.member == "" {
		t.record(kind, "身份未验证", "legacy", version)
		return
	}
	t.record(kind, r.member, source, version)
}
