// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package agentkit

import (
	"testing"

	pb "github.com/ZehenForever/seq-tui/protocol/seqv1"
)

func TestShortIDIn(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"Thank you for your feedback! We read all of it, and it helps us make the game better. Yours is FB-0042.", "FB-0042"},
		{"Thank you for the bug report! We read every one. Yours is BUG-12345, and we've included where you were and what you were doing, to help us find it.", "BUG-12345"},
		{"your bug 7 was filed", ""}, {"XBUG-0042", ""}, {"FB-42", ""},
	} {
		if got := ShortIDIn(tc.in); got != tc.want {
			t.Errorf("ShortIDIn(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

// Chat over a crossing: each space's stream numbers the character's chat from 1,
// so the number a resume names starts again at space_changed. A character reads k
// lines in the space it leaves, crosses, drops before a line of the new space comes,
// and is told a say, a party line and a tell there (1 to 3) while away: the resume
// names a number, and the server gives the lines numbered after it (chatSince).
func TestTheChatMarkStartsAgainAtACrossing(t *testing.T) {
	chat := func(seq uint64, channel, text string) *pb.ServerMessage {
		return &pb.ServerMessage{Body: &pb.ServerMessage_Chat{Chat: &pb.ChatMessage{Seq: seq, Channel: channel, Text: text}}}
	}
	told := []*pb.ServerMessage{chat(1, "say", "hello"), chat(2, "party", "pull on three"), chat(3, "tell", "ready?")}
	for _, k := range []uint64{5, 3, 1} { // the last number read before: above, equal to and below the new space's 3
		c := &Client{results: map[string]*pb.IntentResult{}}
		for n := uint64(1); n <= k; n++ {
			c.soc.apply(chat(n, "say", "before"))
		}
		c.onEvent(&pb.Event{Seq: 1, Body: &pb.Event_SpaceChanged{SpaceChanged: &pb.SpaceChanged{Space: "next"}}})
		// The drop, and the resume on a new connection.
		c2 := &Client{results: map[string]*pb.IntentResult{}}
		c2.Adopt(c)
		mark := c2.soc.lastChat
		var missing []string
		for _, m := range told {
			if m.GetChat().GetSeq() <= mark {
				missing = append(missing, m.GetChat().GetChannel())
				continue
			}
			c2.soc.apply(m) // (given on the resume)
		}
		if len(missing) != 0 {
			t.Errorf("last read %d before the crossing: the resume named %d and the new space's %v were never given", k, mark, missing)
		}
		// Each is given once: a second resume names the last of them.
		if c2.soc.lastChat != 3 {
			t.Errorf("last read %d: after the resume the mark is %d, want 3", k, c2.soc.lastChat)
		}
	}
}
