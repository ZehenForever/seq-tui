// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package agentkit

import (
	"testing"

	pb "github.com/ZehenForever/seq-tui/protocol/seqv1"
)

func TestFeedSnapshots(t *testing.T) {
	t.Parallel()
	c := &Client{}
	snap := func(sp string) *pb.Snapshot {
		return &pb.Snapshot{Space: sp, Self: &pb.SelfState{Entity: &pb.EntityState{Id: "c1"}}}
	}
	c.onSnapshot(snap("a"))
	c.events = append(c.events, &pb.Event{Seq: 1}, &pb.Event{Seq: 2})
	c.onSnapshot(snap("b"))

	got, total := c.FeedSnapshots(0)
	if total != 2 || len(got) != 2 || got[0].After != 0 || got[1].After != 2 || got[1].Snapshot.Space != "b" {
		t.Fatalf("from 0: %v total %d", got, total)
	}
	if got, total = c.FeedSnapshots(1); total != 2 || len(got) != 1 || got[0].Snapshot.Space != "b" {
		t.Errorf("from 1: %v total %d", got, total)
	}
	if got, _ = c.FeedSnapshots(2); len(got) != 0 {
		t.Errorf("from 2: %v", got)
	}

	// The client that mends a connection carries the snapshots over.
	n := &Client{changed: make(chan struct{})}
	n.Adopt(c)
	if got, total = n.FeedSnapshots(1); total != 2 || len(got) != 1 {
		t.Errorf("after Adopt: %v total %d", got, total)
	}

	// Only the last snapshotKeep are kept, and the count goes on.
	for i := 0; i < snapshotKeep+5; i++ {
		c.onSnapshot(snap("x"))
	}
	if got, total = c.FeedSnapshots(0); total != snapshotKeep+7 || len(got) != snapshotKeep {
		t.Errorf("trimmed: %d kept, total %d", len(got), total)
	}
	if got, _ = c.FeedSnapshots(snapshotKeep + 6); len(got) != 1 {
		t.Errorf("the last: %v", got)
	}
}
