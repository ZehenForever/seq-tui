// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package agentkit

import (
	"context"
	"fmt"
	"testing"
	"time"

	pb "github.com/ZehenForever/seq-tui/protocol/seqv1"
)

// visitLog is a client fed a play the way the server numbers it: every space
// the character enters numbers its events from 1 again. Tobias greets a level-2 character as #278 on the first
// stay in the Downs; the character goes into town and back out, and the Downs
// now count from 1.
func visitLog(t *testing.T) *Client {
	t.Helper()
	c := &Client{changed: make(chan struct{}), results: map[string]*pb.IntentResult{}}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.onSnapshot(snapAt("downs", 276))
	c.onEvent(&pb.Event{Seq: 277, Body: &pb.Event_Reward{Reward: &pb.Reward{Kind: "xp"}}})
	c.onEvent(dialogue(278, "tobias", "You're not from round here."))
	c.onEvent(&pb.Event{Seq: 1, Body: &pb.Event_SpaceChanged{SpaceChanged: &pb.SpaceChanged{Space: "town"}}})
	c.onSnapshot(snapAt("town", 1))
	c.onEvent(&pb.Event{Seq: 2, Body: &pb.Event_Reward{Reward: &pb.Reward{Kind: "xp"}}})
	c.onEvent(&pb.Event{Seq: 1, Body: &pb.Event_SpaceChanged{SpaceChanged: &pb.SpaceChanged{Space: "downs"}}})
	c.onSnapshot(snapAt("downs", 1))
	c.onEvent(&pb.Event{Seq: 2, Body: &pb.Event_Reward{Reward: &pb.Reward{Kind: "level"}}})
	return c
}

func snapAt(space string, seq uint64) *pb.Snapshot {
	return &pb.Snapshot{Space: space, Seq: seq, Self: &pb.SelfState{Entity: &pb.EntityState{Id: "brann", Pos: &pb.Pos{}}}}
}

func dialogue(seq uint64, npc, line string) *pb.Event {
	return &pb.Event{Seq: seq, Body: &pb.Event_Dialogue{Dialogue: &pb.Dialogue{Npc: npc, Lines: []string{line}}}}
}

func isDialogue(e *pb.Event) bool { return e.GetDialogue() != nil }

// After a door out and back, a wait from the character's last event
// number never takes the dialogue of the earlier stay, numbered higher; it takes
// the NPC's new answer. Each way of waiting is asked: by number (WaitEventAfter,
// WaitOr, as wait_for_event and talk_to did) and by cursor.
func TestAWaitAfterADoorOutAndBackTakesOnlyTheNewDialogue(t *testing.T) {
	waits := map[string]func(ctx context.Context, c *Client, seq uint64, cur Cursor) (*pb.Event, error){
		"WaitEventAfter": func(ctx context.Context, c *Client, seq uint64, _ Cursor) (*pb.Event, error) {
			return c.WaitEventAfter(ctx, "dialogue", seq, isDialogue)
		},
		"WaitOr": func(ctx context.Context, c *Client, seq uint64, _ Cursor) (*pb.Event, error) {
			e, _, err := c.WaitOr(ctx, "dialogue", seq, isDialogue, nil, nil)
			return e, err
		},
		"WaitEventSince": func(ctx context.Context, c *Client, _ uint64, cur Cursor) (*pb.Event, error) {
			e, _, err := c.WaitEventSince(ctx, "dialogue", cur, isDialogue)
			return e, err
		},
		"WaitOrSince": func(ctx context.Context, c *Client, _ uint64, cur Cursor) (*pb.Event, error) {
			e, _, _, err := c.WaitOrSince(ctx, "dialogue", cur, isDialogue, nil, nil)
			return e, err
		},
	}
	for name, wait := range waits {
		t.Run(name, func(t *testing.T) {
			c := visitLog(t)
			seq, cur := c.LastSeq(), c.Cursor()
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
			e, err := wait(ctx, c, seq, cur)
			cancel()
			if err == nil {
				t.Fatalf("took %d:%v from the earlier stay", e.GetSeq(), e.GetDialogue().GetLines())
			}
			c.mu.Lock()
			c.onEvent(dialogue(3, "tobias", "Tamsin sent you?"))
			c.wake()
			c.mu.Unlock()
			ctx, cancel = context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			e, err = wait(ctx, c, seq, cur)
			if err != nil || e.GetDialogue().GetLines()[0] != "Tamsin sent you?" {
				t.Fatalf("got %v, %v; want the new dialogue", e, err)
			}
		})
	}
}

// A number is read in the visit it belongs to: one taken before a crossing
// still finds what came after it in the new space, numbered lower, and one
// taken in the current visit nothing of an earlier one.
func TestCursorAfterReadsANumberInItsVisit(t *testing.T) {
	c := visitLog(t)
	// The log: 0 #277 reward, 1 #278 dialogue, 2 #1 town, 3 #2, 4 #1 downs, 5 #2.
	for _, tc := range []struct {
		seq  uint64
		want Cursor
	}{
		{0, 0},   // the start of the log
		{2, 6},   // the current stay's last number: nothing yet after it
		{1, 5},   // the current stay's crossing: its #2 follows
		{277, 1}, // taken in the first stay: its #278 and every later visit follow
		{278, 2},
		{900, 6}, // ahead of everything: what comes next
	} {
		if got := c.CursorAfter(tc.seq); got != tc.want {
			t.Errorf("CursorAfter(%d) = %d, want %d", tc.seq, got, tc.want)
		}
	}
}

// A cursor holds across a reconnect: the new connection adopts the log, so a
// place in it means the same events.
func TestACursorHoldsAcrossAReconnect(t *testing.T) {
	old := visitLog(t)
	cur := old.Cursor()
	nc := &Client{changed: make(chan struct{}), results: map[string]*pb.IntentResult{}}
	nc.Adopt(old)
	if got := nc.Cursor(); got != cur {
		t.Fatalf("cursor %d after the reconnect, %d before", got, cur)
	}
	if got := nc.CursorAfter(2); got != cur {
		t.Fatalf("CursorAfter(2) = %d after the reconnect, want %d", got, cur)
	}
	if evs := nc.EventsSince(cur - 1); len(evs) != 1 || evs[0].GetReward().GetKind() != "level" {
		t.Fatalf("EventsSince = %v", evs)
	}
}

// TestLogKeepsItsLast: a long play keeps only the last of its events, chat lines
// and intents (the driver grew to 17 GB), while a reader's positions stay
// those of the whole connection and a handoff's start is still found.
func TestLogKeepsItsLast(t *testing.T) {
	c := &Client{changed: make(chan struct{}), results: map[string]*pb.IntentResult{}}
	c.mu.Lock()
	c.onSnapshot(snapAt("town", 0))
	c.onEvent(&pb.Event{Seq: 1, Body: &pb.Event_HandoffChanged{HandoffChanged: &pb.HandoffChanged{Actor: "brann", State: HandoffOn}}})
	for i := 2; i <= 3*eventKeep; i++ {
		c.onEvent(&pb.Event{Seq: uint64(i)})
	}
	for i := 0; i < 3*chatKeep; i++ {
		c.soc.apply(&pb.ServerMessage{Body: &pb.ServerMessage_Chat{Chat: &pb.ChatMessage{Text: "hail"}}})
		c.soc.apply(&pb.ServerMessage{Body: &pb.ServerMessage_SocialResult{SocialResult: &pb.SocialResult{RequestId: string(rune('a'+i%26)) + string(rune(i))}}})
	}
	for i := 0; i < 3*intentKeep; i++ {
		id := string(rune(i + 1))
		c.addSent(id)
		c.results[id] = &pb.IntentResult{IntentId: id}
	}
	c.addSent("last")
	c.mu.Unlock()

	if n := len(c.events); n >= 2*eventKeep || c.evEnd() != 3*eventKeep {
		t.Fatalf("events kept %d of %d", n, c.evEnd())
	}
	at := c.Cursor()
	c.mu.Lock()
	c.onEvent(&pb.Event{Seq: 3*eventKeep + 1})
	c.mu.Unlock()
	if evs := c.EventsSince(at); len(evs) != 1 || evs[0].GetSeq() != 3*eventKeep+1 {
		t.Fatalf("since a cursor: %v", evs)
	}
	if at := c.CursorAfter(3 * eventKeep); at != Cursor(3*eventKeep) {
		t.Fatalf("cursor after the last but one: %d", at)
	}
	evs, chats, _, _ := c.Feed(3*eventKeep, 3*chatKeep-1, 0)
	if len(evs) != 1 || len(chats) != 1 {
		t.Fatalf("feed from absolute counts: %d events, %d chats", len(evs), len(chats))
	}
	if n := c.ChatCount(); n != 3*chatKeep || len(c.Chat()) >= 2*chatKeep {
		t.Fatalf("chat: %d lines, %d kept", n, len(c.Chat()))
	}
	if len(c.soc.results) >= 2*answerKeep || len(c.sent) >= 2*intentKeep || len(c.results) > len(c.sent) {
		t.Fatalf("answers %d, intents %d, results %d", len(c.soc.results), len(c.sent), len(c.results))
	}
	if ReturnSummary("brann", c.HandoffEvents(), nil) == nil {
		t.Fatal("the handoff's start fell out of the log")
	}
}

// A reader that keeps the position each read hands back reads every entry once,
// in order, through more than two trims of each log; one that fell further
// behind than the keep starts at the oldest entry kept.
func TestReadersKeepTheirPlaceThroughTrims(t *testing.T) {
	c := &Client{changed: make(chan struct{}), results: map[string]*pb.IntentResult{}}
	type log struct {
		name string
		keep int
		add  func(i int)
		read func(pos int) (got []int, end int)
	}
	for _, l := range []log{
		{"chat", chatKeep, func(i int) {
			c.soc.apply(&pb.ServerMessage{Body: &pb.ServerMessage_Chat{Chat: &pb.ChatMessage{Seq: uint64(i)}}})
		}, func(pos int) (got []int, end int) {
			ms, end := c.ChatSince(pos)
			for _, m := range ms {
				got = append(got, int(m.GetSeq()))
			}
			return got, end
		}},
		{"notices", noticeKeep, func(i int) {
			c.soc.apply(&pb.ServerMessage{Body: &pb.ServerMessage_Notice{Notice: &pb.SocialNotice{Text: fmt.Sprint(i)}}})
		}, func(pos int) (got []int, end int) {
			ns, end := c.NoticesSince(pos)
			for _, n := range ns {
				var v int
				fmt.Sscan(n.GetText(), &v)
				got = append(got, v)
			}
			return got, end
		}},
		{"intents", intentKeep, func(i int) { c.addSent(fmt.Sprint(i)) }, func(pos int) (got []int, end int) {
			ids, end := c.SentSince(pos)
			for _, id := range ids {
				var v int
				fmt.Sscan(id, &v)
				got = append(got, v)
			}
			return got, end
		}},
		{"events", eventKeep, func(i int) { c.addEvent(&pb.Event{Seq: uint64(i)}) }, func(pos int) (got []int, end int) {
			evs, at := c.EventsFrom(Cursor(pos))
			for _, e := range evs {
				got = append(got, int(e.GetSeq()))
			}
			return got, int(at)
		}},
	} {
		pos, next, step := 0, 0, l.keep/3
		for i := 0; i < 5*l.keep; i++ {
			c.mu.Lock()
			l.add(i)
			c.mu.Unlock()
			if i%step != 0 {
				continue
			}
			var got []int
			got, pos = l.read(pos)
			for _, v := range got {
				if v != next {
					t.Fatalf("%s: read %d, want %d", l.name, v, next)
				}
				next++
			}
		}
		if got, _ := l.read(pos); len(got) != 5*l.keep-next || pos != next {
			t.Fatalf("%s: %d left at %d, read up to %d", l.name, len(got), pos, next)
		}
		if got, end := l.read(0); end != 5*l.keep || len(got) == 0 || got[0] != end-len(got) {
			t.Fatalf("%s: far behind: %d entries ending at %d", l.name, len(got), end)
		}
	}
}
