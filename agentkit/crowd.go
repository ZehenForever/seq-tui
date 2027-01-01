// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package agentkit

import (
	"context"
	"fmt"
	"sync/atomic"

	pb "github.com/ZehenForever/seq-tui/protocol/seqv1"
)

// The crowd's two asks. In a crowd the server sends a player at most 24 other characters
// (the party, the target and anyone in its fight always); SelfState.crowd counts the rest in view.

var showIDs atomic.Uint64

// ShowCharacter asks the server to send the character named, one in view the crowd left out (the
// speaker of a say line, say), and waits for the answer. It is sent until it leaves view, another
// is asked for, or 30 seconds pass. A refusal is in the reply, not an error: Shown false (no such
// character in view that this player may see: the server does not say why), Limited when asked
// more than once a second.
func (c *Client) ShowCharacter(ctx context.Context, name string) (*pb.ShowCharacterReply, error) {
	id := fmt.Sprintf("v%d", showIDs.Add(1))
	c.mu.Lock()
	errs := len(c.errs)
	c.mu.Unlock()
	req := &pb.ShowCharacter{RequestId: id, Name: name}
	if err := c.send(ctx, &pb.ClientMessage{Body: &pb.ClientMessage_ShowCharacter{ShowCharacter: req}}); err != nil {
		return nil, err
	}
	var rep *pb.ShowCharacterReply
	if err := c.wait(ctx, "the answer to a show_character request", false, func() bool {
		rep = c.soc.shows[id]
		return rep != nil || len(c.errs) > errs
	}); err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if rep == nil {
		return nil, fmt.Errorf("show_character refused: %v", c.errs[len(c.errs)-1])
	}
	delete(c.soc.shows, id)
	return rep, nil
}

// CrowdSize asks the server to send at most size other characters (16 or 8, for a weak machine),
// never more than its own 24; 0 is back to 24. It holds for the connection, across zones. There
// is no answer: SelfState.crowd grows by those left out.
func (c *Client) CrowdSize(ctx context.Context, size int) error {
	return c.send(ctx, &pb.ClientMessage{Body: &pb.ClientMessage_CrowdSize{CrowdSize: &pb.CrowdSize{Size: uint32(max(size, 0))}}})
}

// ShowCharacter is Client.ShowCharacter, reconnecting first if the connection dropped.
func (a *Agent) ShowCharacter(ctx context.Context, name string) (*pb.ShowCharacterReply, error) {
	if err := a.ready(ctx); err != nil {
		return nil, err
	}
	return a.Client().ShowCharacter(ctx, name)
}

// CrowdSize is Client.CrowdSize, reconnecting first if the connection dropped. A reconnect is a
// new connection: ask again after one.
func (a *Agent) CrowdSize(ctx context.Context, size int) error {
	if err := a.ready(ctx); err != nil {
		return err
	}
	return a.Client().CrowdSize(ctx, size)
}

// ready is what each of an agent's requests does first: refused once logged out, reconnected if
// the connection dropped.
func (a *Agent) ready(ctx context.Context) error {
	if a.LoggedOut() {
		return ErrLoggedOut
	}
	if closed, _ := a.Client().Closed(); closed {
		return a.Reconnect(ctx)
	}
	return nil
}
