// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package agentkit

import (
	"strings"
	"testing"

	pb "github.com/ZehenForever/seq-tui/protocol/seqv1"
)

func TestEventKindsAndDescriptions(t *testing.T) {
	cases := []struct {
		e      *pb.Event
		kind   string
		reason string
		has    string
		who    string
	}{
		{&pb.Event{Seq: 3, GameTimeMs: 100, Body: &pb.Event_Combat{Combat: &pb.Combat{Kind: pb.CombatKind_COMBAT_KIND_HIT, Attacker: "c1", Target: "m1", Amount: 7}}}, "combat", "", "c1 hit m1 for 7", "m1"},
		{&pb.Event{Seq: 14, GameTimeMs: 100, Body: &pb.Event_Combat{Combat: &pb.Combat{Kind: pb.CombatKind_COMBAT_KIND_HIT, Attacker: "c1", Target: "m1", Amount: 14, Critical: new(true)}}}, "combat", "", "c1 hit m1 for 14 (critical)", "m1"},
		{&pb.Event{Seq: 4, Body: &pb.Event_Denied{Denied: &pb.Denied{Intent: "attack", Target: "m1", Reason: "encounter_owned", Actor: "c2"}}}, "denied", "encounter_owned", "reason: encounter_owned", "c2"},
		{&pb.Event{Seq: 5, Body: &pb.Event_TargetCleared{TargetCleared: &pb.TargetCleared{Actor: "c1", Target: "m1", Reason: "target_dead"}}}, "target_cleared", "target_dead", "target_dead", "m1"},
		{&pb.Event{Seq: 6, Body: &pb.Event_LootDropped{LootDropped: &pb.LootDropped{Drop: "d1", Mob: "m1", Item: "fang", Pos: &pb.Pos{X: 1, Y: 2}}}}, "loot_dropped", "", "dropped fang as d1 at (1,2)", "d1"},
		{&pb.Event{Seq: 7, Body: &pb.Event_Released{Released: &pb.Released{Actor: "c1", RespawnInMs: 5000}}}, "released", "", "c1 released and respawns in 5000 ms", "c1"},
		{&pb.Event{Seq: 8, Body: &pb.Event_Respawned{Respawned: &pb.Respawned{Actor: "c1", Pos: &pb.Pos{X: 10, Y: 20}, Hp: 100}}}, "respawned", "", "c1 respawned at (10,20) with 100 hp", "c1"},
		{&pb.Event{Seq: 13, Body: &pb.Event_Traveled{Traveled: &pb.Traveled{Actor: "c1", Pos: &pb.Pos{X: 10, Y: 20}}}}, "traveled", "", "c1 traveled to (10,20)", "c1"},
		{&pb.Event{Seq: 9, Body: &pb.Event_LootGone{LootGone: &pb.LootGone{Drop: "d1", Pos: &pb.Pos{X: 1, Y: 2}, Reason: "expired"}}}, "loot_gone", "expired", "drop d1 is gone (expired)", "d1"},
		{&pb.Event{Seq: 10, Body: &pb.Event_InstanceOpened{InstanceOpened: &pb.InstanceOpened{Instance: "inst-1", Preset: "skirmish", PartyCap: 2}}}, "instance_opened", "", "instance inst-1 opened from preset skirmish (party cap 2)", "inst-1"},
		{&pb.Event{Seq: 11, Body: &pb.Event_InstanceOpenFailed{InstanceOpenFailed: &pb.InstanceOpenFailed{Reason: "instance_exists", Instance: "inst-1"}}}, "instance_open_failed", "instance_exists", "inst-1 is already open", "inst-1"},
		{&pb.Event{Seq: 12, Body: &pb.Event_InstanceEnded{InstanceEnded: &pb.InstanceEnded{Instance: "inst-1", Reason: "cleared"}}}, "instance_ended", "cleared", "instance inst-1 ended (reason: cleared)", "inst-1"},
	}
	for _, c := range cases {
		if got := EventKind(c.e); got != c.kind {
			t.Errorf("kind %q, want %q", got, c.kind)
		}
		if got := EventReason(c.e); got != c.reason {
			t.Errorf("reason %q, want %q", got, c.reason)
		}
		if d := DescribeEvent(c.e); !strings.Contains(d, c.has) || !strings.HasPrefix(d, "#") {
			t.Errorf("describe %q lacks %q", d, c.has)
		}
		if !Involves(c.e, c.who) || Involves(c.e, "nobody") || Involves(c.e, "") {
			t.Errorf("involves %s: wrong", c.who)
		}
	}
	if EventKind(&pb.Event{}) != "" {
		t.Error("an event with no body has a kind")
	}
	// Every kind the protocol has is offered, and each is described.
	kinds := EventKinds()
	if len(kinds) < 15 {
		t.Fatalf("kinds: %v", kinds)
	}
}

// The replica follows the events of a respawn and a drop: a respawn brings the character
// (or one in view) back with full health, and a drop that is gone is dropped.
func TestReplicaFollowsReleaseRespawnAndLootGone(t *testing.T) {
	r := newReplica(&pb.Snapshot{
		Self:     &pb.SelfState{Entity: &pb.EntityState{Id: "c1", Pos: &pb.Pos{X: 5, Y: 5}, Hp: 0, MaxHp: 100, Dead: true}, Target: "m1", AutoAttack: true},
		Entities: []*pb.EntityState{{Id: "c2", Kind: pb.EntityKind_ENTITY_KIND_CHARACTER, Pos: &pb.Pos{X: 9, Y: 9}, Dead: true, MaxHp: 50}},
		Drops:    []*pb.LootDropState{{Id: "d1"}, {Id: "d2"}},
	})
	if !r.Dead {
		t.Fatal("a snapshot of a dead character left the replica alive")
	}
	r.Apply(&pb.Event{Body: &pb.Event_LootGone{LootGone: &pb.LootGone{Drop: "d1", Reason: "taken"}}})
	if r.Drops["d1"] != nil || r.Drops["d2"] == nil {
		t.Errorf("drops after loot_gone: %v", r.Drops)
	}
	r.Apply(&pb.Event{Body: &pb.Event_Respawned{Respawned: &pb.Respawned{Actor: "c2", Pos: &pb.Pos{X: 1, Y: 1}, Hp: 50}}})
	if c2 := r.Entities["c2"]; c2.GetDead() || c2.GetHp() != 50 || c2.GetPos().GetX() != 1 {
		t.Errorf("another character after its respawn: %v", c2)
	}
	r.Apply(&pb.Event{Body: &pb.Event_Respawned{Respawned: &pb.Respawned{Actor: "c1", Pos: &pb.Pos{X: 1, Y: 2}, Hp: 100}}})
	if r.Dead || r.HP != 100 || r.Pos.GetX() != 1 || r.Pos.GetY() != 2 || r.Target != "" || r.AutoAttack {
		t.Errorf("self after the respawn: %+v", r)
	}
	r.Apply(&pb.Event{Body: &pb.Event_Traveled{Traveled: &pb.Traveled{Actor: "c1", Pos: &pb.Pos{X: 7, Y: 8}}}})
	if r.Dead || r.HP != 100 || r.Pos.GetX() != 7 || r.Pos.GetY() != 8 {
		t.Errorf("self after a ferry trip: %+v", r)
	}
	r.Apply(&pb.Event{Body: &pb.Event_Combat{Combat: &pb.Combat{Kind: pb.CombatKind_COMBAT_KIND_DEATH, Attacker: "m1", Target: "c1"}}})
	if !r.Dead || r.HP != 0 {
		t.Errorf("self after dying: %+v", r)
	}
}

func TestReleaseIntentBuilds(t *testing.T) {
	m := &pb.Intent{}
	Release()(m)
	if m.GetRelease() == nil {
		t.Errorf("Release built %v", m)
	}
}

// The replica follows the protocol's account of an instance and of who
// played a round: the snapshot's instance, a round's participants, and for
// each character whether it played its own plan, a stand-in or the safe default.
func TestReplicaFollowsTheInstanceAndTheRoundsPlays(t *testing.T) {
	inst := &pb.InstanceInfo{Preset: "duo-turns", PartyCap: 2, TimeMode: "turn_based", Difficulty: "normal", SleepLimitMs: 604800000}
	snap := &pb.Snapshot{Self: &pb.SelfState{Entity: &pb.EntityState{Id: "c1", Pos: &pb.Pos{}, MaxHp: 10}}, Instance: inst}
	r := newReplica(snap)
	if r.Instance.GetPreset() != "duo-turns" || r.Instance.GetSleepLimitMs() != 604800000 || r.Clone().Instance.GetPartyCap() != 2 {
		t.Fatalf("instance: %v", r.Instance)
	}
	if d := r.Compare(snap); len(d) != 0 {
		t.Fatalf("a replica differs from its own snapshot: %v", d)
	}
	if d := r.Compare(&pb.Snapshot{Self: snap.Self}); len(d) == 0 {
		t.Error("a replica in an instance equals a snapshot of a world zone")
	}
	r.Apply(&pb.Event{Seq: 1, Body: &pb.Event_RoundStarted{RoundStarted: &pb.RoundStarted{Round: 1, Participants: 2, Submitted: []string{"c1"}}}})
	if rd := r.Round; rd.Number != 1 || !rd.Open || rd.Participants != 2 || !rd.HasSubmitted("c1") {
		t.Fatalf("round: %+v", rd)
	}
	r.Apply(&pb.Event{Seq: 2, Body: &pb.Event_RoundResolved{RoundResolved: &pb.RoundResolved{Round: 1, Reason: "deadline", Participants: 3, Submitted: []string{"c1"},
		Plays: []*pb.RoundPlay{{Character: "c1", Source: "own_plan"}, {Character: "c2", Source: "stand_in"}, {Character: "c3", Source: "safe_default"}}}}})
	rd := r.Round
	if rd.Open || rd.Participants != 3 || rd.PlayedBy("c1") != "own_plan" || rd.PlayedBy("c2") != "stand_in" || rd.PlayedBy("c3") != "safe_default" || rd.PlayedBy("c4") != "" {
		t.Fatalf("resolved round: %+v", rd)
	}
	// The next round keeps what the last one said, until it resolves.
	r.Apply(&pb.Event{Seq: 3, Body: &pb.Event_RoundStarted{RoundStarted: &pb.RoundStarted{Round: 2, Participants: 3}}})
	if r.Round.PlayedBy("c2") != "stand_in" || r.Round.Number != 2 {
		t.Fatalf("round 2 open: %+v", r.Round)
	}
	if d := DescribeEvent(&pb.Event{Seq: 2, Body: &pb.Event_RoundResolved{RoundResolved: &pb.RoundResolved{Round: 1, Reason: "deadline", Participants: 3,
		Plays: []*pb.RoundPlay{{Character: "c2", Source: "stand_in"}}}}}); !strings.Contains(d, "with 3") || !strings.Contains(d, "c2 stand_in") {
		t.Errorf("describe: %q", d)
	}
	// Leaving for another space forgets the instance until its snapshot comes.
	r.Apply(&pb.Event{Seq: 4, Body: &pb.Event_SpaceChanged{SpaceChanged: &pb.SpaceChanged{Space: "tg"}}})
	if r.Instance != nil || r.Round != nil {
		t.Errorf("after a space change: instance %v, round %v", r.Instance, r.Round)
	}
}

// The replica follows the combat model from the events: mana spent
// and regained, slots set, a cast begun, landing or broken, effects put on and
// taken off, and it agrees with a fresh snapshot of the same state.
func TestReplicaFollowsTheCombatModel(t *testing.T) {
	snap := func(mana int64, slots []*pb.AbilitySlot, cast *pb.CastState, effects ...*pb.EffectState) *pb.Snapshot {
		return &pb.Snapshot{GameTimeMs: 1000, Self: &pb.SelfState{
			Entity: &pb.EntityState{Id: "c1", Pos: &pb.Pos{}, Hp: 50, MaxHp: 100}, Mana: mana, MaxMana: 60, GcdMs: 1500,
			Abilities: []*pb.AbilityInfo{{Id: "bolt", Name: "Bolt", CastMs: 2000, ManaCost: 10, Target: "enemy"}, {Id: "ward", Name: "Ward", CooldownMs: 6000, Target: "self"}},
			Slots:     slots, Cast: cast, Effects: effects}}
	}
	r := newReplica(snap(60, []*pb.AbilitySlot{{Slot: 1, Ability: "bolt"}}, nil))
	ev := func(t int64, body any) *pb.Event {
		e := &pb.Event{GameTimeMs: t}
		switch b := body.(type) {
		case *pb.CastStarted:
			e.Body = &pb.Event_CastStarted{CastStarted: b}
		case *pb.AbilityUsed:
			e.Body = &pb.Event_AbilityUsed{AbilityUsed: b}
		case *pb.CastEnded:
			e.Body = &pb.Event_CastCancelled{CastCancelled: b}
		case *pb.ResourceChanged:
			e.Body = &pb.Event_ResourceChanged{ResourceChanged: b}
		case *pb.SlotSet:
			e.Body = &pb.Event_SlotSet{SlotSet: b}
		case *pb.EffectApplied:
			e.Body = &pb.Event_EffectApplied{EffectApplied: b}
		case *pb.EffectExpired:
			e.Body = &pb.Event_EffectExpired{EffectExpired: b}
		}
		return e
	}
	r.Apply(ev(1100, &pb.SlotSet{Actor: "c1", Slot: 2, Ability: "ward"}))
	r.Apply(ev(1200, &pb.CastStarted{Actor: "c1", Target: "m1", Ability: "bolt", CastMs: 2000}))
	if r.Cast == nil || r.Cast.GetEndsAtMs() != 3200 || r.Cast.GetSlot() != 1 || r.GCDUntilMs != 2700 {
		t.Fatalf("after cast_started: cast %v, gcd until %d", r.Cast, r.GCDUntilMs)
	}
	r.Apply(ev(3200, &pb.ResourceChanged{Actor: "c1", Resource: "mana", Delta: -10, Reason: "cost"}))
	r.Apply(ev(3200, &pb.AbilityUsed{Actor: "c1", Target: "m1", Ability: "bolt", Slot: 1}))
	if r.Cast != nil || r.Mana != 50 {
		t.Errorf("after ability_used: cast %v, mana %d", r.Cast, r.Mana)
	}
	r.Apply(ev(3300, &pb.AbilityUsed{Actor: "c1", Target: "c1", Ability: "ward", Slot: 2}))
	if r.GCDUntilMs != 4800 || r.ReadyAtMs["ward"] != 9300 {
		t.Errorf("an instant ability: gcd until %d, ward ready at %d", r.GCDUntilMs, r.ReadyAtMs["ward"])
	}
	r.Apply(ev(3300, &pb.EffectApplied{Source: "c1", Target: "c1", Ability: "ward", Kind: "absorb", DurationMs: 18000}))
	r.Apply(ev(3300, &pb.EffectApplied{Source: "m1", Target: "m1", Ability: "x", Kind: "dot"})) // someone else's: not ours
	r.Apply(ev(3400, &pb.ResourceChanged{Actor: "c1", Resource: "mana", Delta: 12, Reason: "regen"}))
	want := snap(62, []*pb.AbilitySlot{{Slot: 1, Ability: "bolt"}, {Slot: 2, Ability: "ward", ReadyAtMs: 9300}}, nil, &pb.EffectState{Ability: "ward", Source: "c1", Kind: "absorb"})
	if diffs := r.Compare(want); len(diffs) != 0 {
		t.Errorf("the replica differs from the snapshot: %v", diffs)
	}
	// A cancelled cast and an expired effect leave the view; a heal is not clamped to a stale maximum.
	r.Apply(ev(5000, &pb.CastStarted{Actor: "c1", Target: "m1", Ability: "bolt", CastMs: 2000}))
	r.Apply(ev(5100, &pb.CastEnded{Actor: "c1", Target: "m1", Ability: "bolt", Reason: "moved"}))
	r.Apply(ev(5200, &pb.EffectExpired{Source: "c1", Target: "c1", Ability: "ward", Kind: "absorb"}))
	r.Apply(ev(5300, &pb.SlotSet{Actor: "c1", Slot: 2}))
	r.Apply(&pb.Event{Body: &pb.Event_Combat{Combat: &pb.Combat{Kind: pb.CombatKind_COMBAT_KIND_HEAL, Attacker: "c2", Target: "c1", Amount: 80, Ability: "mend"}}})
	if r.Cast != nil || len(r.Effects) != 0 || r.Slots[2] != "" || r.HP != 130 {
		t.Errorf("after the end of them: cast %v, effects %v, slots %v, hp %d", r.Cast, r.Effects, r.Slots, r.HP)
	}
	// Another's maximum, which no event tells, is at least the health a heal gave it.
	r.Entities["c2"] = &pb.EntityState{Id: "c2", Hp: 150, MaxHp: 188}
	r.Apply(&pb.Event{Body: &pb.Event_Combat{Combat: &pb.Combat{Kind: pb.CombatKind_COMBAT_KIND_HEAL, Attacker: "c1", Target: "c2", Amount: 183}}})
	if e := r.Entities["c2"]; e.GetHp() != 333 || e.GetMaxHp() != 333 {
		t.Errorf("another healed past a stale maximum: hp %d/%d", e.GetHp(), e.GetMaxHp())
	}
	for _, e := range []*pb.Event{
		ev(1, &pb.CastStarted{Actor: "c1", Target: "m", Ability: "bolt", CastMs: 2000}),
		ev(1, &pb.ResourceChanged{Actor: "c1", Resource: "mana", Delta: -10, Reason: "cost"}),
		ev(1, &pb.SlotSet{Actor: "c1", Slot: 2, Ability: "ward"}),
	} {
		if d := DescribeEvent(e); strings.Contains(d, "does not know") || !Involves(e, "c1") {
			t.Errorf("describe %q", d)
		}
	}
}

// RecentEventsWhere reaches past the events it leaves out (movement can crowd out
// the rest), and counts them.
func TestRecentEventsWhere(t *testing.T) {
	moved := &pb.Event{Body: &pb.Event_EntityMoved{EntityMoved: &pb.EntityMoved{Id: "m1"}}}
	quest := &pb.Event{Seq: 1, Body: &pb.Event_Quest{Quest: &pb.QuestEvent{Quest: "q", Reason: "done"}}}
	c := &Client{events: []*pb.Event{quest, moved, moved, {Seq: 4}, moved}}
	evs, skipped := c.RecentEventsWhere(2, func(e *pb.Event) bool { return e.GetEntityMoved() == nil })
	if len(evs) != 2 || evs[0] != quest || evs[1].GetSeq() != 4 || skipped != 3 {
		t.Errorf("got %v, %d skipped", evs, skipped)
	}
}
