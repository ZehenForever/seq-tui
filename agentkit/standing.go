// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package agentkit

import (
	"strings"

	pb "github.com/ZehenForever/seq-tui/protocol/seqv1"
)

// StandingText is how a character stands toward each thing an NPC offers,
// in one line for an agent: "train wizard: elsewhere (remembered,
// class:wizard), main; service bind: welcome". "" for none.
func StandingText(offers []*pb.OfferStanding) string {
	var parts []string
	for _, o := range offers {
		s := o.GetKind() + " " + o.GetId() + ": " + o.GetStanding()
		var why []string
		if o.GetRemembered() {
			why = append(why, "remembered")
		}
		if o.GetReason() != "" {
			why = append(why, o.GetReason())
		}
		if len(why) > 0 {
			s += " (" + strings.Join(why, ", ") + ")"
		}
		if o.GetMain() {
			s += ", main"
		}
		parts = append(parts, s)
	}
	return strings.Join(parts, "; ")
}

// MarkWords are an NPC's quest marker in plain words, for an agent:
// "ready to hand in" (a finished contract: over its own board alone;
// the other boards that take it are in hand_in_at), "has a quest for you" (or "has an offer for you", the
// Rekindling), "has training for you", "has something for you later", "has
// something to say"; "" for none (and from a server that predates them).
// What it does for the viewer (its role marks) is said with its name instead,
// in words (ServiceName: "Margery Pell (Cloth Merchant)"), never as
// "sells", "banks" or "binds".
func MarkWords(n *pb.NpcInfo) string {
	var parts []string
	switch n.GetMark() {
	case "turn_in":
		parts = append(parts, "ready to hand in")
	case "offer":
		if OffersQuest(n) {
			parts = append(parts, "has a quest for you")
		} else {
			parts = append(parts, "has an offer for you")
		}
	case "train": // a trainer with an ability to teach now, marked apart from a quest giver
		parts = append(parts, "has training for you")
	case "later":
		parts = append(parts, "has something for you later")
	case "talk":
		parts = append(parts, "has something to say")
	}
	return strings.Join(parts, ", ")
}

// ServiceWords are what the NPC does for the viewer, as people say it:
// the server's service label ("Cloth Merchant", "General Goods", "Merchant"),
// or, from a server that predates the label, the plain word for its first role
// mark ("Merchant", "Banker", "Binder"); "" for none.
func ServiceWords(n *pb.NpcInfo) string {
	if s := n.GetService(); s != "" {
		return s
	}
	for _, r := range n.GetRoleMarks() {
		switch r {
		case "vendor":
			return "Merchant"
		case "banker":
			return "Banker"
		case "binder":
			return "Binder"
		}
	}
	return ""
}

// ServiceName is the NPC's name with what it does for the viewer:
// "Margery Pell (Cloth Merchant)"; the name alone for none.
func ServiceName(n *pb.NpcInfo) string {
	if s := ServiceWords(n); s != "" {
		return n.GetName() + " (" + s + ")"
	}
	return n.GetName()
}

// OffersQuest says whether the NPC gives the viewer a chain it may take now (a quest offer standing welcome).
func OffersQuest(n *pb.NpcInfo) bool {
	for _, o := range n.GetStanding() {
		if o.GetKind() == "quest" && o.GetStanding() == "welcome" {
			return true
		}
	}
	return false
}
