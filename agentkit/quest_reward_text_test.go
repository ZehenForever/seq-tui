// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package agentkit

import (
	"strings"
	"testing"

	pb "github.com/ZehenForever/seq-tui/protocol/seqv1"
)

// A quest's reward event reads as what happened to the chain, never "received 0 quest from".
func TestAQuestRewardEventReadsAsTheQuest(t *testing.T) {
	for _, c := range []struct {
		w    *pb.Reward
		want string
	}{
		{&pb.Reward{Recipient: "brann", Kind: "quest", Detail: "first-steps:done", Xp: 5, Amount: 4}, "brann finished the quest first-steps: 5 xp, 4 crowns"},
		{&pb.Reward{Recipient: "brann", Kind: "quest", Detail: "first-steps:step"}, "brann did a step of the quest first-steps"},
		{&pb.Reward{Recipient: "brann", Kind: "quest", Detail: "watch:offered"}, "brann was offered the quest watch"},
	} {
		d := DescribeEvent(&pb.Event{Body: &pb.Event_Reward{Reward: c.w}})
		if !strings.Contains(d, c.want) || strings.Contains(d, "received") {
			t.Errorf("%s: %q, want %q", c.w.GetDetail(), d, c.want)
		}
	}
}
