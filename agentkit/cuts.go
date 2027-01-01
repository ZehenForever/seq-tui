// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package agentkit

import (
	"context"
	"errors"
	"slices"
	"strings"

	pb "github.com/ZehenForever/seq-tui/protocol/seqv1"
)

// What the server says when it cuts a connection or refuses a login:
// an UNAUTHENTICATED error whose message is either a code
// ("credential_revoked", "invite_revoked", the words for a bad credential) or words for the
// player (a ban, a suspension, a game master's kick). The agent keeps them so a
// tool can say what happened, in the server's own words, and stop retrying
// where retrying cannot help.

// Cut is one such message.
type Cut struct {
	// Text is the server's message, as sent.
	Text string
	// Final says that reconnecting will not be allowed: a ban, a suspension, a
	// revoked credential or invitation. A game master's kick is not final.
	Final bool
}

// blockedPrefix begins the words the server gives a banned or suspended
// account (server.BlockText).
const blockedPrefix = "This account "

// BadCredentialWords are the words the server refuses a bad credential with: a
// newer server's, then an older one's, which a newer agentkit still meets.
var BadCredentialWords = []string{
	"That sign-in has expired or is not valid. Sign in again.",
	"bad credential",
}

// IsBadCredential says whether text is the server's refusal of a bad credential,
// in the words of any server.
func IsBadCredential(text string) bool { return slices.Contains(BadCredentialWords, text) }

// ClassifyCut says what a server message means for reconnecting.
func ClassifyCut(text string) Cut {
	final := text == "credential_revoked" || text == "invite_revoked" || IsBadCredential(text) ||
		strings.HasPrefix(text, blockedPrefix)
	return Cut{Text: text, Final: final}
}

// harvest takes the cuts the connection has received since the last time. A
// final one bars the agent. The caller holds a.mu.
func (a *Agent) harvest(c *Client) {
	if errs := c.Errors(); len(errs) > a.takenSeen && c == a.c {
		for _, e := range errs[a.takenSeen:] {
			if e.GetCode() == pb.ErrorCode_ERROR_CODE_TAKEN_OVER {
				a.taken = &TakenOver{Text: e.GetMessage(), By: e.GetBy()}
			}
		}
		a.takenSeen = len(errs)
	}
	c.mu.Lock()
	texts := c.cuts[c.cutsTaken:]
	c.cutsTaken = len(c.cuts)
	c.mu.Unlock()
	for _, t := range texts {
		cut := ClassifyCut(t)
		a.cuts = append(a.cuts, cut)
		if cut.Final {
			a.barred = t
		}
	}
}

// TakenOver is the end the server gives a session whose character the player
// opened in another client.
type TakenOver struct {
	// Text is the server's words, after the "taken_over: " code: "Aria is now being played from another
	// client (browser)." (an older server: "Aria was opened in another window (browser, just now)").
	Text string
	// By is the kind of client that took the character: "browser", "terminal", "agent" or "other".
	By string
}

func (t *TakenOver) err() error { return &TakenOverError{Text: t.Text, By: t.By} }

// TakenOverError is what every call returns, and what no reconnect mends, once
// the character was taken over: the agent does not resume by itself (two clients
// would take it from each other for ever). Retake takes the character back.
type TakenOverError struct{ Text, By string }

func (e *TakenOverError) Error() string { return e.Text }

// IsTakenOver says whether err is a TakenOverError.
func IsTakenOver(err error) bool {
	var t *TakenOverError
	return errors.As(err, &t)
}

// TakenOver says whether the session ended because the character was opened in
// another client, and how the server put it.
func (a *Agent) TakenOver() (TakenOver, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.harvest(a.c)
	if a.taken == nil {
		return TakenOver{}, false
	}
	return *a.taken, true
}

// Retake takes the character back after TakenOver: a deliberate reconnect on
// the same session, which the server answers with a fresh select.
func (a *Agent) Retake(ctx context.Context) error {
	a.mu.Lock()
	a.harvest(a.c)
	a.taken = nil
	a.takenSeen = len(a.c.Errors())
	a.mu.Unlock()
	return a.Reconnect(ctx)
}

// TakeCuts returns the cuts the server has made or refused with since the last
// call, oldest first, each once.
func (a *Agent) TakeCuts() []Cut {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.harvest(a.c)
	out := a.cuts
	a.cuts = nil
	return out
}

// Barred is what the server said when it refused the character for good (a ban,
// a suspension, a revoked credential), or "". Every call after that is refused
// with the same words, without another try at the connection.
func (a *Agent) Barred() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.harvest(a.c)
	return a.barred
}

func (a *Agent) barredError() error { return &BarredError{Text: a.barred} }

// BarredError is the refusal every call returns once the agent is barred.
type BarredError struct{ Text string }

func (e *BarredError) Error() string {
	return "the server has disconnected you and will not let you back: " + e.Text
}

// IsBarred says whether err is a BarredError.
func IsBarred(err error) bool {
	var b *BarredError
	return errors.As(err, &b)
}
