// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package agentkit

import (
	"context"
	"fmt"
	"sync/atomic"

	pb "github.com/ZehenForever/seq-tui/protocol/seqv1"
)

var itemSearchIDs atomic.Uint64

// GM says whether the server told this connection that its account may use GM commands. It is
// false until the server says so, and a server never says it of an account that may not.
func (c *Client) GM() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.soc.gm
}

// ItemSearch sends a game master's item search and waits for its reply. A refusal ("not_gm",
// "unavailable", "slow_down") is in the reply (Refused), not an error. The request id is set here when
// the request has none.
func (c *Client) ItemSearch(ctx context.Context, req *pb.ItemSearch) (*pb.ItemSearchReply, error) {
	if req.GetRequestId() == "" {
		req.RequestId = fmt.Sprintf("i%d", itemSearchIDs.Add(1))
	}
	id := req.GetRequestId()
	c.mu.Lock()
	errs := len(c.errs)
	c.mu.Unlock()
	if err := c.send(ctx, &pb.ClientMessage{Body: &pb.ClientMessage_ItemSearch{ItemSearch: req}}); err != nil {
		return nil, err
	}
	var rep *pb.ItemSearchReply
	if err := c.wait(ctx, "the answer to an item search", false, func() bool {
		rep = c.soc.itemSearch[id]
		return rep != nil || len(c.errs) > errs
	}); err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if rep == nil {
		return nil, fmt.Errorf("item search refused: %v", c.errs[len(c.errs)-1])
	}
	delete(c.soc.itemSearch, id)
	return rep, nil
}

// WaitGM waits until the server has told the connection its account may use GM commands. A connection the
// server never tells waits until ctx ends.
func (c *Client) WaitGM(ctx context.Context) error {
	return c.wait(ctx, "the GM status", false, func() bool { return c.soc.gm })
}
