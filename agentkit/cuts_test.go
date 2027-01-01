// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package agentkit

import (
	"context"
	"testing"

	pb "github.com/ZehenForever/seq-tui/protocol/seqv1"
)

// What the server says when it cuts or refuses is classed by its words: a ban,
// a suspension and a revoked credential are final; a game master's kick is not.
func TestClassifyCut(t *testing.T) {
	for _, c := range []struct {
		text  string
		final bool
	}{
		{"This account has been banned from the server.", true},
		{"This account is suspended until 2026-11-01 10:00 UTC.", true},
		{"credential_revoked", true},
		{"invite_revoked", true},
		{"bad credential", true}, // (an older server's words)
		{"That sign-in has expired or is not valid. Sign in again.", true},
		{"A game master disconnected you. You may reconnect; please keep to the server rules.", false},
		{"hello timeout", false},
	} {
		if got := ClassifyCut(c.text); got.Final != c.final || got.Text != c.text {
			t.Errorf("%q: %+v, want final %v", c.text, got, c.final)
		}
	}
}

// An announcement is kept, oldest first; other bodies do not add to them.
func TestAnnouncementsAreKept(t *testing.T) {
	var s socialState
	for _, text := range []string{"one", "two"} {
		s.apply(&pb.ServerMessage{Body: &pb.ServerMessage_Announcement{Announcement: &pb.Announcement{Text: text}}})
	}
	s.apply(&pb.ServerMessage{Body: &pb.ServerMessage_Status{Status: &pb.StatusState{Status: "away"}}})
	if len(s.announcements) != 2 || s.announcements[0] != "one" || s.announcements[1] != "two" {
		t.Errorf("announcements %q", s.announcements)
	}
}

// A final cut bars the agent: each cut is taken once, and Barred keeps the words.
func TestAgentTakesCutsOnceAndBars(t *testing.T) {
	c := &Client{changed: make(chan struct{})}
	c.cuts = []string{"A game master disconnected you.", "This account has been banned from the server."}
	a := &Agent{c: c}
	got := a.TakeCuts()
	if len(got) != 2 || got[0].Final || !got[1].Final {
		t.Fatalf("cuts %+v", got)
	}
	if again := a.TakeCuts(); len(again) != 0 {
		t.Errorf("taken twice: %+v", again)
	}
	if a.Barred() != "This account has been banned from the server." {
		t.Errorf("barred %q", a.Barred())
	}
	if err := a.Reconnect(context.Background()); !IsBarred(err) {
		t.Errorf("reconnect: %v", err)
	}
}
