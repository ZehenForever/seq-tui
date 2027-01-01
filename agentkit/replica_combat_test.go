// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package agentkit

import (
	"strings"
	"testing"

	pb "github.com/ZehenForever/seq-tui/protocol/seqv1"
)

// The replica keeps the combat state and the last attack,
// and the events say them.

func TestReplicaKeepsCombatStateAndTheLastAttack(t *testing.T) {
	r := NewReplica(&pb.Snapshot{Seq: 5, Space: "testgrounds",
		Self: &pb.SelfState{Entity: &pb.EntityState{Id: "c1", Pos: &pb.Pos{}}, Stats: &pb.Stats{}, InCombat: true, Attackers: []string{"m1"}}})
	if !r.InCombat || len(r.Attackers) != 1 || r.Attackers[0] != "m1" {
		t.Fatalf("snapshot: %v %v", r.InCombat, r.Attackers)
	}
	r.Apply(&pb.Event{Seq: 6, Body: &pb.Event_CombatState{CombatState: &pb.CombatState{Actor: "c1", InCombat: true, Attackers: []string{"m1", "m2"}}}})
	if !r.InCombat || len(r.Attackers) != 2 {
		t.Errorf("combat_state: %v %v", r.InCombat, r.Attackers)
	}
	r.Apply(&pb.Event{Seq: 7, Body: &pb.Event_CombatState{CombatState: &pb.CombatState{Actor: "someone-else", InCombat: false}}})
	if !r.InCombat {
		t.Error("another character's combat_state changed ours")
	}
	e := &pb.Event{Seq: 8, Body: &pb.Event_AttackBegan{AttackBegan: &pb.AttackBegan{Actor: "c1", Mob: "m2", Name: "Hedge Brigand", Level: 4, Con: "hard", Danger: true}}}
	r.Apply(e)
	if r.LastAttack.GetMob() != "m2" {
		t.Errorf("last attack %v", r.LastAttack)
	}
	if d := DescribeEvent(e); !strings.Contains(d, "DANGER") || !strings.Contains(d, "Hedge Brigand (lvl 4, hard)") {
		t.Errorf("DescribeEvent: %s", d)
	}
	if !Involves(e, "m2") || !Involves(e, "c1") || Involves(e, "m3") {
		t.Error("Involves")
	}
	r.Apply(&pb.Event{Seq: 9, Body: &pb.Event_CombatState{CombatState: &pb.CombatState{Actor: "c1"}}})
	if r.InCombat || len(r.Attackers) != 0 {
		t.Errorf("the fight ended: %v %v", r.InCombat, r.Attackers)
	}
}
