// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package agentkit

import (
	"testing"

	pb "github.com/ZehenForever/seq-tui/protocol/seqv1"
)

// TestMarkWordsTellATrainerFromAQuestGiver: the words for a marker say a quest, training or another offer
// apart: a trainer must not read as a quest giver.
func TestMarkWordsTellATrainerFromAQuestGiver(t *testing.T) {
	quest := []*pb.OfferStanding{{Kind: "quest", Id: "q", Standing: "welcome"}}
	for _, c := range []struct {
		n    *pb.NpcInfo
		want string
	}{
		{&pb.NpcInfo{Mark: "offer", Standing: quest}, "has a quest for you"},
		{&pb.NpcInfo{Mark: "train"}, "has training for you"},
		{&pb.NpcInfo{Mark: "offer", Standing: []*pb.OfferStanding{{Kind: "service", Id: "rekindle", Standing: "welcome"}}, RoleMarks: []string{"binder"}}, "has an offer for you"},
	} {
		if got := MarkWords(c.n); got != c.want {
			t.Errorf("%v: %q, want %q", c.n, got, c.want)
		}
	}
}

// TestServiceNameSaysWhatTheNPCDoes: an NPC is named with what it does for the
// viewer in people's words, never "sells": the pack's label, else the
// plain word for its role mark (a server that predates the label too).
func TestServiceNameSaysWhatTheNPCDoes(t *testing.T) {
	for _, c := range []struct {
		n    *pb.NpcInfo
		want string
	}{
		{&pb.NpcInfo{Name: "Margery Pell", Title: "Wool Guild Mistress", RoleMarks: []string{"vendor"}, Service: "Cloth Merchant"}, "Margery Pell (Cloth Merchant)"},
		{&pb.NpcInfo{Name: "Tam", RoleMarks: []string{"vendor"}, Service: "Merchant"}, "Tam (Merchant)"},
		{&pb.NpcInfo{Name: "Old Bess", RoleMarks: []string{"banker"}}, "Old Bess (Banker)"},
		{&pb.NpcInfo{Name: "Wat"}, "Wat"},
	} {
		if got := ServiceName(c.n); got != c.want {
			t.Errorf("%v: %q, want %q", c.n, got, c.want)
		}
	}
}
