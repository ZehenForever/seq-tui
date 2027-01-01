// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package agentkit

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	pb "github.com/ZehenForever/seq-tui/protocol/seqv1"
)

// Built-in stances for a second character: the
// stance set of the house companion, driving one of the account's own characters
// from the client, so that a duo needs no AI agent. A Stance reads the
// character's replica and says what to send; the client sends it as the
// character's own intents (a player-owned character, directed play while the
// human is present). It is the same rules the server runs for a companion
// (sim/companion.go), over what a client can see: no hidden state, and no
// knowledge of what a mob is targeting beyond the last blow it struck.
//
// A Stance is one character's driver; call Next about once a tick with the
// replica and send what it returns. It holds a little memory (where it last
// sent the character, and the abilities the server turned down), so keep one
// for the life of the connection.
type Stance struct {
	// Name is one of CompanionStances; Leader is the account's other character,
	// which the driven one follows, assists, guards and heals.
	Name   string
	Leader string
	// Own, in a turn-based instance, submits the stance's plan as the
	// character's own plan instead of a stand-in (see PlayRound).
	Own bool

	played uint64 // the last round the stance submitted a plan for
	dest   *pb.Pos
	// space is the space the stance last saw the character in, leaderAt where it
	// last saw the leader there and door the door it makes for after the leader
	// left by one.
	space    string
	leaderAt *pb.Pos
	door     *pb.Door
	refused  map[string]int64 // ability -> game time before which it is not tried again
	// released: the stance has released this death's body, and waits for
	// the respawn.
	released bool
}

// StanceRelease is what Refused is told when the server turned the stance's
// release down: it is tried again after the same pause as an ability.
const StanceRelease = "release"

// The thresholds (placeholders, as the server's): heal below this percent of
// the hit points, follow when farther than followMM, stand within nearMM.
const (
	stanceHealBelowPct = 60
	stanceFollowMM     = 6000
	stanceNearMM       = 3000
	stanceRetryMs      = 4000
	// stanceDoorMM: a leader last seen within this of a door left by it. Within
	// stanceDoorUseMM of the door the stance uses it (the server's reach is
	// core.DoorReachMM, 5000).
	stanceDoorMM    = 8000
	stanceDoorUseMM = 3500
)

// Refused tells the driver that the server turned an ability down (its
// requirement was not met: from behind, hidden, out of combat), so that it does
// not try it every tick. StanceRelease says the release was turned down.
func (s *Stance) Refused(replica *Replica, ability string) {
	if s.refused == nil {
		s.refused = map[string]int64{}
	}
	s.refused[ability] = replica.GameTimeMs + stanceRetryMs
	if ability == StanceRelease {
		s.released = false
	}
}

// Next is what the stance sends now, given the character's replica. An empty
// result means leave the character as it is. A dead character is released once
// (the zone respawns it after its delay), then left until it is alive:
// without it a partner that died stayed dead for good.
func (s *Stance) Next(r *Replica) []Intent {
	if r.Dead {
		if s.released || r.GameTimeMs < s.refused[StanceRelease] {
			return nil
		}
		s.released = true
		return []Intent{Release()}
	}
	s.released = false
	if r.Cast != nil {
		return nil
	}
	leader := r.Entities[s.Leader]
	if r.Space != s.space { // a new space: the door was taken, or this is the first look
		s.space, s.leaderAt, s.door, s.dest = r.Space, nil, nil, nil
	}
	if leader != nil {
		s.leaderAt, s.door = leader.GetPos(), nil
	} else if in := s.followThroughDoor(r); in != nil {
		return in
	}
	switch s.Name {
	case "passive":
		return s.hold(r)
	case "assist":
		if t := s.mob(r, r.Targets[s.Leader]); t != nil {
			return s.fight(r, t)
		}
	case "guard":
		if t := s.mob(r, r.AttackedBy[s.Leader]); t != nil {
			return s.fight(r, t)
		}
		if t := s.mob(r, r.AttackedBy[r.Self]); t != nil {
			return s.fight(r, t)
		}
	case "heal":
		if in := s.heal(r, leader); in != nil {
			return in
		}
	}
	return s.follow(r, leader)
}

func (s *Stance) mob(r *Replica, id string) *pb.EntityState {
	if id == "" {
		return nil
	}
	if m := r.Entities[id]; m != nil && m.GetKind() == pb.EntityKind_ENTITY_KIND_MOB && !m.GetDead() {
		return m
	}
	return nil
}

// followThroughDoor is what the stance sends when its leader was last seen
// next to a door and is no longer in the space: it goes to the door and uses
// it, so that a character on a stance follows its leader through a zone line or
// an instance entrance. Nothing if the leader has not left that way.
func (s *Stance) followThroughDoor(r *Replica) []Intent {
	if r.Dead || s.leaderAt == nil || r.Map == nil || r.Map.GetSpace() != r.Space {
		return nil
	}
	if s.door == nil {
		best := int64(stanceDoorMM + 1)
		for _, d := range r.Map.GetDoors() {
			if dd := Dist(d.GetPos(), s.leaderAt); dd < best {
				best, s.door = dd, d
			}
		}
		if s.door == nil {
			return nil
		}
		s.dest = nil // the walk after the leader is over: this one is to the door
	}
	if r.Dist(s.door.GetPos()) > stanceDoorUseMM {
		if s.dest == nil || Dist(s.dest, s.door.GetPos()) > stanceNearMM {
			s.dest = proto2pos(s.door.GetPos())
			return []Intent{MoveTo(s.dest.GetX(), s.dest.GetY())}
		}
		return []Intent{}
	}
	s.dest = nil
	return []Intent{UseDoor(s.door.GetId())}
}

// hold stops the character and has it fight nothing.
func (s *Stance) hold(r *Replica) []Intent {
	var out []Intent
	if s.dest != nil {
		out, s.dest = append(out, Stop()), nil
	}
	if r.Target != "" || r.AutoAttack {
		out = append(out, Target(""))
	}
	return out
}

// follow keeps the character near its leader and its hands empty.
func (s *Stance) follow(r *Replica, leader *pb.EntityState) []Intent {
	var out []Intent
	if r.Target != "" || r.AutoAttack {
		out = append(out, Target(""))
	}
	if leader == nil {
		return out
	}
	switch d := r.Dist(leader.GetPos()); {
	case d > stanceFollowMM:
		if s.dest == nil || Dist(s.dest, leader.GetPos()) > stanceNearMM {
			s.dest = proto2pos(leader.GetPos())
			out = append(out, MoveTo(s.dest.GetX(), s.dest.GetY()))
		}
	case d <= stanceNearMM && s.dest != nil:
		s.dest = nil
		out = append(out, Stop())
	}
	return out
}

// fight attacks the mob: target it, use the first attack the kit has ready, and
// close in (melee) or hold at casting range.
func (s *Stance) fight(r *Replica, t *pb.EntityState) []Intent {
	var out []Intent
	if r.Target != t.GetId() {
		out = append(out, Target(t.GetId()))
	}
	slot, a := s.ability(r, func(a *pb.AbilityInfo) bool {
		return a.GetTarget() == "enemy" && strings.Contains(strings.ToLower(a.GetDescription()), "damage") &&
			(a.GetRangeMm() <= 0 && r.Dist(t.GetPos()) <= r.MeleeMm || a.GetRangeMm() > 0 && r.Dist(t.GetPos()) <= a.GetRangeMm())
	})
	if a != nil {
		if s.dest != nil && a.GetCastMs() > 0 {
			out, s.dest = append(out, Stop()), nil
		}
		return append(out, UseAbility(slot, t.GetId()))
	}
	hold := r.MeleeMm
	if r.MaxMana > 0 {
		for _, id := range r.Slots {
			if a := r.Abilities[id]; a != nil && a.GetTarget() == "enemy" && a.GetRangeMm() > hold && strings.Contains(strings.ToLower(a.GetDescription()), "damage") {
				hold = a.GetRangeMm() * 3 / 4
			}
		}
	}
	if r.Dist(t.GetPos()) <= hold {
		if s.dest != nil {
			out, s.dest = append(out, Stop()), nil
		}
		if !r.AutoAttack && r.Dist(t.GetPos()) <= r.MeleeMm {
			out = append(out, Attack(true))
		}
		return out
	}
	if s.dest == nil || Dist(s.dest, t.GetPos()) > r.MeleeMm {
		s.dest = proto2pos(t.GetPos())
		out = append(out, MoveTo(s.dest.GetX(), s.dest.GetY()))
	}
	return out
}

// heal mends the group member that is hurt worst below the threshold (the
// leader or the character itself), with the smallest heal that covers it.
func (s *Stance) heal(r *Replica, leader *pb.EntityState) []Intent {
	var worst *pb.EntityState
	var who string
	worstPct := int64(101)
	consider := func(id string, hp, max int64, dead bool) {
		if dead || max <= 0 {
			return
		}
		if pct := hp * 100 / max; pct < stanceHealBelowPct && pct < worstPct {
			worstPct, who = pct, id
			worst = r.Entities[id]
		}
	}
	if leader != nil {
		consider(leader.GetId(), leader.GetHp(), leader.GetMaxHp(), leader.GetDead())
	}
	consider(r.Self, r.HP, r.MaxHP, r.Dead)
	if who == "" {
		return nil
	}
	deficit := int64(0)
	if who == r.Self {
		deficit = r.MaxHP - r.HP
	} else if worst != nil {
		deficit = worst.GetMaxHp() - worst.GetHp()
	}
	bestSlot, bestAmount := 0, int64(0)
	for _, slot := range sortedSlots(r) {
		a := r.Abilities[r.Slots[slot]]
		if a == nil || !s.usable(r, a) || !strings.Contains(strings.ToLower(a.GetDescription()), "heals") {
			continue
		}
		if a.GetTarget() == "self" && who != r.Self || a.GetTarget() != "self" && a.GetTarget() != "ally" {
			continue
		}
		if a.GetTarget() == "ally" && who != r.Self && worst != nil && r.Dist(worst.GetPos()) > a.GetRangeMm() {
			continue
		}
		amt := healAmountOf(a.GetDescription())
		better := false
		switch {
		case bestSlot == 0:
			better = true
		case bestAmount < deficit:
			better = amt > bestAmount
		default:
			better = amt >= deficit && amt < bestAmount
		}
		if better {
			bestSlot, bestAmount = slot, amt
		}
	}
	if bestSlot == 0 {
		return nil
	}
	var out []Intent
	if s.dest != nil && r.Abilities[r.Slots[bestSlot]].GetCastMs() > 0 {
		out, s.dest = append(out, Stop()), nil
	}
	return append(out, UseAbility(bestSlot, who))
}

// ability is the first slot, in slot order, whose ability the character can start
// now and which suits.
func (s *Stance) ability(r *Replica, suits func(*pb.AbilityInfo) bool) (int, *pb.AbilityInfo) {
	for _, slot := range sortedSlots(r) {
		if a := r.Abilities[r.Slots[slot]]; a != nil && s.usable(r, a) && suits(a) {
			return slot, a
		}
	}
	return 0, nil
}

// usable: off the global cooldown and its own, with the mana, not just
// turned down, and not on (a second use would turn it off).
func (s *Stance) usable(r *Replica, a *pb.AbilityInfo) bool {
	now := r.GameTimeMs
	return !r.On(a.GetId()) && now >= r.GCDUntilMs && now >= r.ReadyAtMs[a.GetId()] && a.GetManaCost() <= r.Mana && now >= s.refused[a.GetId()]
}

func sortedSlots(r *Replica) []int {
	var out []int
	for n := range r.Slots {
		if r.Slots[n] != "" {
			out = append(out, n)
		}
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j-1] > out[j]; j-- {
			out[j-1], out[j] = out[j], out[j-1]
		}
	}
	return out
}

var healWords = regexp.MustCompile(`(?i)heals (\d+)(?:-(\d+))?`)

// healAmountOf reads how much an ability's description says it heals ("Heals
// 15-20. On an ally ..."): the top of the range.
func healAmountOf(desc string) int64 {
	m := healWords.FindStringSubmatch(desc)
	if m == nil {
		return 0
	}
	top := m[1]
	if m[2] != "" {
		top = m[2]
	}
	n, _ := strconv.ParseInt(top, 10, 64)
	return n
}

// Turn-based play: a duo in a turn-based instance. Game time is paused
// between rounds and a character takes plans, not bare intents, so a character
// on a stance is played by submitting, each round, the plan its stance makes of
// the replica: the same steps the stance would send in real time, as one plan
// (at most one movement and one action). By default it is a stand-in plan:
// the account's agent playing the turn for a character nobody else plays, used
// at the deadline when the character has no plan of its own. Own makes it the
// character's own plan instead, which lets a round run as soon as everyone has
// submitted. Only an agent credential may submit a stand-in.

// PlanSteps turns what a stance sends into the steps of a plan. A plan holds at
// most one movement and one ability or auto-attack toggle, so a second of
// either is dropped; anything a plan cannot hold is dropped too.
func PlanSteps(ins []Intent) []Step {
	var out []Step
	moved, acted := false, false
	for _, in := range ins {
		var m pb.Intent
		in(&m)
		switch b := m.GetBody().(type) {
		case *pb.Intent_Move:
			if !moved {
				moved = true
				out = append(out, func(p *pb.PlanStep) { p.Body = &pb.PlanStep_Move{Move: b.Move} })
			}
		case *pb.Intent_UseDoor:
			if !moved { // a door is the plan's movement
				moved = true
				out = append(out, StepUseDoor(b.UseDoor.GetDoor()))
			}
		case *pb.Intent_Stop:
			out = append(out, StepStop())
		case *pb.Intent_Target:
			out = append(out, StepTarget(b.Target.GetTarget()))
		case *pb.Intent_Attack:
			if !acted {
				acted = true
				out = append(out, StepAttack(b.Attack.GetOn()))
			}
		case *pb.Intent_UseAbility:
			if !acted {
				acted = true
				out = append(out, StepUseAbility(int(b.UseAbility.GetSlot()), b.UseAbility.GetTarget()))
			}
		}
	}
	return out
}

// RoundPlan is the plan the stance makes of the replica for the round now open:
// what Next would send, as steps.
// A plan cannot hold a release: a dead character plans nothing.
func (s *Stance) RoundPlan(r *Replica) []Step {
	if r.Dead {
		return nil
	}
	return PlanSteps(s.Next(r))
}

// PlayRound submits the stance's plan for the round that is open, if there is
// one and the stance has not played it, and returns its number (0 if it
// submitted nothing). A plan the server turned down because the round had
// closed, or the instance had ended, is not an error: the stance carries on with the next round.
func (s *Stance) PlayRound(ctx context.Context, c *Client) (uint64, error) {
	var round uint64
	var steps []Step
	c.View(func(r *Replica) {
		if r.Round == nil || !r.Round.Open || r.Round.Number <= s.played {
			return
		}
		round, steps = r.Round.Number, s.RoundPlan(r)
	})
	if round == 0 {
		return 0, nil
	}
	plan := StandIn(steps...)
	if s.Own {
		plan = TurnSubmit(steps...)
	}
	res, err := c.Do(ctx, "stance-plan", plan)
	if err != nil {
		return 0, err
	}
	s.played = round
	if !res.GetAccepted() {
		// round_closed: the round ended first. not_turn_based: the instance did, and
		// the character is back in the world while the replica still shows the last
		// round open; the next round never opens. moving: the plan met the
		// character on its way out of the instance through a door.
		if r := res.GetReason(); r == "round_closed" || r == "not_turn_based" || r == "moving" {
			return 0, nil
		}
		return 0, fmt.Errorf("agentkit: the stance's plan for round %d was refused: %s", round, res.GetReason())
	}
	return round, nil
}

// PlayRounds plays every round of a turn-based instance as it opens, until ctx
// is done or a plan fails: it waits for a round to open (the round_started
// event), submits the stance's plan and waits for the next.
func (s *Stance) PlayRounds(ctx context.Context, c *Client) error {
	for {
		if err := c.Until(ctx, "a round to open for the stance", func(r *Replica) bool {
			return r.Round != nil && r.Round.Open && r.Round.Number > s.played
		}); err != nil {
			return err
		}
		if _, err := s.PlayRound(ctx, c); err != nil {
			return err
		}
	}
}
