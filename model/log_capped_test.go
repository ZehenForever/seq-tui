// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package model

import (
	"strings"
	"testing"

	pb "github.com/ZehenForever/seq-tui/protocol/seqv1"
)

// An xp reward the kill cap cut is marked on its log entry.
func TestACappedXPRewardIsMarked(t *testing.T) {
	m := New()
	rw := func(seq uint64, paid int64, text string) {
		m.Apply(&pb.ServerMessage{Body: &pb.ServerMessage_Event{Event: &pb.Event{Seq: seq, Text: text,
			Body: &pb.Event_Reward{Reward: &pb.Reward{Recipient: "me", Kind: "xp", Amount: 22, PaidAsLevel: paid}}}}})
	}
	rw(1, 5, "You gain 22 experience (capped: paid as a level 5 creature)")
	rw(2, 0, "You gain 40 experience")
	rw(3, 4, "")
	rw(4, 5, "You gain 22 experience. That creature was far above your level, so you get only as much as for one of level 5.")
	if len(m.Log) != 4 || !m.Log[0].Capped || m.Log[1].Capped || !m.Log[2].Capped || !m.Log[3].Capped {
		t.Fatalf("capped marks wrong: %+v", m.Log)
	}
	if !strings.HasSuffix(m.Log[2].Text, ". That creature was far above your level, so you get only as much as for one of level 4.") {
		t.Errorf("the capped part is not added when the server leaves it out: %q", m.Log[2].Text)
	}
	// The earlier words and the new both say where the capped part starts;
	// a line holding the capped part already gets no second one.
	for _, e := range []LogEntry{m.Log[0], m.Log[3]} {
		if CappedWord(e.Text) != 4 || strings.Count(e.Text, "level 5") != 1 {
			t.Errorf("capped part of %q at word %d", e.Text, CappedWord(e.Text))
		}
	}
}
