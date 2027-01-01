// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package agentkit

import (
	"context"

	pb "github.com/ZehenForever/seq-tui/protocol/seqv1"
)

// A Cursor is a place in the client's log of events: how many events the log
// held when it was taken. The log is the agent's whole play session, kept across
// a reconnect (Adopt), so a cursor never goes backwards and never means two
// places. An event's number cannot do that: the numbers begin again in every
// space the character enters (a door out and back gives #1 each time), so a
// number taken now can be lower than an event's from an earlier visit.
type Cursor uint64

// visit is a run of the log that shares one numbering: the character's stay in
// one space, from the snapshot (or the space_changed event) that began it.
type visit struct {
	at    int    // the log position of its first event
	space string // the space
	last  uint64 // the highest number it has reached (its snapshot's included)
}

// visit is the current visit, nil before the first. The caller holds c.mu.
func (c *Client) visit() *visit {
	if len(c.visits) == 0 {
		return nil
	}
	return &c.visits[len(c.visits)-1]
}

// beginVisit starts a visit at the end of the log. The caller holds c.mu.
func (c *Client) beginVisit(space string, seq uint64) {
	c.visits = append(c.visits, visit{at: c.evEnd(), space: space, last: seq})
	if len(c.visits) > visitKeep {
		c.visits = append([]visit(nil), c.visits[len(c.visits)-visitKeep:]...)
	}
}

// visitNumbered notes a number the current visit reached. The caller holds c.mu.
func (c *Client) visitNumbered(seq uint64) {
	if v := c.visit(); v != nil {
		v.last = max(v.last, seq)
	} else {
		c.visits = append(c.visits, visit{last: seq}) // events before any snapshot
	}
}

// visitKeep is how many visits the client remembers for CursorAfter: an event
// number is read in one of the last visitKeep.
const visitKeep = 256

// Cursor is the place in the log now: an event that arrives from here on is
// after it.
func (c *Client) Cursor() Cursor {
	c.mu.Lock()
	defer c.mu.Unlock()
	return Cursor(c.evEnd())
}

// CursorAfter is the place just after the event numbered seq, read in the visit
// that number belongs to: the latest visit whose numbers reached it (the current
// one when seq is LastSeq). Every event of a later visit is after it; no event
// of an earlier visit is. 0 is the start of the log.
func (c *Client) CursorAfter(seq uint64) Cursor {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cursorAfter(seq)
}

func (c *Client) cursorAfter(seq uint64) Cursor {
	if seq == 0 {
		return 0
	}
	for i := len(c.visits) - 1; i >= 0; i-- {
		v := c.visits[i]
		if v.last < seq {
			continue
		}
		end := c.evEnd()
		if i+1 < len(c.visits) {
			end = c.visits[i+1].at
		}
		at := max(v.at, c.evBase) // (the events dropped from the log are before every cursor read now)
		for at < end && c.events[at-c.evBase].GetSeq() <= seq {
			at++
		}
		return Cursor(at)
	}
	// No visit reached it: the number is ahead of everything seen. What comes
	// next is after it.
	return Cursor(c.evEnd())
}

// WaitEventSince waits for an event that arrived after the cursor for which
// pred holds, and returns it with the cursor just after it.
func (c *Client) WaitEventSince(ctx context.Context, what string, since Cursor, pred func(*pb.Event) bool) (*pb.Event, Cursor, error) {
	var found *pb.Event
	at := since
	err := c.wait(ctx, what, false, func() bool {
		for i, e := range logFrom(c.events, c.evBase, int(since)) {
			if pred(e) {
				found, at = e, Cursor(max(int(since), c.evBase)+i+1)
				return true
			}
		}
		return false
	})
	return found, at, err
}

// WaitOrSince is WaitOr from a cursor: an event after the cursor for which
// match holds, or cond on the replica, or an event after the cursor for which
// wake holds. It returns the cursor just after the event it returns, or the
// cursor now when cond held.
func (c *Client) WaitOrSince(ctx context.Context, what string, since Cursor, match func(*pb.Event) bool, cond func(*Replica) bool, wake func(*pb.Event) bool) (found, woke *pb.Event, at Cursor, err error) {
	at = since
	err = c.wait(ctx, what, false, func() bool {
		first := max(int(since), c.evBase)
		for i, e := range logFrom(c.events, c.evBase, int(since)) {
			if match != nil && match(e) {
				found, at = e, Cursor(first+i+1)
				return true
			}
			if wake != nil && wake(e) {
				woke, at = e, Cursor(first+i+1)
				return true
			}
		}
		if cond != nil && c.replica != nil && cond(c.replica) {
			at = max(since, Cursor(c.evEnd()))
			return true
		}
		return false
	})
	return found, woke, at, err
}

// EventsFrom is EventsSince with the cursor after them, read together: a
// reader keeps that cursor, never one moved on by the number of events it was
// given, which is short of the log's end once the log has been trimmed.
func (c *Client) EventsFrom(since Cursor) ([]*pb.Event, Cursor) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]*pb.Event(nil), logFrom(c.events, c.evBase, int(since))...), Cursor(c.evEnd())
}

// EventsSince returns the events that arrived after the cursor, oldest first.
func (c *Client) EventsSince(since Cursor) []*pb.Event {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]*pb.Event(nil), logFrom(c.events, c.evBase, int(since))...)
}
