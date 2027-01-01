// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package agentkit

import (
	"testing"

	pb "github.com/ZehenForever/seq-tui/protocol/seqv1"
)

// The stances over a replica built by hand: what each sends.

func stanceRig() (*Replica, *Stance) {
	pos := func(x, y int64) *pb.Pos { return &pb.Pos{X: x, Y: y} }
	snap := &pb.Snapshot{
		GameTimeMs: 10000, Space: "thornwick-downs",
		Self: &pb.SelfState{
			Entity: &pb.EntityState{Id: "c2", Kind: pb.EntityKind_ENTITY_KIND_CHARACTER, Pos: pos(10000, 0), Hp: 100, MaxHp: 100, Level: 5},
			Stats:  &pb.Stats{MeleeRangeMm: 2500, SpeedMmS: 4000}, Class: "cleric", Mana: 50, MaxMana: 50,
			Abilities: []*pb.AbilityInfo{
				{Id: "smite", CastMs: 1500, ManaCost: 8, RangeMm: 25000, Target: "enemy", Description: "Deals 10-14 holy damage. On an enemy within 25 m."},
				{Id: "minor-heal", CastMs: 1500, ManaCost: 10, RangeMm: 25000, Target: "ally", Description: "Heals 15-20. On an ally within 25 m."},
				{Id: "greater-heal", CastMs: 4000, ManaCost: 40, RangeMm: 25000, Target: "ally", Description: "Heals 60-80. On an ally within 25 m."},
				{Id: "ward", Target: "self", ManaCost: 20, Description: "Shields against 30 damage for 18 s. On yourself."},
			},
			Slots: []*pb.AbilitySlot{{Slot: 1, Ability: "smite"}, {Slot: 2, Ability: "minor-heal"}, {Slot: 3, Ability: "greater-heal"}, {Slot: 4, Ability: "ward"}},
		},
		Group: []*pb.GroupMember{{Entity: &pb.EntityState{Id: "c1", Kind: pb.EntityKind_ENTITY_KIND_CHARACTER, Pos: pos(0, 0), Hp: 100, MaxHp: 100}, Target: "mob-1"}},
		Entities: []*pb.EntityState{
			{Id: "mob-1", Kind: pb.EntityKind_ENTITY_KIND_MOB, Pos: pos(12000, 0), Hp: 50, MaxHp: 50},
			{Id: "mob-2", Kind: pb.EntityKind_ENTITY_KIND_MOB, Pos: pos(-9000, 0), Hp: 50, MaxHp: 50},
		},
	}
	return newReplica(snap), &Stance{Leader: "c1"}
}

func describe(ins []Intent) []string {
	var out []string
	for _, in := range ins {
		m := &pb.Intent{}
		in(m)
		switch b := m.GetBody().(type) {
		case *pb.Intent_Move:
			out = append(out, "move")
		case *pb.Intent_Stop:
			out = append(out, "stop")
		case *pb.Intent_Target:
			out = append(out, "target "+b.Target.GetTarget())
		case *pb.Intent_Attack:
			out = append(out, "attack")
		case *pb.Intent_UseAbility:
			out = append(out, "ability "+string(rune('0'+b.UseAbility.GetSlot()))+" "+b.UseAbility.GetTarget())
		case *pb.Intent_Release:
			out = append(out, "release")
		}
	}
	return out
}

func eq(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

func TestStanceFollowWalksToTheLeaderAndStartsNothing(t *testing.T) {
	r, s := stanceRig()
	s.Name = "follow"
	r.Target = "mob-1"
	if got := describe(s.Next(r)); !eq(got, []string{"target ", "move"}) {
		t.Errorf("follow, 10 m from the leader: %v", got)
	}
	if got := describe(s.Next(r)); !eq(got, []string{"target "}) { // already on its way
		t.Errorf("follow, on its way: %v", got)
	}
}

func TestStancePassiveStandsStill(t *testing.T) {
	r, s := stanceRig()
	s.Name = "passive"
	r.Target = "mob-2"
	if got := describe(s.Next(r)); !eq(got, []string{"target "}) {
		t.Errorf("passive: %v", got)
	}
}

func TestStanceAssistAttacksTheLeadersTarget(t *testing.T) {
	r, s := stanceRig()
	s.Name = "assist"
	if got := describe(s.Next(r)); !eq(got, []string{"target mob-1", "ability 1 mob-1"}) {
		t.Errorf("assist: %v", got)
	}
	r.Targets["c1"] = ""
	if got := describe(s.Next(r)); !eq(got, []string{"move"}) { // no target to assist: follow
		t.Errorf("assist with nothing to assist: %v", got)
	}
}

func TestStanceGuardFightsWhateverStruckTheLeader(t *testing.T) {
	r, s := stanceRig()
	s.Name = "guard"
	r.Targets["c1"] = "mob-1" // the leader's target is not what guard follows
	r.AttackedBy["c1"] = "mob-2"
	if got := describe(s.Next(r)); got[0] != "target mob-2" {
		t.Errorf("guard: %v", got)
	}
}

func TestStanceHealMendsBelowTheThreshold(t *testing.T) {
	r, s := stanceRig()
	s.Name = "heal"
	if got := describe(s.Next(r)); eq(got, nil) || got[0] == "ability 2 c1" {
		t.Errorf("heal with everyone well follows, not heals: %v", got)
	}
	// 50% is below the threshold, and the smallest heal that covers a 50-point
	// wound is the greater one (a stop first: it was walking, and a cast would end it).
	r.Entities["c1"].Hp = 50
	if got := describe(s.Next(r)); !eq(got, []string{"stop", "ability 3 c1"}) {
		t.Errorf("heal: %v", got)
	}
	r.Entities["c1"].Hp = 61 // above the threshold: nothing to heal, so follow
	if got := describe(s.Next(r)); len(got) > 0 && got[len(got)-1] == "ability 3 c1" {
		t.Errorf("it healed a leader above the threshold: %v", got)
	}
	r.HP = 40
	r.Entities["c1"].Hp = 100 // the character itself is hurt
	if got := describe(s.Next(r)); !eq(got, []string{"stop", "ability 3 c2"}) {
		t.Errorf("it heals itself: %v", got)
	}
	// An ability the server turned down is not tried again at once: the lesser heal is.
	s.Refused(r, "greater-heal")
	if got := describe(s.Next(r)); !eq(got, []string{"ability 2 c2"}) && !eq(got, []string{"stop", "ability 2 c2"}) {
		t.Errorf("after a refusal: %v", got)
	}
}

// A dead character on a stance is released once a death, and again after a refused release's pause;
// alive again, it plays its stance.
func TestStanceReleasesOnceADeath(t *testing.T) {
	r, s := stanceRig()
	s.Name = "assist"
	r.Dead = true
	for i, want := range [][]string{{"release"}, nil, nil} {
		if got := describe(s.Next(r)); !eq(got, want) {
			t.Fatalf("dead, call %d: %v, want %v", i, got, want)
		}
	}
	if s.RoundPlan(r) != nil {
		t.Errorf("a dead character's plan holds steps")
	}
	s.Refused(r, StanceRelease)
	if got := describe(s.Next(r)); got != nil {
		t.Errorf("released again before the pause: %v", got)
	}
	r.GameTimeMs += stanceRetryMs
	if got := describe(s.Next(r)); !eq(got, []string{"release"}) {
		t.Errorf("after the pause: %v", got)
	}
	r.Dead = false
	if got := describe(s.Next(r)); !eq(got, []string{"target mob-1", "ability 1 mob-1"}) {
		t.Errorf("alive again: %v", got)
	}
	r.Dead = true
	if got := describe(s.Next(r)); !eq(got, []string{"release"}) {
		t.Errorf("the next death: %v", got)
	}
}
