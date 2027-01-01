// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package agentkit

import (
	"strings"
	"testing"

	pb "github.com/ZehenForever/seq-tui/protocol/seqv1"
)

// The replica keeps the effects on everything in view, with
// their tags, from the snapshot and the events; a drop says whether it is the
// character's to take; a cast says which round it lands in; and the events
// describe them.

func d50Snapshot() *pb.Snapshot {
	return &pb.Snapshot{
		Seq: 5, Space: "testgrounds",
		Self: &pb.SelfState{Entity: &pb.EntityState{Id: "c1", Pos: &pb.Pos{}}, Stats: &pb.Stats{}},
		Entities: []*pb.EntityState{{Id: "mob-1", Kind: pb.EntityKind_ENTITY_KIND_MOB, Pos: &pb.Pos{X: 1000}, Hp: 30, MaxHp: 40,
			Effects: []*pb.EffectState{{Ability: "fester", Source: "c1", Kind: "dot", Tags: []string{"poison"}}}}},
		Drops: []*pb.LootDropState{{Id: "d1", Item: "scuttler-blade", Pos: &pb.Pos{X: 500}, CanLoot: false}},
	}
}

func TestReplicaKeepsEffectsOnEverythingInView(t *testing.T) {
	r := newReplica(d50Snapshot())
	if !r.HasTag("mob-1", "poison") || r.HasTag("mob-1", "curse") || r.HasTag("nobody", "poison") {
		t.Fatalf("the mob's effects: %v", r.EffectsOn("mob-1"))
	}
	// A curse lands on the mob, the poison runs out, a disease lies on the character.
	r.Apply(&pb.Event{Seq: 6, Body: &pb.Event_EffectApplied{EffectApplied: &pb.EffectApplied{Source: "c2", Target: "mob-1", Ability: "hex", Kind: "debuff", Stat: "armor", Tags: []string{"curse"}}}})
	r.Apply(&pb.Event{Seq: 7, Body: &pb.Event_EffectExpired{EffectExpired: &pb.EffectExpired{Source: "c1", Target: "mob-1", Ability: "fester", Kind: "dot"}}})
	r.Apply(&pb.Event{Seq: 8, Body: &pb.Event_EffectApplied{EffectApplied: &pb.EffectApplied{Source: "mob-1", Target: "c1", Ability: "rot", Kind: "dot", Tags: []string{"disease"}}}})
	if r.HasTag("mob-1", "poison") || !r.HasTag("mob-1", "curse") || !r.HasTag("c1", "disease") {
		t.Fatalf("mob %v, self %v", r.EffectsOn("mob-1"), r.EffectsOn("c1"))
	}
	// A fresh snapshot with the same effects is no difference; one without is.
	fresh := d50Snapshot()
	fresh.Entities[0].Effects = []*pb.EffectState{{Ability: "hex", Source: "c2", Kind: "debuff", Stat: "armor", Tags: []string{"curse"}}}
	fresh.Self.Effects = []*pb.EffectState{{Ability: "rot", Source: "mob-1", Kind: "dot", Tags: []string{"disease"}}}
	if diffs := r.Compare(fresh); len(diffs) != 0 {
		t.Errorf("differences: %v", diffs)
	}
	fresh.Entities[0].Effects = nil
	if diffs := r.Compare(fresh); len(diffs) == 0 || !strings.Contains(diffs[0], "mob-1 effects") {
		t.Errorf("a lost effect went unnoticed: %v", diffs)
	}
	// The replica a snapshot makes does not share the effects with the snapshot's message.
	c := r.Clone()
	c.Entities["mob-1"].Effects = nil
	if !r.HasTag("mob-1", "curse") {
		t.Error("a clone shares its entities' effects")
	}
}

func TestReplicaKnowsWhetherADropIsTheCharactersAndWhichRoundACastLandsIn(t *testing.T) {
	r := newReplica(d50Snapshot())
	if r.Drops["d1"].GetCanLoot() {
		t.Error("the snapshot's drop is not the character's")
	}
	r.Apply(&pb.Event{Seq: 6, Body: &pb.Event_LootDropped{LootDropped: &pb.LootDropped{Drop: "d2", Mob: "mob-1", Item: "worn-cap", Pos: &pb.Pos{}, CanLoot: true}}})
	r.Apply(&pb.Event{Seq: 7, Body: &pb.Event_LootDropped{LootDropped: &pb.LootDropped{Drop: "d3", Mob: "mob-1", Item: "scuttler-blade", Pos: &pb.Pos{}}}})
	if !r.Drops["d2"].GetCanLoot() || r.Drops["d3"].GetCanLoot() {
		t.Errorf("drops: %v %v", r.Drops["d2"], r.Drops["d3"])
	}
	r.Apply(&pb.Event{Seq: 8, GameTimeMs: 1000, Body: &pb.Event_CastStarted{CastStarted: &pb.CastStarted{Actor: "c1", Target: "mob-1", Ability: "fireball", CastMs: 4000, LandsInRound: 3}}})
	if r.CastLandsInRound != 3 {
		t.Errorf("the cast lands in round %d", r.CastLandsInRound)
	}
	r.Apply(&pb.Event{Seq: 9, Body: &pb.Event_AbilityUsed{AbilityUsed: &pb.AbilityUsed{Actor: "c1", Ability: "fireball"}}})
	if r.CastLandsInRound != 0 || r.Cast != nil {
		t.Errorf("the cast is over: %d %v", r.CastLandsInRound, r.Cast)
	}
	r.Apply(&pb.Event{Seq: 10, Body: &pb.Event_EncounterOpened{EncounterOpened: &pb.EncounterOpened{Id: "enc-1", Owner: "c1", Mob: "mob-1"}}})
	r.Apply(&pb.Event{Seq: 11, Body: &pb.Event_EncounterLeft{EncounterLeft: &pb.EncounterLeft{Id: "enc-1", Actor: "c2", Mob: "mob-1"}}})
	if r.Encounters["enc-1"] == nil {
		t.Error("another character leaving ended the character's encounter")
	}
	r.Apply(&pb.Event{Seq: 12, Body: &pb.Event_EncounterLeft{EncounterLeft: &pb.EncounterLeft{Id: "enc-1", Actor: "c1", Mob: "mob-1"}}})
	if r.Encounters["enc-1"] != nil {
		t.Error("the character left the encounter and still has it")
	}
}

func TestEffectEventsAreDescribed(t *testing.T) {
	cases := []struct {
		e    *pb.Event
		has  string
		who  string
		kind string
	}{
		{&pb.Event{Seq: 1, Body: &pb.Event_EncounterLeft{EncounterLeft: &pb.EncounterLeft{Id: "enc-1", Actor: "c1", Mob: "mob-1"}}}, "c1 left encounter enc-1 with mob-1", "c1", "encounter_left"},
		{&pb.Event{Seq: 2, Body: &pb.Event_LootDropped{LootDropped: &pb.LootDropped{Drop: "d1", Mob: "m1", Item: "scuttler-blade", Pos: &pb.Pos{}}}}, "(not yours to loot)", "d1", "loot_dropped"},
		{&pb.Event{Seq: 3, Body: &pb.Event_CastStarted{CastStarted: &pb.CastStarted{Actor: "c1", Target: "m1", Ability: "fireball", CastMs: 4000, LandsInRound: 4}}}, "it lands in round 4", "c1", "cast_started"},
		{&pb.Event{Seq: 4, Body: &pb.Event_EffectApplied{EffectApplied: &pb.EffectApplied{Source: "c1", Target: "m1", Ability: "fester", Kind: "dot", Tags: []string{"poison"}}}}, "[poison]", "m1", "effect_applied"},
		{&pb.Event{Seq: 5, Body: &pb.Event_Reward{Reward: &pb.Reward{Recipient: "c1", Source: "peril-den", Kind: "refund", Amount: 50}}}, "refunded the entry fee of 50 crowns", "c1", "reward"},
		{&pb.Event{Seq: 6, Body: &pb.Event_RoundStarted{RoundStarted: &pb.RoundStarted{Round: 1, Submitted: []string{"c1"}, Participants: 2}}}, "submitted so far: c1", "c1", "round_started"},
	}
	for _, c := range cases {
		if got := EventKind(c.e); got != c.kind {
			t.Errorf("kind %q, want %q", got, c.kind)
		}
		if d := DescribeEvent(c.e); !strings.Contains(d, c.has) {
			t.Errorf("%q lacks %q", d, c.has)
		}
		if !Involves(c.e, c.who) {
			t.Errorf("%s does not involve %s", c.kind, c.who)
		}
	}
}

func TestCreateRefusalsSpellOutTheReason(t *testing.T) {
	got := createRefusal(&pb.Error{Code: pb.ErrorCode_ERROR_CODE_CREATE_REFUSED, Message: "name_taken"})
	if !strings.Contains(got, "name_taken") || !strings.Contains(got, "unique across the world, ignoring case") {
		t.Errorf("the denial: %q", got)
	}
	if got := createRefusal(&pb.Error{Message: "something_new"}); !strings.Contains(got, "something_new") {
		t.Errorf("an unknown reason: %q", got)
	}
}
