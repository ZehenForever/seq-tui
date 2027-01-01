// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package agentkit

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	pb "github.com/ZehenForever/seq-tui/protocol/seqv1"
)

// Assignments: an agent playing alone works to an
// assignment and leaves an away report. An Assignment is a goal, an area, a time
// limit, what to avoid and when to stop; it runs on the stance driver (its fights
// are a Stance's), from the client, as a player's own client would play: no hidden
// state, nothing the character could not see or do.
//
// The good-neighbour rules are the assignment's, not the caller's to turn off: it
// never engages a mob in someone else's fight (the server's encounter_owned makes
// that certain), never goes to a camp another character holds, leaves a spot when a
// person arrives to hunt it, never starts a trade (and closes one another opens),
// and stops for a Rare or Named creature, leaving it for its player.
//
// Next is the whole decision, deterministic in the replica and the clock it is
// given; Run drives a connected Agent with it and returns the AwayReport.

// The goals an assignment works to.
const (
	GoalHunt   = "hunt"   // hunt the area's ordinary mobs
	GoalGather = "gather" // fill a gather contract the character holds, in the area
	GoalErrand = "errand" // repeat a finished contract: take it at its board, do it, hand it in, again
	GoalSell   = "sell"   // sell junk at a vendor, then bank the gear in the bags
)

// Goals lists the goals, in the order they are offered.
var Goals = []string{GoalHunt, GoalGather, GoalErrand, GoalSell}

// The bounds and defaults of an assignment (placeholders).
const (
	AssignmentMinLimit = 15 * time.Minute
	AssignmentMaxLimit = 12 * time.Hour
	// AssignmentHealthPct is the share of hit points below which it stops, when
	// the assignment sets none.
	AssignmentHealthPct = 30
	// AssignmentBand is how many levels a camp may be above or below the
	// character and still be within its level band.
	AssignmentBand = 3
	// assignSpotMM: a spot is a camp, and it covers this far around the camp's
	// place; a character within it is at the spot.
	assignSpotMM = 20000
	// assignSpotWaitMs is how long, in game time, it stands at a spot with
	// nothing to fight before it tries the area's next spot.
	assignSpotWaitMs = 30000
	// assignRetryMs is how long it waits before sending an NPC or loot intent
	// again that has had no effect.
	assignRetryMs = 3000
	// assignReachMM is an NPC's reach when the replica has not said it.
	assignReachMM = 4000
)

// The reasons an assignment ends, as the away report gives them.
const (
	StopLimit     = "the time limit was reached"
	StopDied      = "the character died"
	StopHealth    = "health fell below the share set"
	StopBagsFull  = "the bags are full"
	StopLevel     = "the level set was reached"
	StopBudget    = "the daily unattended budget is used up"
	StopRare      = "a Rare or Named creature was seen; it is left for the player"
	StopTakenOver = "the character was taken over"
	StopDone      = "the goal is done"
	StopPeople    = "people are hunting every spot of the area"
	StopBoard     = "the contract board will not give the contract now"
	// StopZoneFull: the server told the character it is one agent on its own too many in the zone.
	StopZoneFull = "this zone keeps only a few agents on their own for its people, so the character must leave it: try another zone, later, or away work off the map"
	StopEnded    = "the assignment was ended"
	StopLost     = "the connection was lost"
)

// Avoid is what an assignment keeps away from, besides the camps other
// characters hold (always). Areas are named areas or camps (as Area names them);
// Kinds are mob kinds or names, never fought (except one that attacks first).
type Avoid struct {
	Areas []string
	Kinds []string
}

// StopWhen is when an assignment stops, besides any death, full bags, a Rare or
// Named creature seen, the time limit and the character taken over (always).
// HealthBelowPct is the share of hit points below which it stops (0: the
// default, AssignmentHealthPct); Level a level it stops at (0: none); PastBudget
// carries on, at the reduced rate, once the account's daily unattended budget is
// used up, where it would stop.
type StopWhen struct {
	HealthBelowPct int64
	Level          int64
	PastBudget     bool
}

// AwayReport is what an assignment did, for its player: how long it ran and why
// it stopped, the XP, crowns and items it gained, deaths, the tells it received
// (Tells: other players' words, which a reader marks untrusted) and what it
// stopped for or left to others.
type AwayReport struct {
	Goal, Area     string
	Started, Ended time.Time
	Reason         string
	// StoppedFor names what it stopped for (a creature, a person), if anything.
	StoppedFor string
	XP, Crowns int64
	Levels     int64
	Items      []string // item ids new in the bags, one entry each
	Deaths     int
	// Left are the spots it left to people who came to hunt them.
	Left []string
	// Contracts counts the contracts it handed in (an errand's repeats).
	Contracts int
	Tells     []*pb.ChatMessage
}

// Ran is how long it ran, the report so far if it is still running.
func (r *AwayReport) Ran(now time.Time) time.Duration {
	if !r.Ended.IsZero() {
		now = r.Ended
	}
	return now.Sub(r.Started)
}

// Assignment is one assignment and its state. Set the fields, Check it against
// the character's replica, then call Next about once a tick, or Run.
type Assignment struct {
	Goal  string
	Area  string
	Limit time.Duration
	// Contract is the contract a gather or errand works on, by id; Board the
	// board an errand takes it from and hands it in at (an NPC id; empty: the
	// zone's nearest).
	Contract string
	Board    string
	Avoid    Avoid
	Stop     StopWhen

	mu       sync.Mutex
	started  bool
	report   AwayReport
	fighter  Stance
	spots    []assignSpot
	poly     []*pb.Pos // the area's polygon, for a named area
	at       int       // the spot it works at
	idleAt   int64     // game time it found nothing to fight at the spot (0: busy)
	shunned  map[string]bool
	startXP  int64
	startCr  int64
	startLvl int64
	startInv []string
	dead     bool
	dest     *pb.Pos
	sent     map[string]int64 // an NPC or loot intent -> game time it was last sent
	talked   bool             // an errand has talked to the board on this visit
	sold     bool             // a sell has sold its junk
	banked   map[string]bool  // a sell's gear items deposited
	chatSeen int              // the chat lines there were when it began, then read
	evSeen   Cursor           // the events there were when it began, then read (the server's denials)
	declared time.Time        // when it last declared the character on an assignment
}

// assignDeclareEvery is how often Tick may declare the character on an
// assignment again, while the server's label has yet to follow.
const assignDeclareEvery = 2 * time.Second

type assignSpot struct {
	name  string
	pos   *pb.Pos
	level int64
}

// Check says whether the assignment can run for the character as the replica
// shows it, and fixes its spots: a goal it knows, a time limit within bounds, an
// area of the zone's map within the character's level band, and what the goal
// needs (the contract held, a board, a vendor). It is the assign tool's refusal.
func (a *Assignment) Check(r *Replica) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !slices.Contains(Goals, a.Goal) {
		return fmt.Errorf("goal must be one of %s", strings.Join(Goals, ", "))
	}
	if a.Limit < AssignmentMinLimit || a.Limit > AssignmentMaxLimit {
		return fmt.Errorf("the time limit is from %v to %v", AssignmentMinLimit, AssignmentMaxLimit)
	}
	if p := a.Stop.HealthBelowPct; p < 0 || p > 99 {
		return errors.New("health below is a share from 1 to 99 percent")
	}
	if r.Map == nil || r.Map.GetSpace() != r.Space {
		return errors.New("the zone's map has not arrived yet; look again in a moment")
	}
	if r.Instance != nil || r.Round != nil {
		return errors.New("an assignment runs in a world zone, not on an expedition")
	}
	if a.Goal == GoalSell {
		if assignNPC(r, "vendor", "") == nil {
			return errors.New("no vendor on this zone's map: start a sell in a town")
		}
	} else if err := a.placeArea(r); err != nil {
		return err
	}
	switch a.Goal {
	case GoalGather:
		c := r.Contract(a.Contract)
		if c == nil || c.GetKind() != "gather" {
			return errors.New("a gather names a gather contract you hold (contract: its id)")
		}
	case GoalErrand:
		c := r.Contract(a.Contract)
		if c == nil || (c.GetKind() != "hunt" && c.GetKind() != "gather") {
			return errors.New("an errand names a hunt or gather contract you hold, to repeat (contract: its id)")
		}
		if b := assignNPC(r, "contract_board", a.Board); b == nil {
			return errors.New("no contract board on this zone's map to repeat it at")
		} else {
			a.Board = b.id
		}
	}
	return nil
}

// placeArea finds the area's spots: a named area of the map (the camps inside
// it), else the camps named by id or by their mob, keeping those within the
// character's level band.
func (a *Assignment) placeArea(r *Replica) error {
	name := strings.TrimSpace(a.Area)
	if name == "" {
		return errors.New("an assignment needs an area: a named area or a camp of this zone")
	}
	a.spots, a.poly = nil, nil
	for _, ar := range r.Map.GetAreas() {
		if ar.GetName() != "" && strings.EqualFold(ar.GetName(), name) {
			a.poly = ar.GetPoly()
			break
		}
	}
	var all []assignSpot
	for _, c := range r.Map.GetCamps() {
		in := strings.EqualFold(c.GetId(), name) || strings.EqualFold(c.GetMob(), name)
		if a.poly != nil {
			in = insidePoly(c.GetPos(), a.poly)
		}
		if in {
			all = append(all, assignSpot{name: c.GetId(), pos: c.GetPos(), level: c.GetLevel()})
		}
	}
	if len(all) == 0 {
		return fmt.Errorf("%q is no named area or camp of this zone (the map lists them)", name)
	}
	for _, s := range all {
		if d := s.level - r.Level; d >= -AssignmentBand && d <= AssignmentBand && !a.avoidsArea(r, s) {
			a.spots = append(a.spots, s)
		}
	}
	if len(a.spots) == 0 {
		return fmt.Errorf("no camp of %q is within your level band (%d to %d) and not avoided", name, r.Level-AssignmentBand, r.Level+AssignmentBand)
	}
	return nil
}

func (a *Assignment) avoidsArea(r *Replica, s assignSpot) bool {
	for _, av := range a.Avoid.Areas {
		if strings.EqualFold(av, s.name) {
			return true
		}
		for _, ar := range r.Map.GetAreas() {
			if strings.EqualFold(ar.GetName(), av) && insidePoly(s.pos, ar.GetPoly()) {
				return true
			}
		}
	}
	return false
}

// Report is the away report as it stands: the finished one once the assignment
// has ended.
func (a *Assignment) Report() AwayReport {
	a.mu.Lock()
	defer a.mu.Unlock()
	rep := a.report
	rep.Items, rep.Left, rep.Tells = slices.Clone(rep.Items), slices.Clone(rep.Left), slices.Clone(rep.Tells)
	return rep
}

// Over says whether the assignment has ended.
func (a *Assignment) Over() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return !a.report.Ended.IsZero()
}

// End ends the assignment for a reason from outside it (taken over, ended by
// the agent, the connection lost); an assignment already over keeps its reason.
func (a *Assignment) End(now time.Time, reason string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.report.Ended.IsZero() {
		a.report.Ended, a.report.Reason = now, reason
	}
}

// Denied tells the assignment the server refused what it sent: a mob in someone
// else's fight is never tried again, an ability turned down rests, and a board
// that will not give the contract ends an errand.
func (a *Assignment) Denied(r *Replica, now time.Time, target, ability, reason string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	switch {
	case (reason == "encounter_owned" || reason == "person_first" || reason == "agent_here") && target != "":
		a.shun(target) // a person comes first, and one agent to a camp: the server's rules, for another spot
	case reason == "agents_full":
		if a.report.Ended.IsZero() {
			a.report.Ended, a.report.Reason = now, StopZoneFull
		}
	case reason == "contract_rate" || reason == "contract_held" || reason == "no_such_contract":
		if a.report.Ended.IsZero() {
			a.report.Ended, a.report.Reason = now, StopBoard
		}
	case ability != "":
		a.fighter.Refused(r, ability)
	}
}

func (a *Assignment) shun(mob string) {
	if a.shunned == nil {
		a.shunned = map[string]bool{}
	}
	a.shunned[mob] = true
}

// Tell adds a tell the character received while on the assignment.
func (a *Assignment) Tell(m *pb.ChatMessage) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.report.Tells = append(a.report.Tells, m)
}

// Next is what the character does now: the intents to send, nothing when it is
// to stand as it is. Once a stop condition holds the assignment ends (Over) and
// Next stands the character down. meter is the account's unattended budget as
// the server last told it (nil: not told).
func (a *Assignment) Next(r *Replica, now time.Time, meter *pb.UnattendedMeter) []Intent {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.start(r, now)
	if !a.report.Ended.IsZero() {
		return nil
	}
	a.tally(r)
	if reason, what := a.stopFor(r, now, meter); reason != "" {
		a.report.Ended, a.report.Reason, a.report.StoppedFor = now, reason, what
		return a.standDown(r)
	}
	if r.Dead || r.Cast != nil {
		return nil
	}
	if r.Trade != nil { // never trades: a window another character opened is closed
		return []Intent{TradeCancel()}
	}
	switch a.Goal {
	case GoalSell:
		return a.sell(r, now)
	case GoalErrand:
		if c := r.Contract(a.Contract); c == nil || c.GetReady() {
			return a.errandAtBoard(r, now, c)
		}
	}
	a.talked = false
	return a.hunt(r, now)
}

// start notes where the assignment begins, the first time; the caller holds a.mu.
func (a *Assignment) start(r *Replica, now time.Time) {
	if a.started {
		return
	}
	a.started = true
	a.report = AwayReport{Goal: a.Goal, Area: a.Area, Started: now}
	a.startXP, a.startCr, a.startLvl, a.startInv = r.XP, r.Crowns, r.Level, slices.Clone(r.Inventory)
	a.fighter = Stance{Name: "assist"}
}

// tally keeps the report current with the replica.
func (a *Assignment) tally(r *Replica) {
	if r.Dead && !a.dead {
		a.report.Deaths++
	}
	a.dead = r.Dead
	a.report.XP, a.report.Crowns, a.report.Levels = r.XP-a.startXP, r.Crowns-a.startCr, r.Level-a.startLvl
	a.report.Items = itemsGained(a.startInv, r.Inventory)
}

// stopFor is the stop condition that holds, and what it stopped for.
func (a *Assignment) stopFor(r *Replica, now time.Time, meter *pb.UnattendedMeter) (string, string) {
	pct := a.Stop.HealthBelowPct
	if pct == 0 {
		pct = AssignmentHealthPct
	}
	switch {
	case r.Dead:
		return StopDied, ""
	case now.Sub(a.report.Started) >= a.Limit:
		return StopLimit, ""
	case r.MaxHP > 0 && r.HP*100 < r.MaxHP*pct:
		return StopHealth, ""
	case a.Stop.Level > 0 && r.Level >= a.Stop.Level:
		return StopLevel, ""
	case a.Goal != GoalSell && r.InventorySize > 0 && r.BagSlots >= r.InventorySize:
		return StopBagsFull, ""
	case meter.GetReduced() && !a.Stop.PastBudget:
		return StopBudget, ""
	}
	if m := rareInView(r); m != nil {
		return StopRare, m.GetName()
	}
	if a.Goal == GoalGather {
		if c := r.Contract(a.Contract); c == nil || c.GetReady() {
			return StopDone, ""
		}
	}
	return "", ""
}

// standDown is what a stopped assignment sends: stop walking and fighting.
func (a *Assignment) standDown(r *Replica) []Intent {
	if r.Dead {
		return nil
	}
	out := []Intent{Stop()}
	if r.AutoAttack {
		out = append(out, Attack(false))
	}
	if r.Target != "" {
		out = append(out, Target(""))
	}
	return out
}

// rareInView is a living Rare or Named creature in view: a mob the server marks
// rare, or one that is none of the zone's camp mobs (a named alternate, a world
// event's), which is for attended play.
func rareInView(r *Replica) *pb.EntityState {
	camp := map[string]bool{}
	for _, c := range r.Map.GetCamps() {
		camp[strings.ToLower(c.GetMob())] = true
	}
	var found *pb.EntityState
	for _, e := range r.Entities {
		if e.GetKind() != pb.EntityKind_ENTITY_KIND_MOB || e.GetDead() || e.GetOwner() != "" {
			continue
		}
		if e.GetRare() || r.Map != nil && !camp[strings.ToLower(e.GetName())] {
			if found == nil || e.GetId() < found.GetId() {
				found = e
			}
		}
	}
	return found
}

// ours says whether an entity is the character or of its group.
func ours(r *Replica, id string) bool {
	if id == r.Self {
		return true
	}
	_, in := r.Party[id]
	return in
}

// othersFight says whether the mob is in a fight that is not the character's
// group's: an open encounter someone else owns, or a target someone else is.
func (a *Assignment) othersFight(r *Replica, m *pb.EntityState) bool {
	if a.shunned[m.GetId()] {
		return true
	}
	for _, e := range r.Encounters {
		if e.GetMob() == m.GetId() && !ours(r, e.GetOwner()) {
			return true
		}
	}
	t := m.GetTarget()
	return t != "" && !ours(r, t)
}

// person says whether the entity is another person's character: a character
// driven by a person, of no one's party here, not a companion.
func person(r *Replica, e *pb.EntityState) bool {
	return e.GetKind() == pb.EntityKind_ENTITY_KIND_CHARACTER && e.GetOwner() == "" && !ours(r, e.GetId()) &&
		e.GetControl() == pb.Control_CONTROL_PERSON && !e.GetDead()
}

// held says whether another character (anyone's, not the group's) stands at the
// spot: a camp another character is holding.
func held(r *Replica, s assignSpot) (bool, string) {
	for _, e := range r.Entities {
		if e.GetKind() == pb.EntityKind_ENTITY_KIND_CHARACTER && e.GetOwner() == "" && !ours(r, e.GetId()) && !e.GetDead() && Dist(e.GetPos(), s.pos) <= assignSpotMM {
			return true, e.GetName()
		}
	}
	return false, ""
}

// hunt fights the area's ordinary mobs: what attacks the character first, then
// its loot, then the nearest mob of the spot nobody else fights.
func (a *Assignment) hunt(r *Replica, now time.Time) []Intent {
	for _, id := range r.Attackers { // its own fight: finish it, wherever it is
		if m := a.fighter.mob(r, id); m != nil {
			a.dest = nil
			return a.fighter.fight(r, m)
		}
	}
	if r.InCombat {
		return nil
	}
	if in := a.loot(r); in != nil {
		return in
	}
	sp := a.spots[a.at]
	// Leave a spot when a person arrives to hunt it; skip one any other
	// character holds.
	if h, who := held(r, sp); h {
		if p := a.personAt(r, sp); p != "" {
			a.report.Left = append(a.report.Left, sp.name+" (to "+p+")")
		}
		if !a.nextSpot(r) {
			a.report.Ended, a.report.Reason, a.report.StoppedFor = now, StopPeople, who
			return a.standDown(r)
		}
		sp = a.spots[a.at]
	}
	var best *pb.EntityState
	for _, e := range r.Entities {
		if !a.fair(r, e) || Dist(e.GetPos(), sp.pos) > assignSpotMM {
			continue
		}
		if best == nil || r.Dist(e.GetPos()) < r.Dist(best.GetPos()) || r.Dist(e.GetPos()) == r.Dist(best.GetPos()) && e.GetId() < best.GetId() {
			best = e
		}
	}
	if best != nil {
		a.idleAt, a.dest = 0, nil
		return a.fighter.fight(r, best)
	}
	out := []Intent{}
	if r.Target != "" || r.AutoAttack {
		out = append(out, Target(""))
	}
	if r.Dist(sp.pos) > stanceNearMM {
		return append(out, a.walk(r, sp.pos)...)
	}
	a.dest = nil
	if a.idleAt == 0 {
		a.idleAt = r.GameTimeMs
	} else if r.GameTimeMs-a.idleAt >= assignSpotWaitMs && len(a.spots) > 1 {
		a.idleAt = 0
		a.nextSpot(r)
	}
	return out
}

// fair says whether the mob is one the assignment may start a fight with: alive,
// ordinary, not avoided, in the area, and in nobody else's fight.
func (a *Assignment) fair(r *Replica, e *pb.EntityState) bool {
	if e.GetKind() != pb.EntityKind_ENTITY_KIND_MOB || e.GetDead() || e.GetOwner() != "" || e.GetRare() {
		return false
	}
	for _, k := range a.Avoid.Kinds {
		if strings.EqualFold(k, e.GetMobKind()) || strings.EqualFold(k, e.GetName()) {
			return false
		}
	}
	if a.poly != nil && !insidePoly(e.GetPos(), a.poly) {
		return false
	}
	return !a.othersFight(r, e)
}

func (a *Assignment) personAt(r *Replica, s assignSpot) string {
	for _, e := range r.Entities {
		if person(r, e) && Dist(e.GetPos(), s.pos) <= assignSpotMM {
			return e.GetName()
		}
	}
	return ""
}

// nextSpot moves to the area's next spot no other character holds; false when
// every one is held.
func (a *Assignment) nextSpot(r *Replica) bool {
	for i := 1; i <= len(a.spots); i++ {
		n := (a.at + i) % len(a.spots)
		if h, _ := held(r, a.spots[n]); !h {
			a.at, a.dest, a.idleAt = n, nil, 0
			return true
		}
	}
	return false
}

// loot takes the character's drops: walks to the nearest and loots all within
// reach.
func (a *Assignment) loot(r *Replica) []Intent {
	var near *pb.LootDropState
	for _, d := range r.Drops {
		if d.GetCanLoot() && (near == nil || r.Dist(d.GetPos()) < r.Dist(near.GetPos())) {
			near = d
		}
	}
	if near == nil {
		return nil
	}
	if r.Dist(near.GetPos()) > lootReachMM {
		return a.walk(r, near.GetPos())
	}
	return a.once(r, "loot", LootAll())
}

// lootReachMM is a little inside the server's loot range (core.LootRangeMM).
const lootReachMM = 4500

// walk sends the character to a point, once for each new destination.
func (a *Assignment) walk(r *Replica, p *pb.Pos) []Intent {
	if a.dest != nil && Dist(a.dest, p) <= stanceNearMM {
		return []Intent{}
	}
	a.dest = proto2pos(p)
	return []Intent{MoveTo(p.GetX(), p.GetY())}
}

// once sends an intent no more than once in assignRetryMs of game time.
func (a *Assignment) once(r *Replica, key string, in Intent) []Intent {
	if a.sent == nil {
		a.sent = map[string]int64{}
	}
	if at, ok := a.sent[key]; ok && r.GameTimeMs-at < assignRetryMs && r.GameTimeMs >= at {
		return []Intent{}
	}
	a.sent[key] = r.GameTimeMs
	return []Intent{in}
}

type assignNPCAt struct {
	id    string
	pos   *pb.Pos
	reach int64
}

// assignNPC is the NPC of the role, by id if one is named: in view, else on the
// zone's map; the nearest.
func assignNPC(r *Replica, role, id string) *assignNPCAt {
	fits := func(nid, nrole string, roles []string) bool {
		return (id == "" || nid == id) && (nrole == role || slices.Contains(roles, role))
	}
	var best *assignNPCAt
	consider := func(n assignNPCAt) {
		if best == nil || r.Dist(n.pos) < r.Dist(best.pos) {
			best = &n
		}
	}
	for _, n := range r.NPCs {
		if fits(n.GetId(), n.GetRole(), n.GetRoles()) {
			consider(assignNPCAt{n.GetId(), n.GetPos(), n.GetReachMm()})
		}
	}
	if best != nil {
		return best
	}
	for _, n := range r.Map.GetNpcs() {
		if fits(n.GetId(), n.GetRole(), nil) {
			consider(assignNPCAt{n.GetId(), n.GetPos(), 0})
		}
	}
	return best
}

// reach walks to the NPC; true when the character stands within its reach.
func (a *Assignment) reach(r *Replica, n *assignNPCAt) ([]Intent, bool) {
	reach := n.reach
	if v := r.NPCs[n.id]; v != nil && v.GetReachMm() > 0 {
		reach = v.GetReachMm()
	}
	if reach <= 0 {
		reach = assignReachMM
	}
	if r.Dist(n.pos) > reach-500 {
		return a.walk(r, n.pos), false
	}
	a.dest = nil
	return nil, true
}

// errandAtBoard hands a finished contract in at its board, and takes it again.
func (a *Assignment) errandAtBoard(r *Replica, now time.Time, c *pb.ContractInfo) []Intent {
	b := assignNPC(r, "contract_board", a.Board)
	if b == nil {
		a.report.Ended, a.report.Reason = now, StopBoard
		return a.standDown(r)
	}
	walk, there := a.reach(r, b)
	if !there {
		return walk
	}
	if c != nil { // ready: hand it in
		return a.once(r, "turn_in", ContractTurnIn(b.id, a.Contract))
	}
	for _, p := range r.BoardPending(b.id) {
		if p.GetId() == a.Contract {
			return []Intent{} // taken; the account's ledger has yet to answer
		}
	}
	if !a.talked {
		a.talked = true
		return []Intent{Talk(b.id)}
	}
	for _, o := range r.Offers(b.id) {
		if o.GetId() == a.Contract {
			return a.once(r, "accept", ContractAccept(b.id, a.Contract))
		}
	}
	if len(r.Offers(b.id)) == 0 {
		return []Intent{} // the board's answer to the talk is still on its way
	}
	a.report.Ended, a.report.Reason = now, StopBoard
	return a.standDown(r)
}

// sell sells junk at the nearest vendor, then banks the gear in the bags (items
// with a gear slot) at the nearest banker, if the zone has one.
func (a *Assignment) sell(r *Replica, now time.Time) []Intent {
	if !a.sold {
		v := assignNPC(r, "vendor", "")
		if v == nil {
			a.report.Ended, a.report.Reason = now, StopDone
			return a.standDown(r)
		}
		walk, there := a.reach(r, v)
		if !there {
			return walk
		}
		a.sold = true
		return []Intent{SellJunk(v.id)}
	}
	b := assignNPC(r, "banker", "")
	if b == nil {
		a.report.Ended, a.report.Reason = now, StopDone
		return a.standDown(r)
	}
	var gear string
	for _, it := range r.Inventory {
		if info := r.Items[strings.TrimSuffix(it, "!")]; info.GetSlot() != "" && !a.banked[it] {
			gear = it
			break
		}
	}
	if gear == "" {
		a.report.Ended, a.report.Reason = now, StopDone
		return a.standDown(r)
	}
	walk, there := a.reach(r, b)
	if !there {
		return walk
	}
	if a.banked == nil {
		a.banked = map[string]bool{}
	}
	a.banked[gear] = true
	return []Intent{BankDeposit(b.id, gear)}
}

// itemsGained is what is in the bags now that was not at the start, one entry
// for each item (a multiset difference).
func itemsGained(before, now []string) []string {
	had := map[string]int{}
	for _, it := range before {
		had[strings.TrimSuffix(it, "!")]++
	}
	var out []string
	for _, it := range now {
		id := strings.TrimSuffix(it, "!")
		if had[id] > 0 {
			had[id]--
			continue
		}
		out = append(out, id)
	}
	return out
}

// insidePoly says whether the point is inside the polygon (even-odd rule).
func insidePoly(p *pb.Pos, poly []*pb.Pos) bool {
	in := false
	x, y := p.GetX(), p.GetY()
	for i, j := 0, len(poly)-1; i < len(poly); j, i = i, i+1 {
		xi, yi, xj, yj := poly[i].GetX(), poly[i].GetY(), poly[j].GetX(), poly[j].GetY()
		if (yi > y) != (yj > y) && float64(x) < float64(xj-xi)*float64(y-yi)/float64(yj-yi)+float64(xi) {
			in = !in
		}
	}
	return in
}

// AssignTick is how often Run looks at the replica and sends what Next says.
const AssignTick = 100 * time.Millisecond

// Run drives the agent's character on the assignment until it ends or ctx is
// done, and returns the away report: Begin, then Tick every AssignTick, then
// Finish. now is the clock of the time limit (nil: the wall clock).
func (a *Assignment) Run(ctx context.Context, ag *Agent, now func() time.Time) AwayReport {
	if now == nil {
		now = time.Now
	}
	if a.Begin(ctx, ag, now()) {
		t := time.NewTicker(AssignTick)
		defer t.Stop()
	loop:
		for {
			select {
			case <-ctx.Done():
				a.End(now(), StopEnded)
				break loop
			case <-t.C:
				if a.Tick(ctx, ag, now()) {
					break loop
				}
			}
		}
	}
	return a.Finish(ctx, ag, now())
}

// Begin declares the character on an assignment, so that the server labels it
// (whois and the tell auto-reply say so) while its player is not connected, and
// marks where the tells it will report begin. False when the declaration could
// not be sent: the assignment is then over.
func (a *Assignment) Begin(ctx context.Context, ag *Agent, now time.Time) bool {
	r := ag.Replica()
	a.mu.Lock()
	a.start(r, now)
	a.chatSeen, a.declared = ag.Client().ChatCount(), now
	a.evSeen = ag.Client().Cursor()
	a.mu.Unlock()
	if _, err := ag.Do(ctx, "assignment", OnAssignment(true)); err != nil {
		a.End(now, failReason(err))
		return false
	}
	return true
}

// Tick looks at the replica once and sends what Next says, each intent answered
// before the next; it keeps the tells received and hands refusals to Denied.
// True when the assignment is over (call Finish).
func (a *Assignment) Tick(ctx context.Context, ag *Agent, now time.Time) bool {
	me := ag.Replica()
	a.mu.Lock()
	var chat []*pb.ChatMessage
	chat, a.chatSeen = ag.Client().ChatSince(a.chatSeen)
	for _, m := range chat {
		if m.GetChannel() == "tell" && m.GetFrom() != "" && !strings.EqualFold(m.GetFrom(), me.Name) {
			a.report.Tells = append(a.report.Tells, m)
		}
	}
	var evs []*pb.Event
	evs, a.evSeen = ag.Client().EventsFrom(a.evSeen)
	a.mu.Unlock()
	for _, e := range evs { // a swing the server refused, or its notice that the zone is full
		if d := e.GetDenied(); d != nil && d.GetActor() == me.Self {
			a.Denied(me, now, d.GetTarget(), "", d.GetReason())
		}
	}
	r := me
	held := r.Contract(a.Contract)
	ins := a.Next(r, now, ag.Client().Unattended())
	if a.Over() {
		for _, in := range ins {
			if _, err := ag.Do(ctx, "assignment", in); err != nil {
				break
			}
		}
		return true
	}
	a.mu.Lock()
	if r.Control == pb.Control_CONTROL_ON_ITS_OWN && now.Sub(a.declared) >= assignDeclareEvery { // a new space, a respawn: the declaration again
		a.declared = now
		ins = append([]Intent{OnAssignment(true)}, ins...)
	}
	a.mu.Unlock()
	for _, in := range ins {
		res, err := ag.Do(ctx, "assignment", in)
		if err != nil {
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return false // the tick's end came before the answer: the next tick tries again
			}
			reason := failReason(err)
			if ctx.Err() != nil {
				reason = StopEnded
			}
			a.End(now, reason)
			return true
		}
		if !res.GetAccepted() {
			var m pb.Intent
			in(&m)
			target, ability := intentTarget(&m, r)
			a.Denied(r, now, target, ability, res.GetReason())
			break
		}
	}
	if a.Goal == GoalErrand && held.GetReady() && ag.Replica().Contract(a.Contract) == nil {
		a.mu.Lock()
		a.report.Contracts++
		a.mu.Unlock()
	}
	return a.Over()
}

// Finish ends the assignment if it is not over yet, takes the declaration back
// and returns the away report.
func (a *Assignment) Finish(ctx context.Context, ag *Agent, now time.Time) AwayReport {
	a.End(now, StopEnded)
	dctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	if !ag.LoggedOut() {
		_, _ = ag.Do(dctx, "assignment", OnAssignment(false))
	}
	return a.Report()
}

func failReason(err error) string {
	if IsTakenOver(err) {
		return StopTakenOver
	}
	return StopLost
}

// intentTarget is the mob an intent was aimed at and the ability it used, for a
// refusal.
func intentTarget(m *pb.Intent, r *Replica) (target, ability string) {
	switch b := m.GetBody().(type) {
	case *pb.Intent_Target:
		return b.Target.GetTarget(), ""
	case *pb.Intent_Attack:
		return r.Target, ""
	case *pb.Intent_UseAbility:
		t := b.UseAbility.GetTarget()
		if t == "" {
			t = r.Target
		}
		return t, r.Slots[int(b.UseAbility.GetSlot())]
	}
	return "", ""
}
