// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package agentkit

import (
	pb "github.com/ZehenForever/seq-tui/protocol/seqv1"
)

// A client kept every event, chat line, notice, intent id and answer it was
// ever told: a town client is told some 150 events a second, and 200 of them
// held 17 GB after twenty minutes. Each log now keeps its last
// entries. A log is trimmed when it reaches twice its keep, back to its keep,
// so a reader no more than its keep behind the end never misses an entry, and
// the copy is paid once in every keep arrivals.
//
// Positions in a log stay absolute: a Cursor, Feed's counts, WaitChat's and
// WaitNotice's after, and a snapshot's or delta's After count from the start
// of the connection (a resume included), as before, and an entry that fell out
// is simply no longer returned.
const (
	// eventKeep is how many events the log keeps: half a minute of a busy
	// town, hours of a turn-based instance.
	eventKeep = 4096
	// chatKeep and noticeKeep are the chat lines and notices kept.
	chatKeep   = 1024
	noticeKeep = 256
	// intentKeep is how many intent ids sent are kept, and with them their
	// results.
	intentKeep = 4096
	// answerKeep is how many answers to requests (social results, who,
	// whois, friends, item searches and the like) are kept.
	answerKeep = 256
	// faultKeep is how many faults and pongs are kept.
	faultKeep = 256
	// handoffKeep is how many handoff events that fell out of the event log
	// are kept for the handoff's summary (HandoffEvents).
	handoffKeep = 64
)

// keepLast trims s to its last keep entries once it holds twice that, and says
// how many it dropped. The kept entries are copied, so the dropped ones can be
// collected.
func keepLast[T any](s []T, keep int) ([]T, int) {
	if len(s) < 2*keep {
		return s, 0
	}
	n := len(s) - keep
	return append(make([]T, 0, 2*keep), s[n:]...), n
}

// logFrom is the part of a log kept from absolute position pos, where base
// entries have been dropped.
func logFrom[T any](s []T, base, pos int) []T {
	return s[min(max(pos-base, 0), len(s)):]
}

// evEnd is the log's end: the number of events of the whole connection. The
// caller holds c.mu.
func (c *Client) evEnd() int { return c.evBase + len(c.events) }

// addEvent appends an event to the log and trims it. The caller holds c.mu.
func (c *Client) addEvent(ev *pb.Event) {
	c.events = append(c.events, ev)
	if len(c.events) < 2*eventKeep {
		return
	}
	for _, e := range c.events[:len(c.events)-eventKeep] {
		if e.GetHandoffChanged() != nil {
			c.handoffs = append(c.handoffs, e)
		}
	}
	if len(c.handoffs) > handoffKeep {
		c.handoffs = append([]*pb.Event(nil), c.handoffs[len(c.handoffs)-handoffKeep:]...)
	}
	var n int
	c.events, n = keepLast(c.events, eventKeep)
	c.evBase += n
}

// addSent notes an intent id sent, and trims the ids and the results with
// them. The caller holds c.mu.
func (c *Client) addSent(id string) {
	c.sent = append(c.sent, id)
	var n int
	c.sent, n = keepLast(c.sent, intentKeep)
	c.sentBase += n
	if n == 0 && len(c.results) < 2*intentKeep {
		return
	}
	keep := make(map[string]bool, len(c.sent))
	for _, id := range c.sent {
		keep[id] = true
	}
	for id := range c.results {
		if !keep[id] {
			delete(c.results, id)
		}
	}
}

// HandoffEvents is the log as a handoff's summary reads it: the handoff
// events that fell out of the log, then the log.
func (c *Client) HandoffEvents() []*pb.Event {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append(append([]*pb.Event(nil), c.handoffs...), c.events...)
}

// NoticeCount is the number of notices of the whole connection: what
// WaitNotice's after counts.
func (c *Client) NoticeCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.soc.noticeBase + len(c.soc.notices)
}

// ChatCount is the number of chat lines of the whole connection: what
// WaitChat's after counts.
func (c *Client) ChatCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.soc.chatBase + len(c.soc.chat)
}

// ChatSince is the chat lines after absolute position pos, oldest first, and
// the position after them (ChatCount): a reader keeps that, never the length of
// what it was given, which is short of it once the log has been trimmed. A
// reader that fell further behind than chatKeep starts at the oldest line kept.
func (c *Client) ChatSince(pos int) ([]*pb.ChatMessage, int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]*pb.ChatMessage(nil), logFrom(c.soc.chat, c.soc.chatBase, pos)...), c.soc.chatBase + len(c.soc.chat)
}

// NoticesSince is ChatSince for the notices.
func (c *Client) NoticesSince(pos int) ([]*pb.SocialNotice, int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]*pb.SocialNotice(nil), logFrom(c.soc.notices, c.soc.noticeBase, pos)...), c.soc.noticeBase + len(c.soc.notices)
}

// SentCount is the number of intent ids sent on the whole connection.
func (c *Client) SentCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.sentBase + len(c.sent)
}

// SentSince is ChatSince for the intent ids sent.
func (c *Client) SentSince(pos int) ([]string, int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), logFrom(c.sent, c.sentBase, pos)...), c.sentBase + len(c.sent)
}

// answered remembers an answer to a request in its map, and forgets the oldest
// answers past answerKeep.
func answered[V any](s *socialState, m *map[string]V, id string, v V) {
	if *m == nil {
		*m = map[string]V{}
	}
	if _, ok := (*m)[id]; !ok {
		mm := *m
		s.answers = append(s.answers, func() { delete(mm, id) })
	}
	(*m)[id] = v
	if len(s.answers) >= 2*answerKeep {
		n := len(s.answers) - answerKeep
		for _, f := range s.answers[:n] {
			f()
		}
		s.answers = append([]func(){}, s.answers[n:]...)
	}
}
