// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package agentkit

import (
	"strings"
	"testing"

	pb "github.com/ZehenForever/seq-tui/protocol/seqv1"
)

// The replica keeps the ground and speed, the party's mana,
// the quest steps of contracts and offers, and the world events' names; and the
// events say the names.

func d55Snapshot() *pb.Snapshot {
	return &pb.Snapshot{
		Seq: 5, Space: "map-grounds",
		Self: &pb.SelfState{Entity: &pb.EntityState{Id: "c1", Pos: &pb.Pos{}}, Stats: &pb.Stats{SpeedMmS: 4000},
			Ground: "forest", SpeedPct: 75, EffectiveSpeedMmS: 3000,
			Contracts: []*pb.ContractInfo{{Id: "step-2", Kind: "hunt", Quest: "companion", Step: 2}},
			Companion: &pb.CompanionState{Present: true, Id: "comp-c1", Mana: 10, MaxMana: 30}},
		Group: []*pb.GroupMember{{Entity: &pb.EntityState{Id: "comp-c1", Pos: &pb.Pos{X: 1000}, Hp: 5, MaxHp: 9}, Mana: 10, MaxMana: 30}},
		Npcs:  []*pb.NpcInfo{{Id: "captain", Offers: []*pb.ContractOffer{{Id: "step-1", Kind: "scout", Quest: "companion", Step: 1}}}},
	}
}

func TestReplicaKeepsGroundSpeedPartyManaAndQuestSteps(t *testing.T) {
	r := NewReplica(d55Snapshot())
	if r.Ground != "forest" || r.SpeedPct != 75 || r.EffectiveSpeedMmS != 3000 {
		t.Errorf("ground %q, %d%%, %d mm/s", r.Ground, r.SpeedPct, r.EffectiveSpeedMmS)
	}
	if g := r.Party["comp-c1"]; g.GetMana() != 10 || g.GetMaxMana() != 30 || r.Companion.GetMana() != 10 || r.Companion.GetMaxMana() != 30 {
		t.Errorf("party %v, companion %v", r.Party, r.Companion)
	}
	if c := r.Contract("step-2"); c.GetQuest() != "companion" || c.GetStep() != 2 {
		t.Errorf("contract %v", c)
	}
	if o := r.Offers("captain"); len(o) != 1 || o[0].GetQuest() != "companion" || o[0].GetStep() != 1 {
		t.Errorf("offers %v", o)
	}
	c := r.Clone()
	c.Party["comp-c1"].Mana = 0
	if r.Party["comp-c1"].GetMana() != 10 {
		t.Error("a clone shares the party")
	}
}

func TestAWorldEventIsKeptAndDescribedWithItsName(t *testing.T) {
	r := NewReplica(d55Snapshot())
	e := &pb.Event{Seq: 6, Body: &pb.Event_WorldEvent{WorldEvent: &pb.WorldEvent{Event: "scuttler-raid", Name: "Scuttler Raid", Kind: "started", Text: "They come."}}}
	r.Apply(e)
	if w := r.WorldEvents["scuttler-raid"]; w.GetName() != "Scuttler Raid" {
		t.Errorf("kept %v", w)
	}
	if d := DescribeEvent(e); !strings.Contains(d, "Scuttler Raid") || !strings.Contains(d, "scuttler-raid") {
		t.Errorf("described as %q", d)
	}
	// An event with no name is described by its id, as before.
	e.GetWorldEvent().Name = ""
	if d := DescribeEvent(e); !strings.Contains(d, "world event scuttler-raid started") {
		t.Errorf("described as %q", d)
	}
}

// A group member who logs out (or leaves the space) is told as gone,
// and the replica no longer shows it in Party or Targets.
func TestAGroupMemberWhoLeavesIsNoLongerInTheReplicaParty(t *testing.T) {
	s := d55Snapshot()
	s.Group = append(s.Group, &pb.GroupMember{Entity: &pb.EntityState{Id: "bob1", Pos: &pb.Pos{}}, Target: "m1"})
	r := NewReplica(s)
	if r.Party["bob1"] == nil || r.Targets["bob1"] != "m1" {
		t.Fatalf("bob missing at the start: %v %v", r.Party, r.Targets)
	}
	r.Apply(&pb.Event{Seq: 6, Body: &pb.Event_EntityLeft{EntityLeft: &pb.EntityLeft{Id: "bob1"}}})
	if r.Party["bob1"] != nil || r.Entities["bob1"] != nil {
		t.Errorf("bob still shown: party %v, entities %v", r.Party, r.Entities)
	}
	if _, ok := r.Targets["bob1"]; ok {
		t.Error("bob's target is still kept")
	}
	if r.Party["comp-c1"] == nil {
		t.Error("the companion left with bob")
	}
}
