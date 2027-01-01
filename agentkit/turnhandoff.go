// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package agentkit

import (
	"context"
	"math"

	pb "github.com/ZehenForever/seq-tui/protocol/seqv1"
)

// The turn-based stand-in handoff. The player hands the character's turns in a
// turn-based instance to its own agent (Handoff "on", from the player's human session), and takes them back
// with any plan of their own or Handoff "off". Everyone in the instance is told each change as a
// handoff_changed event; ReturnSummary is what the agent did meanwhile, built from that and the events and
// chat lines the client already has.

// The handoff's actions (Handoff), and the states a handoff_changed says.
const (
	HandoffOn        = "on"
	HandoffOff       = "off"
	HandoffNo        = "no"
	HandoffAsked     = "asked"
	HandoffPending   = "pending"
	HandoffRefused   = "refused"
	HandoffTakenBack = "taken_back"
	// HandoffSummaryTold is the server's own return summary, in words (the event's text): told when a handoff
	// ends, and to a new connection of the character, which saw none of the rounds.
	HandoffSummaryTold = "summary"
)

// Handoff is the handoff command: action "on" (hand the turns over), "off" (take them back, or withdraw the
// ask) or "no" (refuse the ask of asker, or of everyone who asked when it is empty).
func Handoff(action, asker string) Intent {
	return func(m *pb.Intent) { m.Body = &pb.Intent_Handoff{Handoff: &pb.Handoff{Action: action, Asker: asker}} }
}

// Handoff sends the handoff command (see the package function) and waits for its result.
func (a *Agent) Handoff(ctx context.Context, action, asker string) (*pb.IntentResult, error) {
	return a.Do(ctx, "handoff", Handoff(action, asker))
}

// HandoffSummary is the return summary of the character's last handoff.
type HandoffSummary struct {
	// From is the round the handoff came into force at; Ended is "" while it is in force, else
	// HandoffOff or HandoffTakenBack.
	From  uint64
	Ended string
	// Rounds is how many rounds the agent's stand-in played.
	Rounds int
	// Kills, Deaths and DamageTaken are the character's, by the combat events.
	Kills, Deaths int
	DamageTaken   int64
	// Loot is the items it was given, in order; XP and Crowns what it earned.
	Loot       []string
	XP, Crowns int64
	// PartyLines are the party's chat lines while it was handed off.
	PartyLines []*pb.ChatMessage
	// Told is the server's summary in words, when it told one after the rounds this client saw: what a client that
	// connected after the handoff began reads (the counts above are only what it saw).
	Told string
}

// ReturnSummary builds the summary of self's last handoff from a client's log (events and chat lines in the
// order they arrived), or nil if no handoff of self came into force in it.
func ReturnSummary(self string, events []*pb.Event, chats []*pb.ChatMessage) *HandoffSummary {
	start, told, ended := -1, -1, ""
	for i, ev := range events {
		h := ev.GetHandoffChanged()
		switch {
		case h.GetActor() != self:
		case h.GetState() == HandoffOn:
			start, ended = i, ""
		case h.GetState() == HandoffSummaryTold:
			told = i
		case h.GetState() == HandoffOff || h.GetState() == HandoffTakenBack:
			ended = h.GetState()
		}
	}
	if start < 0 && told < 0 {
		return nil
	}
	if start < 0 {
		// This client connected after the handoff began (a player taking the turns back on a new connection): the
		// server's summary is what it has.
		t := events[told]
		sum := &HandoffSummary{From: t.GetHandoffChanged().GetRound(), Ended: ended, Told: t.GetText()}
		if sum.Told == "" {
			sum.Told = t.GetHandoffChanged().GetAsk()
		}
		return sum
	}
	on := events[start].GetHandoffChanged()
	sum := &HandoffSummary{From: on.GetRound()}
	from, to := on.GetAtMs(), int64(math.MaxInt64)
scan:
	for _, ev := range events[start+1:] {
		switch b := ev.GetBody().(type) {
		case *pb.Event_HandoffChanged:
			if h := b.HandoffChanged; h.GetActor() == self && (h.GetState() == HandoffOff || h.GetState() == HandoffTakenBack) {
				sum.Ended, to = h.GetState(), h.GetAtMs()
				break scan
			}
		case *pb.Event_RoundResolved:
			for _, p := range b.RoundResolved.GetPlays() {
				if p.GetCharacter() == self && p.GetSource() == "stand_in" {
					sum.Rounds++
				}
			}
		case *pb.Event_Combat:
			c := b.Combat
			switch {
			case c.GetKind() == pb.CombatKind_COMBAT_KIND_HIT && c.GetTarget() == self:
				sum.DamageTaken += c.GetAmount()
			case c.GetKind() == pb.CombatKind_COMBAT_KIND_DEATH && c.GetTarget() == self:
				sum.Deaths++
			case c.GetKind() == pb.CombatKind_COMBAT_KIND_DEATH && c.GetAttacker() == self:
				sum.Kills++
			}
		case *pb.Event_Reward:
			if w := b.Reward; w.GetRecipient() == self {
				switch w.GetKind() {
				case "loot":
					sum.Loot = append(sum.Loot, w.GetItem())
				case "xp":
					sum.XP += w.GetAmount()
				case "crowns":
					sum.Crowns += w.GetAmount()
				}
			}
		}
	}
	for _, c := range chats {
		if c.GetChannel() == "party" && c.GetAtMs() >= from && c.GetAtMs() <= to {
			sum.PartyLines = append(sum.PartyLines, c)
		}
	}
	return sum
}

// ReturnSummary is the summary of the character's last handoff, from what this client was told; nil if none
// came into force while it was connected.
func (a *Agent) ReturnSummary() *HandoffSummary {
	evs, chats := a.Client().HandoffEvents(), a.Client().Chat()
	return ReturnSummary(a.Character(), evs, chats)
}
