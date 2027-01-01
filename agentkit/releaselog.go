// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package agentkit

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	pb "github.com/ZehenForever/seq-tui/protocol/seqv1"
)

var releaseLogIDs atomic.Uint64

// ReleaseLog asks for the release log: up to limit entries from offset, newest first (a limit of 0 takes
// the server's default, at most 50). The reply names the release in service, so a client can tell a new release from
// one it has already shown. A refusal ("unavailable") is in the reply (Refused), not an error.
func (c *Client) ReleaseLog(ctx context.Context, limit, offset uint32) (*pb.ReleaseLogReply, error) {
	id := fmt.Sprintf("r%d", releaseLogIDs.Add(1))
	c.mu.Lock()
	errs := len(c.errs)
	c.mu.Unlock()
	req := &pb.ReleaseLogRequest{RequestId: id, Limit: limit, Offset: offset}
	if err := c.send(ctx, &pb.ClientMessage{Body: &pb.ClientMessage_ReleaseLog{ReleaseLog: req}}); err != nil {
		return nil, err
	}
	var rep *pb.ReleaseLogReply
	if err := c.wait(ctx, "the answer to a release log request", false, func() bool {
		rep = c.soc.releaseLog[id]
		return rep != nil || len(c.errs) > errs
	}); err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if rep == nil {
		return nil, fmt.Errorf("release log refused: %v", c.errs[len(c.errs)-1])
	}
	delete(c.soc.releaseLog, id)
	return rep, nil
}

// ReleaseLog asks for the release log.
func (a *Agent) ReleaseLog(ctx context.Context, limit, offset uint32) (*pb.ReleaseLogReply, error) {
	if a.LoggedOut() {
		return nil, ErrLoggedOut
	}
	if closed, _ := a.Client().Closed(); closed {
		if err := a.Reconnect(ctx); err != nil {
			return nil, err
		}
	}
	return a.Client().ReleaseLog(ctx, limit, offset)
}

// ReleaseLogText is the release log in words for an agent: the release in service, then each entry newest first
// with its date and bullets.
func ReleaseLogText(r *pb.ReleaseLogReply) string {
	if r.GetRefused() != "" {
		return "the release log is not available: " + r.GetRefused() + "."
	}
	var b strings.Builder
	if r.GetInService() != "" {
		fmt.Fprintf(&b, "In service now: %s.\n", r.GetInService())
	}
	if len(r.GetEntries()) == 0 {
		b.WriteString("No release notes yet.")
		return b.String()
	}
	fmt.Fprintf(&b, "%d of %d release entries, newest first:", len(r.GetEntries()), r.GetTotal())
	for _, e := range r.GetEntries() {
		fmt.Fprintf(&b, "\n%s (in service %s)", e.GetRelease(), time.UnixMilli(e.GetDeployedMs()).UTC().Format("2006-01-02"))
		for _, n := range e.GetNotes() {
			b.WriteString("\n  - " + n)
		}
	}
	return b.String()
}
