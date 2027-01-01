// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package agentkit

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// The login queue. A server that cannot take an arrival now holds a select (or a
// resume) in a first-in, first-out line instead of entering: the client is told
// its place as an announcement of kind QueueKind, and again as the place
// changes, and the snapshot comes when its turn comes. Nothing is refused:
// the connection only has to stay open, since leaving gives the place up.

// QueueKind is the announcement kind of a place in the login queue.
const QueueKind = "queue"

// QueuedError is a Select whose context ended while the connection waits in the
// login queue. The select stands: the snapshot comes when a place frees, and
// selecting the same character again on the same connection keeps the place
// and waits on.
type QueuedError struct {
	// Line is the server's words; Place the place in line they give (1 is next,
	// 0 if the words carry none).
	Line  string
	Place int
}

func (e *QueuedError) Error() string {
	return fmt.Sprintf("waiting in the login queue: %s", e.Line)
}

// QueuePlace is the place in line a queue announcement gives: the first number
// in its words (0 if none).
func QueuePlace(text string) int {
	i := strings.IndexAny(text, "0123456789")
	if i < 0 {
		return 0
	}
	j := i
	for j < len(text) && text[j] >= '0' && text[j] <= '9' {
		j++
	}
	n, _ := strconv.Atoi(text[i:j])
	return n
}

// QueueLine is the login queue's last word while the connection waits to enter
// the world, or "" when it does not wait.
func (c *Client) QueueLine() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.soc.queue
}

// QueueFirstPlace is the first place in line this connection was told, or 0 if
// it never waited.
func (c *Client) QueueFirstPlace() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.soc.queueFirst
}

// QueueFirstAt is when this connection was first told its place (zero if it
// never waited): about when it joined the line.
func (c *Client) QueueFirstAt() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.soc.queueAt
}
