// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package agentkit

import (
	"testing"

	pb "github.com/ZehenForever/seq-tui/protocol/seqv1"
)

// The return summary is what the agent did with the character's turns, from the handoff's coming
// into force to its end, out of the events and chat lines the client already has.
func TestReturnSummary(t *testing.T) {
	hand := func(state string, round uint64, at int64) *pb.Event {
		return &pb.Event{Body: &pb.Event_HandoffChanged{HandoffChanged: &pb.HandoffChanged{Actor: "me", State: state, Round: round, AtMs: at}}}
	}
	combat := func(kind pb.CombatKind, attacker, target string, amount int64) *pb.Event {
		return &pb.Event{Body: &pb.Event_Combat{Combat: &pb.Combat{Kind: kind, Attacker: attacker, Target: target, Amount: amount}}}
	}
	reward := func(kind, item string, amount int64) *pb.Event {
		return &pb.Event{Body: &pb.Event_Reward{Reward: &pb.Reward{Recipient: "me", Kind: kind, Item: item, Amount: amount}}}
	}
	resolved := func(source string) *pb.Event {
		return &pb.Event{Body: &pb.Event_RoundResolved{RoundResolved: &pb.RoundResolved{Plays: []*pb.RoundPlay{{Character: "me", Source: source}, {Character: "bo", Source: "stand_in"}}}}}
	}
	evs := []*pb.Event{
		reward("xp", "", 99), // before the handoff: not its
		hand(HandoffAsked, 3, 100), hand(HandoffOn, 3, 200),
		combat(pb.CombatKind_COMBAT_KIND_HIT, "rat", "me", 7), combat(pb.CombatKind_COMBAT_KIND_HIT, "me", "rat", 5),
		combat(pb.CombatKind_COMBAT_KIND_DEATH, "me", "rat", 0), reward("xp", "", 40), reward("loot", "rat-tail", 0), reward("crowns", "", 3),
		resolved("stand_in"), combat(pb.CombatKind_COMBAT_KIND_DEATH, "rat", "me", 0), resolved("stand_in"),
		hand(HandoffTakenBack, 5, 900),
		resolved("own_plan"), reward("loot", "after", 0), // after it: not its
	}
	party := func(text string, at int64) *pb.ChatMessage {
		return &pb.ChatMessage{Channel: "party", From: "Bo", Text: text, AtMs: at}
	}
	chats := []*pb.ChatMessage{party("before", 150), party("pull now", 300), {Channel: "say", Text: "hi", AtMs: 300}, party("after", 950)}

	if ReturnSummary("me", evs[:2], chats) != nil {
		t.Error("a summary for an ask that never came into force")
	}
	sum := ReturnSummary("me", evs, chats)
	if sum == nil || sum.From != 3 || sum.Ended != HandoffTakenBack || sum.Rounds != 2 || sum.Kills != 1 || sum.Deaths != 1 || sum.DamageTaken != 7 ||
		sum.XP != 40 || sum.Crowns != 3 || len(sum.Loot) != 1 || sum.Loot[0] != "rat-tail" || len(sum.PartyLines) != 1 || sum.PartyLines[0].GetText() != "pull now" {
		t.Fatalf("summary: %+v", sum)
	}
	if open := ReturnSummary("me", evs[:12], chats); open.Ended != "" || len(open.PartyLines) != 2 {
		t.Errorf("in force: %+v", open)
	}
	// A connection made after the handoff began has the server's summary, in words.
	told := hand(HandoffSummaryTold, 3, 200)
	told.Text = "While your agent had your turns (from round 3): 2 rounds played"
	if late := ReturnSummary("me", []*pb.Event{told, hand(HandoffTakenBack, 5, 900)}, nil); late == nil || late.Told != told.Text || late.From != 3 || late.Ended != HandoffTakenBack {
		t.Errorf("on a new connection: %+v", late)
	}
}
