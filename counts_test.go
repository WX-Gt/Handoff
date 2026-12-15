package main

import "testing"

func TestCountsReviewIsNotDelivery(t *testing.T) {
	c := boardCounts([]Task{{Status: "review"}, {Status: "delivered"}, {Status: "review"}})
	if c["review"] != 2 || c["delivered"] != 1 || len(c) != 2 || boardCounts(nil) == nil {
		t.Fatal(c)
	}
}
