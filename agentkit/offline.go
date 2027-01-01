// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package agentkit

import (
	"context"
	"fmt"
	"sync/atomic"

	pb "github.com/ZehenForever/seq-tui/protocol/seqv1"
)

// Offline assignments: the server works one out off the map while nobody is
// connected. The character sets it in the world, standing in a town or at its bind point (SetOffline), and then
// leaves the world as at a logout; any session of the account, the agent's included, reads how it goes and its
// report, and may bring it home (Client.Assignments), as the account page does for its player. Signing in to the
// character also brings it home, with the result applied in the join.

// SetAssignment is the intent that sets an offline assignment for the character (see the protocol's
// SetAssignment).
func SetAssignment(sa *pb.SetAssignment) Intent {
	return func(m *pb.Intent) { m.Body = &pb.Intent_SetAssignment{SetAssignment: sa} }
}

// OfflineRefusedError is an offline assignment, or a request about one, the server refused: Reason is its reason
// (offline_no_rate, offline_where, offline_open, account_limit, rate_limited, no_assignment and the like).
type OfflineRefusedError struct{ Reason string }

func (e *OfflineRefusedError) Error() string {
	return "refused: " + e.Reason
}

// SetOffline sets an offline assignment for the character this agent plays. Accepted, the character leaves the
// world as at a logout: the agent is logged out (LoggedOut) and is never brought back by a reconnect, which would
// sign in to the character and so bring it home at once. Refused, the character plays on and the error is an
// *OfflineRefusedError.
func (a *Agent) SetOffline(ctx context.Context, sa *pb.SetAssignment) error {
	r, err := a.Do(ctx, "offline", SetAssignment(sa))
	if err != nil {
		return err
	}
	if !r.GetAccepted() {
		return &OfflineRefusedError{Reason: r.GetReason()}
	}
	a.mu.Lock()
	a.loggedOut = true
	a.mu.Unlock()
	_, _, _ = a.Client().EndedWithReason(ctx) // (the server ends the connection once the character has left)
	return nil
}

var assignmentsIDs atomic.Uint64

// Assignments reads the account's offline assignments, or with stop (a character's id or name) brings that one
// home now and answers it. A refusal is an *OfflineRefusedError.
func (c *Client) Assignments(ctx context.Context, stop string) ([]*pb.OfflineAssignment, error) {
	id := fmt.Sprintf("o%d", assignmentsIDs.Add(1))
	c.mu.Lock()
	errs := len(c.errs)
	c.mu.Unlock()
	req := &pb.AssignmentsRequest{RequestId: id, Stop: stop}
	if err := c.send(ctx, &pb.ClientMessage{Body: &pb.ClientMessage_Assignments{Assignments: req}}); err != nil {
		return nil, err
	}
	var rep *pb.AssignmentsReply
	if err := c.wait(ctx, "the answer about offline assignments", false, func() bool {
		rep = c.soc.assignments[id]
		return rep != nil || len(c.errs) > errs
	}); err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if rep == nil {
		return nil, fmt.Errorf("offline assignments: %v", c.errs[len(c.errs)-1])
	}
	delete(c.soc.assignments, id)
	if rep.GetRefused() != "" {
		return nil, &OfflineRefusedError{Reason: rep.GetRefused()}
	}
	return rep.GetAssignments(), nil
}

// OfflineAssignments reads the account's offline assignments, or brings the character stop names home
// (Client.Assignments), on a mended connection. It needs no character selected, but a logged-out agent has no
// connection: connect afresh first.
func (a *Agent) OfflineAssignments(ctx context.Context, stop string) (out []*pb.OfflineAssignment, err error) {
	err = a.Mended(ctx, func(c *Client) (err error) {
		out, err = c.Assignments(ctx, stop)
		return err
	})
	return out, err
}
