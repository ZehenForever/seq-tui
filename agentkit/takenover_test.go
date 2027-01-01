// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package agentkit

import (
	"context"
	"testing"

	pb "github.com/ZehenForever/seq-tui/protocol/seqv1"
)

// After taken_over the agent does not resume by itself: Reconnect answers with the server's words,
// and Retake clears it so that a deliberate reconnect may go ahead. It reads the takeover alike in a newer
// server's words and an older one's.
func TestTakenOverIsNotResumedByItself(t *testing.T) {
	for _, words := range []string{
		"taken_over: Aria is now being played from another client (browser).",
		"taken_over: Aria was opened in another window (browser, just now)", // (an older server)
	} {
		c := &Client{errs: []*pb.Error{{Code: pb.ErrorCode_ERROR_CODE_SELECT_REFUSED, Message: "character_in_use"}}}
		a := &Agent{c: c, selected: true}
		if _, ok := a.TakenOver(); ok {
			t.Fatal("taken over before the server said so")
		}
		c.errs = append(c.errs, &pb.Error{Code: pb.ErrorCode_ERROR_CODE_TAKEN_OVER, Message: words, By: "browser"})
		err := a.Reconnect(context.Background())
		if !IsTakenOver(err) || err.Error() != words {
			t.Fatalf("reconnect after taken_over: %v", err)
		}
		if got, ok := a.TakenOver(); !ok || got.By != "browser" || got.Text != words {
			t.Errorf("TakenOver() = %+v, %v", got, ok)
		}
		// (Retake clears the mark before it reconnects; the dial itself needs a server, so only the mark is checked.)
		a.mu.Lock()
		a.taken = nil
		a.mu.Unlock()
		if _, ok := a.TakenOver(); ok {
			t.Error("still taken over after the mark was cleared")
		}
	}
}
