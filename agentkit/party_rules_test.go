// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package agentkit

import (
	"strings"
	"testing"

	pb "github.com/ZehenForever/seq-tui/protocol/seqv1"
)

// The group rules for an agent: the published party-size rules, the group tier, Stir, and
// the player's own status.

func TestPartyRulesReadTheZoneMap(t *testing.T) {
	p := &pb.InstancePreset{Id: "delve-peril",
		PartySize: []*pb.PartySizeRule{{Size: 2, MobPct: 120, MobHpPct: 110}, {Size: 1, MobPct: 100}},
		GroupTier: &pb.GroupTierRule{Id: "peril", Name: "Peril together", MinPlayers: 2, Bonus: "bonus-roll"}}
	got := PartyRules(p)
	want := []string{
		"party of 1: as the tier sets them",
		"party of 2: mobs at 120%, mob health at 110%",
		`group tier "Peril together": 2 or more players (distinct accounts, not characters); each player earns one bonus-roll for the tier's marked encounter (its boss), usable on either character`,
	}
	if len(got) != len(want) {
		t.Fatalf("rules %q", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("rule %d = %q, want %q", i, got[i], want[i])
		}
	}
	if len(PartyRules(&pb.InstancePreset{})) != 0 {
		t.Error("a preset with no rules has some")
	}
}

func TestStirAndTheOneExpeditionAreToldInWords(t *testing.T) {
	stirred := &pb.Event{Seq: 3, Body: &pb.Event_InstanceStirred{InstanceStirred: &pb.InstanceStirred{Actor: "c1", Text: "The Warren stirs: more voices answer the Chief's call.", Players: 2, GroupTier: "peril"}}}
	if EventKind(stirred) != "instance_stirred" || !Involves(stirred, "c1") || !strings.Contains(DescribeEvent(stirred), "The Warren stirs") {
		t.Errorf("stirred: %s", DescribeEvent(stirred))
	}
	opened := &pb.Event{Seq: 4, Body: &pb.Event_InstanceOpened{InstanceOpened: &pb.InstanceOpened{Instance: "inst-1", Preset: "warren", PartyCap: 4, Players: 2, GroupTier: "peril", Slots: 3}}}
	if d := DescribeEvent(opened); !strings.Contains(d, "3 slots for 2 players, fixed now") || !strings.Contains(d, "group tier peril") {
		t.Errorf("opened: %s", d)
	}
	failed := &pb.Event{Seq: 5, Body: &pb.Event_InstanceOpenFailed{InstanceOpenFailed: &pb.InstanceOpenFailed{Reason: "instance_exists", Instance: "inst-1", Name: "The Warren (Venture)"}}}
	if d := DescribeEvent(failed); !strings.Contains(d, "The Warren (Venture)") {
		t.Errorf("the refusal does not name the expedition: %s", d)
	}
}

func TestStatusIsKeptFromTheServersWord(t *testing.T) {
	var s socialState
	s.apply(&pb.ServerMessage{Body: &pb.ServerMessage_Status{Status: &pb.StatusState{Status: "autopilot"}}})
	if s.status != "autopilot" {
		t.Errorf("status %q", s.status)
	}
	r := Status("away")
	m := &pb.Social{}
	r(m)
	if m.GetStatus().GetStatus() != "away" {
		t.Errorf("request %v", m)
	}
}

// The replica keeps the instance's slot holders, replaces them when a slot
// changes, and the new events are told in words.
func TestReplicaKeepsSlotHoldersAndTheEntitlementEvents(t *testing.T) {
	holders := []*pb.SlotHolder{{Slot: 1, Player: "Player 1", Character: "c1", Name: "Aria", State: "held"}, {Slot: 2, Player: "Player 2", Character: "c2", Name: "Zehen", State: "reserved"}}
	snap := &pb.Snapshot{Self: &pb.SelfState{Entity: &pb.EntityState{Id: "c1", Pos: &pb.Pos{}, MaxHp: 10}}, Instance: &pb.InstanceInfo{Preset: "warren", Slots: 2, Players: 2, Holders: holders}}
	r := newReplica(snap)
	if len(r.Instance.GetHolders()) != 2 || len(r.Clone().Instance.GetHolders()) != 2 {
		t.Fatalf("holders: %v", r.Instance)
	}
	changed := &pb.Event{Seq: 1, Body: &pb.Event_InstanceSlots{InstanceSlots: &pb.InstanceSlots{Actor: "c1", Holders: []*pb.SlotHolder{holders[0], {Slot: 2, Player: "Player 2", Character: "c2", Name: "Zehen", State: "held"}}}}}
	r.Apply(changed)
	if r.Instance.GetHolders()[1].GetState() != "held" {
		t.Errorf("after the change: %v", r.Instance.GetHolders())
	}
	if EventKind(changed) != "instance_slots" || !Involves(changed, "c1") || !strings.Contains(DescribeEvent(changed), "2 Player 2 Zehen (held)") {
		t.Errorf("slots: %s", DescribeEvent(changed))
	}
	joined := &pb.Event{Seq: 2, Body: &pb.Event_InstanceJoined{InstanceJoined: &pb.InstanceJoined{Actor: "c3", Instance: "inst-1", Preset: "warren", Tier: "peril", Players: 2, GroupTier: "peril", Stirred: 1}}}
	if d := DescribeEvent(joined); !strings.Contains(d, "tier peril") || !strings.Contains(d, "group tier peril") || !strings.Contains(d, "stirred") || !Involves(joined, "c3") {
		t.Errorf("joined: %s", d)
	}
	taken := &pb.Event{Seq: 3, Body: &pb.Event_EntitlementTaken{EntitlementTaken: &pb.EntitlementTaken{Actor: "c1", Taker: "c2", Entitlement: "e/entitlement/bonus-roll", Kind: "bonus-roll"}}}
	if d := DescribeEvent(taken); !strings.Contains(d, "c2 took this account's bonus-roll") || !Involves(taken, "c2") {
		t.Errorf("taken: %s", d)
	}
	reward := &pb.Event{Seq: 4, Body: &pb.Event_Reward{Reward: &pb.Reward{Recipient: "c1", Kind: "personal", Detail: "bonus-roll", Entitlement: "e/entitlement/bonus-roll"}}}
	if d := DescribeEvent(reward); !strings.Contains(d, "bonus-roll e/entitlement/bonus-roll") {
		t.Errorf("reward: %s", d)
	}
}
