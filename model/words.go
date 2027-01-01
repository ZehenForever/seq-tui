// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package model

import (
	"fmt"
	"strings"

	pb "github.com/ZehenForever/seq-tui/protocol/seqv1"
)

// reasons are the server's reason codes in plain words: the server's own signed
// words for the same code, from the server's own list of them,
// its "unnamed" form where the words name who was asked, and the gate's foe where
// they name it. A code the server has no words for has the terminal's own. A code
// not listed is shown as it is: the server owns the vocabulary and may add to it.
var reasons = map[string]string{
	// instances and doors
	"no_such_preset":         "There's no instance by that name to open.",
	"party_too_large":        "Your party is too large for that instance.",
	"turn_based_unavailable": "Turn-based play isn't available here",
	"not_world_zone":         "You can only do that out in the world",
	"dead":                   "You can't do that while you're dead",
	"instance_exists":        "Your party already has an instance open.",
	"no_copy_charge":         "You can't open a private copy of this place yet. You get one every hour, and you can save up two.",
	"instance_unavailable":   "No instance can be opened right now.",
	"not_in_party":           "That instance belongs to another party.",
	"party_full":             "That instance is full.",
	"no_instance":            "There's no instance open there.",
	"instance_closing":       "The instance is closing.",
	"not_in_instance":        "You're not in an instance.",
	"not_leader":             "Only your party's leader can close the instance.",
	"no_such_door":           "There is no such door here",
	"out_of_reach":           "You're too far from the door to use it",
	"door_unavailable":       "That door can't be used right now. Try again in a moment.",
	"space_unavailable":      "The place behind that door isn't open right now.",
	"ferry_down":             "The ferry can't cross right now",
	// turn-based play
	"plan_required":      "This place is played in turns. Add what you want to do to your plan, then submit it.",
	"round_closed":       "That round is over: your plan came too late.",
	"not_turn_based":     "That works only in a turn-based instance.",
	"bad_plan":           "That plan isn't valid",
	"stand_in_forbidden": "That plan was marked as coming from an agent. Submit it as your own plan instead.",
	"plan_replaced":      "That plan was replaced by a newer one",
	// abilities, slots and casting
	"bad_slot":          "Ability slots are numbered 1 to 8",
	"empty_slot":        "Nothing is in that slot",
	"unknown_ability":   "You don't know that ability",
	"in_combat":         "You can't do that while you're fighting",
	"stunned":           "You're stunned",
	"casting":           "You're already casting",
	"global_cooldown":   "Wait a moment before using another ability",
	"on_cooldown":       "That ability isn't ready yet",
	"no_mana":           "You don't have enough mana or endurance for that.",
	"unknown_target":    "You can't see that from here",
	"not_hostile":       "That ability needs an enemy",
	"not_ally":          "That ability needs a friendly target",
	"no_line_of_sight":  "Something is in the way: you can't see that from here",
	"requirement":       "You can't use that ability right now. It only works under certain conditions, such as from behind your target or out of a fight.",
	"evading":           "That is heading home and can't be fought right now",
	"admission_refused": "You can't fight that.",
	// character creation
	"bad_name":            "A name is 3 to 16 letters.",
	"name_taken":          "Someone already has that name.",
	"unknown_class":       "That isn't a class you can choose",
	"unknown_style":       "That isn't a hair style",
	"unknown_colour":      "That isn't a hair color.",
	"too_many_characters": "An account can have at most 8 characters.",
	// items, NPCs and trade
	"inventory_full":   "Your bags are full",
	"bank_full":        "Your bank is full",
	"no_such_item":     "You don't have that item",
	"no_such_npc":      "There is nobody here who can help with that",
	"not_for_sale":     "That isn't sold here.",
	"cannot_afford":    "You can't afford that",
	"no_value":         "That item can't be sold.",
	"not_your_class":   "That doesn't teach your class",
	"nothing_to_teach": "That can't be taught here.",
	"level_too_low":    "You aren't a high enough level for that yet",
	"already_known":    "You already know that",
	"already_bound":    "You're already bound here",
	"bound":            "That item is bound to you and can't be traded",
	"no_trade":         "You have no trade open",
	"under_attack":     "You can't leave the fight while something is attacking you",
	"in_trade":         "You're already in a trade",
	"not_in_trade":     "That trade isn't open yet: the other player has to agree to it first.",
	"trade_full":       "The trade window is full",
	"trade_self":       "You can't trade with yourself",
	"not_equippable":   "You can't wear that there",
	"nothing_worn":     "You aren't wearing anything there",
	"rooted":           "You're rooted and can't move",
	"unavailable":      "That isn't available right now.",
	// contracts and talk
	"contract_held":     "You already have that contract, or you (or your other character) handed it in lately",
	"contract_limit":    "You're carrying as many contracts as you can",
	"no_such_contract":  "That contract isn't on offer, or you don't hold it",
	"contract_not_done": "That contract isn't finished yet",
	// the rest
	"encounter_owned":  "That is already fighting someone else",
	"out_of_range":     "You're too far away to do that",
	"no_target":        "You have no target",
	"target_dead":      "That is already dead",
	"not_dead":         "You aren't dead",
	"already_released": "You'll come back to life in a moment.",
	"not_participant":  "That loot belongs to the party that earned it.",
	"already_looted":   "That has already been taken",
	"rate_limited":     "You're sending commands too fast; slow down",
	"character_in_use": "That character is already in play on another connection.",
	// the group rules
	"encounter_open": "There's a fight going on in that instance. You can join after it.",
	"slot_account":   "Another of your characters is already in that instance.",
	"no_slot":        "That instance is full. You can join if someone leaves.",
	// the Rekindling: the server's own words come with a refusal; these
	// are only for one that came with none
	"no_rekindling": "Nobody here can Rekindle you",
	"not_eligible":  "You can't Rekindle yet. Reach the highest level and defeat the gate's foe first.",
	"in_instance":   "You can't Rekindle in an instance. Leave it and go back to town first.",
	"no_preview":    "Ask about Rekindling first, then confirm",
	"stale_token":   "That offer is no longer open. Ask again.",
	"bank_locked":   "Your bank has been locked since you Rekindled. You can still deposit, but you can't withdraw until you reach the highest level again and defeat the gate's foe.",
	// delegation: the server sends these with no words
	"handoff_human_only": "Only the player can hand their turns to their agent.",
	"stand_ins_never":    "Your party's leader doesn't let an agent take anyone's turns.",
	"no_handoff_ask":     "Nobody is asking to hand their turns to their agent.",
	"offline_kind":       "That isn't a kind of away work. It's hunt, trade, gather or errand.",
	"offline_hours":      "Away work lasts 1 to 12 hours.",
	"offline_danger":     "The danger is cautious, steady or bold.",
	"offline_stop":       "The level to stop at must be above your own.",
	"offline_target":     "You hold no open gather contract, or finished no errand by hand, with that id.",
	"offline_area":       "That area isn't the contract's, or isn't an area of this world.",
	"offline_no_rate":    "There's nothing in your level band to do there.",
	"offline_where":      "Away work is set in a town or at your bind point.",
	"offline_open":       "This character is at away work already.",
	"offline_in_world":   "That character is in the world. Set its away work from its own client.",
	"account_limit":      "Your account already has as many characters here as it can.",
}

// Words is the reason code in plain words, with no code beside them; a
// code with no words is returned as it is.
func Words(code string) string {
	if w, ok := reasons[code]; ok {
		return w
	}
	return code
}

// HasWords says the terminal has words for the reason code.
func HasWords(code string) bool { _, ok := reasons[code]; return ok }

// ServerWordsStand reports whether the server's text for a refusal is what is
// shown: it is, unless it is empty or its bare fallback ("That didn't work")
// for a code the client has words for.
func ServerWordsStand(code, text string) bool {
	return text != "" && (strings.TrimSuffix(text, ".") != "That didn't work" || !HasWords(code))
}

// endedWords says what each way an instance ends means.
func endedWords(reason string) string {
	switch reason {
	case "cleared":
		return "cleared: every enemy dead and the loot taken"
	case "abandoned":
		return "abandoned: nobody was inside for too long"
	case "expired":
		return "expired: it outlived its time limit"
	case "closed":
		return "closed: its leader closed it"
	}
	return reason
}

// describeInstance is the log line of an instance or round event.
func (m *Model) describeInstance(e *pb.Event) (kind, text, reason string, ok bool) {
	switch b := e.GetBody().(type) {
	case *pb.Event_InstanceOpened:
		o := b.InstanceOpened
		name := o.GetPreset()
		door := ""
		if p := m.Preset(o.GetPreset()); p != nil {
			name, door = p.GetName(), p.GetEntrance()
		}
		text = fmt.Sprintf("instance opened: %s (up to %d in it)", name, o.GetPartyCap())
		if m.InParty() {
			text = fmt.Sprintf("instance opened for your party: %s (up to %d in it)", name, o.GetPartyCap())
		}
		if door != "" {
			text += "; enter at " + door + " with E"
		}
		return "instance_opened", text, "", true
	case *pb.Event_InstanceOpenFailed:
		o := b.InstanceOpenFailed
		text = "instance not opened"
		if o.GetInstance() != "" {
			text += ", " + o.GetInstance()
		}
		text += ". " + Words(o.GetReason())
		return "instance_open_failed", text, o.GetReason(), true
	case *pb.Event_InstanceEnded:
		o := b.InstanceEnded
		return "instance_ended", "instance ended, " + endedWords(o.GetReason()), o.GetReason(), true
	case *pb.Event_InstanceClosing:
		return "instance_closing", closeLine(b.InstanceClosing), "", true
	case *pb.Event_InstanceCurrent:
		return "instance_current", "", "", true
	case *pb.Event_RoundStarted:
		o := b.RoundStarted
		who := "none yet"
		if len(o.GetSubmitted()) > 0 {
			who = m.nameList(o.GetSubmitted())
		}
		in := fmt.Sprintf("plans in: %s", who)
		if n := o.GetParticipants(); n > 0 {
			in = fmt.Sprintf("%d of %d submitted: %s", len(o.GetSubmitted()), n, who)
		}
		return "round_started", fmt.Sprintf("round %d is open: game time waits for plans (%s)", o.GetRound(), in), "", true
	case *pb.Event_RoundResolved:
		o := b.RoundResolved
		by := map[string]string{"all_submitted": "everyone had a plan", "deadline": "the deadline passed", "instance_ended": "the instance ended"}[o.GetReason()]
		if by == "" {
			by = o.GetReason()
		}
		if n := o.GetParticipants(); n > 0 {
			by = fmt.Sprintf("%s; %d of %d submitted", by, len(o.GetSubmitted()), n)
		}
		return "round_resolved", fmt.Sprintf("round %d ran (%s): %s", o.GetRound(), by, m.playsWords(o)), o.GetReason(), true
	}
	return "", "", "", false
}

func (m *Model) nameList(ids []string) string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = m.label(id)
		if id == m.Self.ID {
			out[i] = "you"
		}
	}
	return strings.Join(out, ", ")
}

// playsWords says exactly what each character played in a round: its own
// plan, its agent's stand-in, or the safe default (stop, defend, start nothing).
func (m *Model) playsWords(o *pb.RoundResolved) string {
	if len(o.GetPlays()) == 0 { // a server that does not say, an older one: what the submitted list implies
		for _, id := range o.GetSubmitted() {
			if id == m.Self.ID {
				return "you played your own plan"
			}
		}
		return LineNoPlan
	}
	out := make([]string, len(o.GetPlays()))
	for i, p := range o.GetPlays() {
		who, poss := m.label(p.GetCharacter()), "its"
		if p.GetCharacter() == m.Self.ID {
			who, poss = "you", "your"
		}
		switch p.GetSource() {
		case "own_plan":
			out[i] = fmt.Sprintf("%s played %s own plan", who, poss)
		case "stand_in":
			out[i] = fmt.Sprintf("%s played a stand-in plan", who)
		case "safe_default":
			out[i] = fmt.Sprintf("%s played the safe default (stop, defend, start nothing)", who)
		default:
			out[i] = fmt.Sprintf("%s played %s", who, p.GetSource())
		}
	}
	return strings.Join(out, "; ")
}

// closeLine is the log line of an instance its leader closed.
func closeLine(o *pb.InstanceClosing) string {
	name := o.GetName()
	if name == "" {
		name = "The instance"
	}
	return fmt.Sprintf("%s closes in %d s: everyone inside is taken to the entrance", name, o.GetSeconds())
}
