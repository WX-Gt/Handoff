package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestBoardIndex(t *testing.T) {
	dir := t.TempDir()
	a, err := newApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	_, wake := a.board.next(true)
	task := Task{ID: "one", Lane: "document", Status: "queued", QueuedAt: "2026", Versions: []Draft{{Body: "private-body"}}}
	if _, err = a.save(task); err != nil {
		t.Fatal(err)
	}
	select {
	case <-wake:
	default:
		t.Fatal("worker not notified")
	}
	if strings.Contains(string(a.board.snapshot()), "private-body") {
		t.Fatal("body included in summary")
	}
	a.db.Close()
	a, err = newApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	if id, _ := a.board.next(true); id != "one" {
		t.Fatal("queue restore")
	}
	task.Status = "review"
	if _, err = a.save(task); err != nil {
		t.Fatal(err)
	}
	if id, _ := a.board.next(true); id != "" {
		t.Fatal("queue stale")
	}
	if !strings.Contains(string(a.board.snapshot()), "review") {
		t.Fatal("stale cache")
	}
}

func BenchmarkBoard(b *testing.B) {
	a, err := newApp(b.TempDir())
	if err != nil {
		b.Fatal(err)
	}
	defer a.db.Close()
	for n := 0; n < 300; n++ {
		_, err = a.save(Task{ID: fmt.Sprint(n), Title: "示例任务", Status: "review", Versions: []Draft{{Body: strings.Repeat("x", 16384)}}})
		if err != nil {
			b.Fatal(err)
		}
	}
	b.Run("Full", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			tasks, err := a.list()
			if err != nil {
				b.Fatal(err)
			}
			data, _ := json.Marshal(map[string]any{"tasks": tasks, "counts": boardCounts(tasks), "memory": ""})
			b.ReportMetric(float64(len(data)), "bytes/response")
		}
	})
	b.Run("Summary", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			a.board.cached = nil
			data := a.board.snapshot()
			b.ReportMetric(float64(len(data)), "bytes/response")
		}
	})
}
