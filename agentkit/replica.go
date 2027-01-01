// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package agentkit

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"sort"

	"google.golang.org/protobuf/proto"

	pb "github.com/ZehenForever/seq-tui/protocol/seqv1"
)

// Replica is what a client knows of the world: a snapshot, with every later event
// applied. It follows only what the protocol tells it. After a drop and a
// resume, a replica that equals a fresh snapshot is proof that no event that
// mattered was lost (Compare).
type Replica struct {
	Self string
	// Name is the character's display name (the snapshot's self entity), which
	// is its id unless it was made with another; "" before a snapshot.
	Name  string
	Space string
	// Map is the static geometry of the space (the zone_map message), nil
	// until it arrives, which is after the snapshot.
	Map        *pb.ZoneMap
	Tick       uint64
	GameTimeMs int64
	HP, MaxHP  int64
	// Dead: the character is dead and may release.
	Dead bool
	XP   int64
	// Progression: the class ("" if none), the level, and the total
	// XP the level began at and the next one takes (0 at the cap). A level
	// gained arrives as a reward event and then a fresh snapshot.
	Class string
	// Body is the character's own body; unspecified from a server that
	// predates it. A game master can change it while the character plays (entity_held).
	Body pb.BodyType
	// HairStyle and HairColour are the character's own hair: ids of the welcome's
	// lists, empty for the default look and from a server that predates hair.
	HairStyle, HairColour string
	// Face and SkinTone are the character's own face and skin tone: ids of the welcome's
	// faces and skin_tones, empty for the default look and from a server that predates them.
	Face, SkinTone string
	// Beard is the character's own beard: an id of the welcome's beards, empty for the
	// default (the beard its face brings) and from a server that predates beards.
	Beard        string
	Level        int64
	XPLevelStart int64
	XPNextLevel  int64
	AtCap        bool // at the level cap: no more XP
	Pos          *pb.Pos
	// HeadingDeg is the way the character is turned: whole degrees, 0
	// east, 90 north. The server computes it; an entity of Entities and an NPC
	// of NPCs carry theirs in HeadingDeg.
	HeadingDeg uint32
	// Held is the form of what the character holds in each hand, when the items
	// have one; nil when neither does. Entities carry theirs, and their
	// Appearance, on the EntityState.
	Held *pb.HeldForms
	// Gear is the look of what the character wears and holds; nil when
	// the server did not say. Entities carry theirs on the EntityState.
	Gear          *pb.VisibleGear
	Target        string
	AutoAttack    bool
	AutoRetaliate bool // the auto-retaliate setting
	// HideHeadgear: the character's show_headgear setting is off: its head
	// slot's look is left out of Gear and of how every viewer draws it.
	HideHeadgear bool
	// PublicRekindling: the character's public_rekindling setting, which the server tells
	// for every character; nil from a server that does not.
	PublicRekindling *bool
	// AFK: the character is flagged AFK: nobody has been deciding for it, or it said /afk. Mobs
	// do not start fights with it. Others' flags are on their EntityState.
	AFK bool
	// Crowd is how many other characters in view the server does not send (at most 24
	// are): the snapshot's count, kept current by the tick frames that carry one. 0: nobody is left out.
	Crowd int
	// Control is who drives the character as the server sees it: PERSON for a human session's.
	// ControlWords are the server's words for each labelled state (Welcome.control_words): ControlTag.
	Control      pb.Control
	ControlWords []*pb.ControlWords
	// Hidden: the character's game master flag hidden (hidden_changed). Others' flags are on
	// their EntityState, when the server tells them.
	Hidden   bool
	SpeedMmS int64
	MeleeMm  int64
	// Ground, SpeedPct and EffectiveSpeedMmS are where the character stood and
	// how fast it moved there when the last snapshot was taken: the kind
	// of ground ("open" where no area covers it, else an area kind), the percent
	// of normal speed (ground and snare together) and the speed in mm/s at it.
	// Moves do not refresh them; a fresh snapshot does.
	Ground            string
	SpeedPct          int64
	EffectiveSpeedMmS int64
	// InCombat and Attackers: the character is a party to an open
	// encounter, and the ids of the mobs in encounters with it. The snapshot
	// sets them and the combat_state events keep them. LastAttack is the last
	// attack_began the character was told, nil before any.
	InCombat   bool
	Attackers  []string
	LastAttack *pb.AttackBegan
	// Place is the named place the character stands in, "" for none, and Hints
	// are its objective hints. The snapshot sets them; place_changed and
	// objective_hints events keep them.
	Place string
	Hints []*pb.Hint
	// Sheet is the character sheet and Facts the server's comparison of each item
	// the character sees with what it wears, by item id. The snapshot sets
	// them; character_sheet and item_facts events keep them.
	Sheet *pb.CharacterSheet
	Facts map[string]*pb.ItemFact
	// ClassResources is each class's resource by class id, from the welcome's
	// class menu: "none", "mana" or "endurance". Client.Replica sets it;
	// it is shared, never written.
	ClassResources map[string]string
	BagSlots       int64
	Inventory      []string
	// The economy, from the snapshot (a fresh one follows every reward
	// that changes it) and the coin looted. Equipped has one entry for each gear
	// slot in the order of GearSlots ("" is empty); an item with a "!" after
	// it has been traded and is bound. NPCs in view, the catalogue of the
	// items it mentions, and the trade window if there is one.
	Crowns        int64
	Equipped      []string
	Bank          []string
	BindZone      string
	BindPos       *pb.Pos
	InventorySize int64
	// BankSize is the bank's slots, bought ones included, and BankTiers how many
	// tiers of extra slots were bought.
	BankSize, BankTiers int64
	NPCs                map[string]*pb.NpcInfo
	Items               map[string]*pb.ItemInfo
	Trade               *pb.TradeState
	// Contracts are the contracts the character holds, from the snapshot (a
	// fresh one follows every contract reward), and Dialogues the last thing each
	// NPC said to it, by NPC id. WorldEvents holds the last
	// announcement of each world event, by event id: the zone is told when one
	// starts, loses a mob to its goal, and ends.
	Contracts []*pb.ContractInfo
	// Companion is the character's house companion, nil until it has
	// begun the companion quest. The "companion" events keep it, and a fresh
	// snapshot follows each.
	Companion *pb.CompanionState
	// Quest is the quest chain the character is on, nil when it is on
	// none: from the snapshot, a fresh one follows every "quest" event.
	Quest *pb.QuestInfo
	// Quests are all the chains the character is on, the one it moved on in
	// last first (SelfState.quests); a quest delta keeps them with Quest.
	Quests []*pb.QuestInfo
	// Owed is the character's unpaid owed pay, from the snapshot: paid at
	// its next join.
	Owed      []*pb.OwedPay
	Dialogues map[string]*pb.Dialogue
	// Directions is the last list of directions each NPC gave, by NPC id.
	Directions map[string]*pb.DirectionsList
	// Rekindle is the character's Rekindling record, from the snapshot:
	// nil when its zone offers none or it has never met a gate. RekindlePreview
	// is its current preview (a rekindle event of kind "preview"), nil when it
	// has none: a confirm, a cancel or its lapse ends it.
	Rekindle        *pb.RekindleInfo
	RekindlePreview *pb.RekindleEvent
	// BoonPreview is the character's current boon preview (a rekindle
	// event of kind "boon_preview"), nil when it has none.
	BoonPreview *pb.RekindleEvent
	// EchoPreview is the character's current Echo preview (a
	// rekindle event of kind "echo_preview"), nil when it has none.
	EchoPreview *pb.RekindleEvent
	WorldEvents map[string]*pb.WorldEvent
	Entities    map[string]*pb.EntityState
	// Party holds the character's group as the last snapshot told it, by
	// entity id, with each member's mana and maximum; its hit points are
	// the entity's, in Entities, which events keep. The house companion is one.
	Party map[string]*pb.GroupMember
	// Targets are the targets of the group, by member (not the character
	// itself): from the snapshot, then the target events. AttackedBy is the
	// attacker of the last blow each entity in view took, by victim, from the
	// combat events. A mob's own target is the entity's (EntityState.Target:
	// from the snapshot, then the target events). The stance driver reads
	// both.
	Targets    map[string]string
	AttackedBy map[string]string
	Drops      map[string]*pb.LootDropState
	// Encounters are the open encounters seen, by id, with their owner.
	Encounters map[string]*pb.EncounterState
	// Hits counts the damage dealt to each entity, from the events alone.
	Damage map[string]int64
	// Round is the turn-based round the character last heard of, nil in a
	// real-time space or before the first round_started. It is built from the
	// round events alone, so a fresh snapshot does not carry it.
	Round *RoundState
	// Instance says what kind of instance the character is in: its
	// preset, party cap, time mode, difficulty and sleep limit. Nil in a world
	// zone. It comes with the snapshot.
	Instance *pb.InstanceInfo
	// Status is the character's own optional status: "away", "autopilot"
	// or empty. It is the player's word, kept by status messages and not by the
	// snapshot.
	Status string

	// The combat model, from the snapshot and then the events. Mana
	// is 0 for a character with none. Abilities are the ones it knows; Slots
	// maps a slot number (1 to 8, and EchoSlot for an Echo) to the ability in it; ReadyAtMs is when each
	// slot's ability is off cooldown, GCDUntilMs when the global cooldown ends.
	// Cast is a cast in progress, nil when none. Effects are the effects on the
	// character, by ability and kind.
	Mana, MaxMana int64
	GCDMs         int64
	GCDUntilMs    int64
	Abilities     map[string]*pb.AbilityInfo
	Slots         map[int]string
	ReadyAtMs     map[string]int64
	Cast          *pb.CastState
	// CastLandsInRound, in a turn-based instance, is the later round the cast in
	// progress lands in, as its cast_started said; 0 when it lands in the
	// round it began in, in real time, or when only a snapshot told of the cast.
	CastLandsInRound uint64
	Effects          []*pb.EffectState
}

// RoundState is a turn-based instance's round as the character was told: game
// time is paused while Open, until every participant has submitted a plan of
// their own or the deadline passes.
type RoundState struct {
	Number uint64
	// Open: the round_started was seen and its round_resolved was not.
	Open bool
	// DeadlineMs is the deadline as a date (milliseconds since the Unix epoch).
	DeadlineMs int64
	// Submitted are the characters that have a plan of their own, as the last
	// round event said.
	Submitted []string
	// Resolved is the number of the last round seen resolved (0: none), and
	// ResolvedBy what ended its wait ("all_submitted" or "deadline").
	Resolved   uint64
	ResolvedBy string
	// Participants is how many characters the round waits for (while it is
	// open) or played it (once resolved), as the last round event said.
	// In the gathering round, before the first plan, it can still rise.
	Participants int64
	// Plays is whose plan each character played in the last round resolved,
	// by character id: "own_plan", "stand_in" or "safe_default".
	Plays map[string]string
}

// HasSubmitted says whether the character is among the round's submitters.
func (s *RoundState) HasSubmitted(id string) bool { return slices.Contains(s.Submitted, id) }

// PlayedBy says whose plan the character played in the last round resolved:
// "own_plan", "stand_in" or "safe_default", or "" if it did not play it (or no
// round has resolved).
func (s *RoundState) PlayedBy(id string) string { return s.Plays[id] }

// NewReplica builds the replica a snapshot describes, before any event is
// applied. Clients get theirs from the Client; this is for tests and tools that
// hold a snapshot.
func NewReplica(s *pb.Snapshot) *Replica { return newReplica(s) }

func newReplica(s *pb.Snapshot) *Replica {
	self := s.GetSelf()
	r := &Replica{
		Self: self.GetEntity().GetId(), Name: self.GetEntity().GetName(), Space: s.GetSpace(), Tick: s.GetTick(), GameTimeMs: s.GetGameTimeMs(),
		HP: self.GetEntity().GetHp(), MaxHP: self.GetEntity().GetMaxHp(), Dead: self.GetEntity().GetDead(), XP: self.GetXp(),
		Class: self.GetClass(), Body: self.GetEntity().GetBodyType(), HairStyle: self.GetEntity().GetHairStyle(), HairColour: self.GetEntity().GetHairColour(), Face: self.GetEntity().GetFace(), SkinTone: self.GetEntity().GetSkinTone(), Beard: self.GetEntity().GetBeard(), Level: self.GetEntity().GetLevel(), XPLevelStart: self.GetXpLevelStart(), XPNextLevel: self.GetXpNextLevel(), AtCap: self.GetAtCap(),
		Pos: proto2pos(self.GetEntity().GetPos()), HeadingDeg: self.GetEntity().GetHeadingDeg(), Held: cloneHeld(self.GetEntity().GetHeld()), Gear: cloneGear(self.GetEntity().GetVisibleGear()), Target: self.GetTarget(), AutoAttack: self.GetAutoAttack(), AutoRetaliate: self.GetAutoRetaliate(), HideHeadgear: self.GetHideHeadgear(), PublicRekindling: optBool(self.PublicRekindling), AFK: self.GetEntity().GetAfk(), Crowd: int(self.GetCrowd()), Control: self.GetEntity().GetControl(), Hidden: self.GetEntity().GetHidden(),
		SpeedMmS: self.GetStats().GetSpeedMmS(), MeleeMm: self.GetStats().GetMeleeRangeMm(),
		Ground: self.GetGround(), SpeedPct: self.GetSpeedPct(), EffectiveSpeedMmS: self.GetEffectiveSpeedMmS(),
		InCombat: self.GetInCombat(), Attackers: slices.Clone(self.GetAttackers()),
		Place:     self.GetPlace(),
		Party:     map[string]*pb.GroupMember{},
		Inventory: append([]string(nil), self.GetInventory()...),
		Crowns:    self.GetCrowns(), Equipped: append([]string(nil), self.GetEquipped()...), Bank: append([]string(nil), self.GetBank()...),
		BindZone: self.GetBindZone(), InventorySize: self.GetInventorySize(), BankSize: self.GetBankSize(), BankTiers: self.GetBankTiers(),
		NPCs: map[string]*pb.NpcInfo{}, Items: map[string]*pb.ItemInfo{},
		Dialogues: map[string]*pb.Dialogue{}, Directions: map[string]*pb.DirectionsList{}, WorldEvents: map[string]*pb.WorldEvent{}, Targets: map[string]string{}, AttackedBy: map[string]string{},
		Entities:   map[string]*pb.EntityState{},
		Drops:      map[string]*pb.LootDropState{},
		Encounters: map[string]*pb.EncounterState{},
		Damage:     map[string]int64{},
		Mana:       self.GetMana(), MaxMana: self.GetMaxMana(), GCDMs: self.GetGcdMs(), GCDUntilMs: self.GetGcdUntilMs(),
		Abilities: map[string]*pb.AbilityInfo{}, Slots: map[int]string{}, ReadyAtMs: map[string]int64{},
	}
	for _, a := range self.GetAbilities() {
		r.Abilities[a.GetId()] = a
	}
	for _, sl := range self.GetSlots() {
		r.Slots[int(sl.GetSlot())] = sl.GetAbility()
		r.ReadyAtMs[sl.GetAbility()] = sl.GetReadyAtMs()
	}
	if c := self.GetCast(); c != nil {
		r.Cast = proto.Clone(c).(*pb.CastState)
		r.CastLandsInRound = c.GetLandsInRound() // the snapshot says it too
	}
	if p := self.GetBindPos(); p != nil {
		r.BindPos = proto2pos(p)
	}
	for _, n := range s.GetNpcs() {
		r.NPCs[n.GetId()] = proto.Clone(n).(*pb.NpcInfo)
	}
	for _, it := range s.GetItems() {
		r.Items[it.GetId()] = proto.Clone(it).(*pb.ItemInfo)
	}
	if t := s.GetTrade(); t != nil {
		r.Trade = proto.Clone(t).(*pb.TradeState)
	}
	for _, c := range self.GetContracts() {
		r.Contracts = append(r.Contracts, proto.Clone(c).(*pb.ContractInfo))
	}
	if c := self.GetCompanion(); c != nil {
		r.Companion = proto.Clone(c).(*pb.CompanionState)
	}
	if q := self.GetQuest(); q != nil {
		r.Quest = proto.Clone(q).(*pb.QuestInfo)
	}
	r.Quests = cloneQuests(self.GetQuests())
	for _, o := range self.GetOwed() {
		r.Owed = append(r.Owed, proto.Clone(o).(*pb.OwedPay))
	}
	if k := self.GetRekindle(); k != nil {
		r.Rekindle = proto.Clone(k).(*pb.RekindleInfo)
	}
	r.Hints = cloneHints(self.GetHints())
	r.Sheet, r.Facts, r.BagSlots = cloneSheet(self.GetSheet()), factsMap(self.GetFacts()), self.GetBagSlots()
	for _, e := range self.GetEffects() {
		r.Effects = append(r.Effects, proto.Clone(e).(*pb.EffectState))
	}
	if i := s.GetInstance(); i != nil {
		r.Instance = proto.Clone(i).(*pb.InstanceInfo)
	}
	for _, e := range s.GetEntities() {
		r.Entities[e.GetId()] = cloneEntity(e)
	}
	for _, g := range s.GetGroup() {
		r.Entities[g.GetEntity().GetId()] = cloneEntity(g.GetEntity())
		r.Targets[g.GetEntity().GetId()] = g.GetTarget()
		r.Party[g.GetEntity().GetId()] = proto.Clone(g).(*pb.GroupMember)
	}
	for _, d := range s.GetDrops() {
		r.Drops[d.GetId()] = d
	}
	for _, e := range s.GetEncounters() {
		r.Encounters[e.GetId()] = e
	}
	return r
}

func cloneSheet(s *pb.CharacterSheet) *pb.CharacterSheet {
	if s == nil {
		return nil
	}
	return proto.Clone(s).(*pb.CharacterSheet)
}

func factsMap(fs []*pb.ItemFact) map[string]*pb.ItemFact {
	out := make(map[string]*pb.ItemFact, len(fs))
	for _, f := range fs {
		out[f.GetItem()] = proto.Clone(f).(*pb.ItemFact)
	}
	return out
}

func cloneHints(hs []*pb.Hint) []*pb.Hint {
	var out []*pb.Hint
	for _, h := range hs {
		out = append(out, proto.Clone(h).(*pb.Hint))
	}
	return out
}

func proto2pos(p *pb.Pos) *pb.Pos { return &pb.Pos{X: p.GetX(), Y: p.GetY(), Z: p.GetZ()} }

func cloneEntity(e *pb.EntityState) *pb.EntityState { return proto.Clone(e).(*pb.EntityState) }

// Clone copies the replica.
func (r *Replica) Clone() *Replica {
	c := *r
	c.Pos = proto2pos(r.Pos)
	c.Held = cloneHeld(r.Held)
	c.Gear = cloneGear(r.Gear)
	c.Inventory = slices.Clone(r.Inventory)
	c.Equipped, c.Bank = slices.Clone(r.Equipped), slices.Clone(r.Bank)
	c.Attackers = slices.Clone(r.Attackers)
	c.Hints = cloneHints(r.Hints)
	c.Sheet = cloneSheet(r.Sheet)
	c.Facts = maps.Clone(r.Facts)
	if r.BindPos != nil {
		c.BindPos = proto2pos(r.BindPos)
	}
	c.NPCs, c.Items = maps.Clone(r.NPCs), maps.Clone(r.Items)
	c.Dialogues, c.WorldEvents = maps.Clone(r.Dialogues), maps.Clone(r.WorldEvents)
	c.Directions = maps.Clone(r.Directions)
	if r.Rekindle != nil {
		c.Rekindle = proto.Clone(r.Rekindle).(*pb.RekindleInfo)
	}
	if r.BoonPreview != nil {
		c.BoonPreview = proto.Clone(r.BoonPreview).(*pb.RekindleEvent)
	}
	if r.EchoPreview != nil {
		c.EchoPreview = proto.Clone(r.EchoPreview).(*pb.RekindleEvent)
	}
	if r.RekindlePreview != nil {
		c.RekindlePreview = proto.Clone(r.RekindlePreview).(*pb.RekindleEvent)
	}
	c.Contracts = nil
	for _, k := range r.Contracts {
		c.Contracts = append(c.Contracts, proto.Clone(k).(*pb.ContractInfo))
	}
	if r.Trade != nil {
		c.Trade = proto.Clone(r.Trade).(*pb.TradeState)
	}
	if r.Companion != nil {
		c.Companion = proto.Clone(r.Companion).(*pb.CompanionState)
	}
	if r.Quest != nil {
		c.Quest = proto.Clone(r.Quest).(*pb.QuestInfo)
	}
	c.Quests = cloneQuests(r.Quests)
	c.Owed = nil
	for _, o := range r.Owed {
		c.Owed = append(c.Owed, proto.Clone(o).(*pb.OwedPay))
	}
	c.Party = map[string]*pb.GroupMember{}
	for k, v := range r.Party {
		c.Party[k] = proto.Clone(v).(*pb.GroupMember)
	}
	c.Entities = map[string]*pb.EntityState{}
	for k, v := range r.Entities {
		c.Entities[k] = cloneEntity(v)
	}
	if r.Round != nil {
		rd := *r.Round
		rd.Submitted = slices.Clone(rd.Submitted)
		rd.Plays = maps.Clone(rd.Plays)
		c.Round = &rd
	}
	if r.Instance != nil {
		c.Instance = proto.Clone(r.Instance).(*pb.InstanceInfo)
	}
	c.Status = r.Status
	c.Abilities, c.Slots, c.ReadyAtMs = maps.Clone(r.Abilities), maps.Clone(r.Slots), maps.Clone(r.ReadyAtMs)
	if r.Cast != nil {
		c.Cast = proto.Clone(r.Cast).(*pb.CastState)
	}
	c.Effects = nil
	for _, e := range r.Effects {
		c.Effects = append(c.Effects, proto.Clone(e).(*pb.EffectState))
	}
	c.Targets, c.AttackedBy = maps.Clone(r.Targets), maps.Clone(r.AttackedBy)
	c.Drops, c.Encounters, c.Damage = map[string]*pb.LootDropState{}, map[string]*pb.EncounterState{}, map[string]int64{}
	for k, v := range r.Drops {
		c.Drops[k] = v
	}
	for k, v := range r.Encounters {
		c.Encounters[k] = v
	}
	for k, v := range r.Damage {
		c.Damage[k] = v
	}
	return &c
}

// Apply folds one event into the view.
func (r *Replica) Apply(e *pb.Event) {
	r.GameTimeMs = max(r.GameTimeMs, e.GetGameTimeMs())
	switch b := e.GetBody().(type) {
	case *pb.Event_SpaceChanged:
		// The snapshot of the new space follows and replaces this view; until
		// then the old view is no longer where the character is.
		r.Space, r.Map, r.Round, r.Instance = b.SpaceChanged.GetSpace(), nil, nil, nil
	case *pb.Event_RoundStarted:
		o := b.RoundStarted
		var done uint64
		var why string
		var plays map[string]string
		if r.Round != nil {
			done, why, plays = r.Round.Resolved, r.Round.ResolvedBy, r.Round.Plays
		}
		r.Round = &RoundState{Number: o.GetRound(), Open: true, DeadlineMs: o.GetDeadlineMs(), Submitted: slices.Clone(o.GetSubmitted()),
			Resolved: done, ResolvedBy: why, Participants: o.GetParticipants(), Plays: plays}
	case *pb.Event_RoundResolved:
		o := b.RoundResolved
		if r.Round == nil {
			r.Round = &RoundState{}
		}
		r.Round.Number, r.Round.Open, r.Round.DeadlineMs = o.GetRound(), false, o.GetDeadlineMs()
		r.Round.Submitted = slices.Clone(o.GetSubmitted())
		r.Round.Resolved, r.Round.ResolvedBy = o.GetRound(), o.GetReason()
		r.Round.Participants = o.GetParticipants()
		r.Round.Plays = map[string]string{}
		for _, p := range o.GetPlays() {
			r.Round.Plays[p.GetCharacter()] = p.GetSource()
		}
	case *pb.Event_EntityAppeared:
		if id := b.EntityAppeared.GetEntity().GetId(); id != r.Self {
			r.Entities[id] = cloneEntity(b.EntityAppeared.GetEntity())
		}
	case *pb.Event_EntityMoved:
		m := b.EntityMoved
		if m.GetId() == r.Self {
			r.Pos = proto2pos(m.GetPos())
			if m.HeadingDeg != nil {
				r.HeadingDeg = m.GetHeadingDeg()
			}
		} else if en := r.Entities[m.GetId()]; en != nil {
			en.Pos = proto2pos(m.GetPos())
			if m.HeadingDeg != nil {
				en.HeadingDeg = m.GetHeadingDeg()
			}
		}
	case *pb.Event_AfkChanged:
		o := b.AfkChanged
		if o.GetActor() == r.Self {
			r.AFK = o.GetOn()
		} else if en := r.Entities[o.GetActor()]; en != nil {
			en.Afk = o.GetOn()
		}
	case *pb.Event_ControlChanged:
		o := b.ControlChanged
		if o.GetActor() == r.Self {
			r.Control = o.GetControl()
		} else if en := r.Entities[o.GetActor()]; en != nil {
			en.Control = o.GetControl()
		}
	case *pb.Event_HiddenChanged:
		o := b.HiddenChanged
		if o.GetActor() == r.Self {
			r.Hidden = o.GetOn()
		} else if en := r.Entities[o.GetActor()]; en != nil {
			en.Hidden = o.GetOn()
		}
	case *pb.Event_EntityTurned:
		t := b.EntityTurned
		if t.GetId() == r.Self {
			r.HeadingDeg = t.GetHeadingDeg()
		} else if en := r.Entities[t.GetId()]; en != nil {
			en.HeadingDeg = t.GetHeadingDeg()
		}
	case *pb.Event_EntityHeld:
		h := b.EntityHeld
		if h.GetId() == r.Self {
			r.Held = emptyHeldNil(h.GetHeld())
			r.Gear = cloneGear(h.GetVisibleGear())
			if h.GetBodyType() != pb.BodyType_BODY_TYPE_UNSPECIFIED {
				r.Body = h.GetBodyType()
			}
			if h.GetHairChanged() {
				r.HairStyle, r.HairColour = h.GetHairStyle(), h.GetHairColour()
			}
			if h.GetFaceChanged() {
				r.Face, r.SkinTone, r.Beard = h.GetFace(), h.GetSkinTone(), h.GetBeard()
			}
		} else if en := r.Entities[h.GetId()]; en != nil {
			en.Held = emptyHeldNil(h.GetHeld())
			en.VisibleGear = cloneGear(h.GetVisibleGear())
			if h.GetBodyType() != pb.BodyType_BODY_TYPE_UNSPECIFIED {
				en.BodyType = h.GetBodyType()
			}
			if h.GetHairChanged() {
				en.HairStyle, en.HairColour = h.GetHairStyle(), h.GetHairColour()
			}
			if h.GetFaceChanged() {
				en.Face, en.SkinTone, en.Beard = h.GetFace(), h.GetSkinTone(), h.GetBeard()
			}
		}
	case *pb.Event_EntityLeft:
		delete(r.Entities, b.EntityLeft.GetId())
		// A group member is told as gone when it logs out or leaves the space,
		// and the snapshot's group is the members in this space: so it is no
		// longer shown as present. (The social party, Client.Party, still lists
		// a member who is offline, as the party rules keep it.)
		delete(r.Party, b.EntityLeft.GetId())
		delete(r.Targets, b.EntityLeft.GetId())
	case *pb.Event_NpcAppeared:
		// An NPC came into view, described as a snapshot would, with its items.
		r.NPCs[b.NpcAppeared.GetNpc().GetId()] = proto.Clone(b.NpcAppeared.GetNpc()).(*pb.NpcInfo)
		for _, it := range b.NpcAppeared.GetItems() {
			r.Items[it.GetId()] = proto.Clone(it).(*pb.ItemInfo)
		}
	case *pb.Event_NpcMoved:
		if n := r.NPCs[b.NpcMoved.GetId()]; n != nil { // a guard walking its patrol
			n.Pos = proto.Clone(b.NpcMoved.GetPos()).(*pb.Pos)
			if b.NpcMoved.HeadingDeg != nil {
				n.HeadingDeg = b.NpcMoved.GetHeadingDeg()
			}
		}
	case *pb.Event_NpcLeft:
		delete(r.NPCs, b.NpcLeft.GetId())
	case *pb.Event_CombatState:
		if o := b.CombatState; o.GetActor() == r.Self {
			r.InCombat, r.Attackers = o.GetInCombat(), slices.Clone(o.GetAttackers())
		}
	case *pb.Event_AttackBegan:
		if o := b.AttackBegan; o.GetActor() == r.Self {
			r.LastAttack = o
		}
	case *pb.Event_PlaceChanged:
		if o := b.PlaceChanged; o.GetActor() == r.Self {
			r.Place = o.GetPlace()
		}
	case *pb.Event_ObjectiveHints:
		if o := b.ObjectiveHints; o.GetActor() == r.Self {
			r.Hints = cloneHints(o.GetHints())
		}
	case *pb.Event_CharacterSheet:
		if o := b.CharacterSheet; o.GetActor() == r.Self {
			r.Sheet = cloneSheet(o.GetSheet())
		}
	case *pb.Event_ItemFacts:
		if o := b.ItemFacts; o.GetActor() == r.Self {
			r.Facts = factsMap(o.GetFacts())
		}
	case *pb.Event_Combat:
		r.combat(b.Combat)
	case *pb.Event_EncounterOpened:
		o := b.EncounterOpened
		r.Encounters[o.GetId()] = &pb.EncounterState{Id: o.GetId(), Mob: o.GetMob(), Owner: o.GetOwner()}
	case *pb.Event_EncounterClosed:
		delete(r.Encounters, b.EncounterClosed.GetId())
	case *pb.Event_Reward:
		w := b.Reward
		if w.GetItemInfo() != nil {
			r.Items[w.GetItemInfo().GetId()] = proto.Clone(w.GetItemInfo()).(*pb.ItemInfo) // what the item is, told with it
		}
		if w.GetRecipient() == r.Self {
			switch w.GetKind() {
			case "xp":
				r.XP += w.GetAmount()
			case "loot":
				r.Inventory = append(r.Inventory, w.GetItem())
			case "crowns":
				r.Crowns += w.GetAmount()
			}
		}
	case *pb.Event_Dialogue:
		if d := b.Dialogue; d.GetActor() == r.Self {
			r.Dialogues[d.GetNpc()] = d
		}
	case *pb.Event_Directions:
		if d := b.Directions; d.GetActor() == r.Self {
			r.Directions[d.GetNpc()] = d
		}
	case *pb.Event_Rekindle:
		if k := b.Rekindle; k.GetActor() == r.Self {
			switch k.GetKind() {
			case "preview":
				r.RekindlePreview = k
			case "confirm", "cancel", "expired":
				r.RekindlePreview = nil
				if k.GetKind() == "confirm" {
					r.BoonPreview, r.EchoPreview = nil, nil
				}
			case "boon_preview":
				r.BoonPreview = k
			case "ember_spent", "boon_cancel", "boon_expired":
				r.BoonPreview = nil
			case "echo_preview":
				r.EchoPreview = k
			case "echo_cancel", "echo_expired":
				r.EchoPreview = nil
			case "echo_chosen": // the record is replaced, never edited
				r.EchoPreview = nil
				info := &pb.RekindleInfo{}
				if r.Rekindle != nil {
					info = proto.Clone(r.Rekindle).(*pb.RekindleInfo)
				}
				name := k.GetEchoAbility()
				for _, o := range info.GetEchoOffer() {
					if o.GetClassId() == k.GetEchoClass() && o.GetAbilityId() == k.GetEchoAbility() {
						name = o.GetName()
					}
				}
				info.Echo = &pb.EchoInfo{ClassId: k.GetEchoClass(), AbilityId: k.GetEchoAbility(), Name: name, Slot: k.GetEchoSlot(), Active: true}
				info.EchoOffer = nil
				r.Rekindle = info
			case "public_rekindling": // the record is replaced, never edited
				info := &pb.RekindleInfo{}
				if r.Rekindle != nil {
					info = proto.Clone(r.Rekindle).(*pb.RekindleInfo)
				}
				info.Private = !k.GetPublicRekindling()
				r.Rekindle = info
				r.PublicRekindling = proto.Bool(k.GetPublicRekindling())
			}
		}
	case *pb.Event_WorldEvent:
		r.WorldEvents[b.WorldEvent.GetEvent()] = b.WorldEvent
	case *pb.Event_TargetChanged:
		if b.TargetChanged.GetActor() == r.Self {
			r.Target = b.TargetChanged.GetTarget()
		} else {
			r.Targets[b.TargetChanged.GetActor()] = b.TargetChanged.GetTarget()
			if en := r.Entities[b.TargetChanged.GetActor()]; en != nil {
				en.Target = b.TargetChanged.GetTarget() // a mob's pick
			}
		}
	case *pb.Event_TargetCleared:
		if b.TargetCleared.GetActor() == r.Self {
			r.Target = ""
		} else {
			delete(r.Targets, b.TargetCleared.GetActor())
			if en := r.Entities[b.TargetCleared.GetActor()]; en != nil {
				en.Target = ""
			}
		}
	case *pb.Event_AutoRetaliateChanged:
		if b.AutoRetaliateChanged.GetActor() == r.Self {
			r.AutoRetaliate = b.AutoRetaliateChanged.GetOn()
		}
	case *pb.Event_ShowHeadgearChanged:
		if b.ShowHeadgearChanged.GetActor() == r.Self {
			r.HideHeadgear = !b.ShowHeadgearChanged.GetOn()
		}
	case *pb.Event_AutoAttackChanged:
		if b.AutoAttackChanged.GetActor() == r.Self {
			r.AutoAttack = b.AutoAttackChanged.GetOn()
		}
	case *pb.Event_LootDropped:
		d := b.LootDropped
		if d.GetItemInfo() != nil {
			r.Items[d.GetItemInfo().GetId()] = proto.Clone(d.GetItemInfo()).(*pb.ItemInfo)
		}
		r.Drops[d.GetDrop()] = &pb.LootDropState{Id: d.GetDrop(), Item: d.GetItem(), Pos: d.GetPos(), Crowns: d.GetCrowns(), CanLoot: d.GetCanLoot()}
	case *pb.Event_EncounterLeft:
		// Left an encounter that stays open (Evade): it is no longer the
		// character's, unless a member of its group is still in it, which the
		// next snapshot says.
		if o := b.EncounterLeft; o.GetActor() == r.Self {
			delete(r.Encounters, o.GetId())
		}
	case *pb.Event_LootGone:
		delete(r.Drops, b.LootGone.GetDrop())
	case *pb.Event_Respawned:
		w := b.Respawned
		if w.GetActor() == r.Self {
			r.Mana = r.MaxMana // a respawn restores the mana as well as the hit points
			r.Pos, r.HP, r.Dead = proto2pos(w.GetPos()), w.GetHp(), false
			r.Target, r.AutoAttack = "", false
		} else if en := r.Entities[w.GetActor()]; en != nil {
			en.Pos, en.Hp, en.Dead = proto2pos(w.GetPos()), w.GetHp(), false
		}
	case *pb.Event_Traveled:
		w := b.Traveled
		if w.GetActor() == r.Self {
			r.Pos = proto2pos(w.GetPos())
			r.Target, r.AutoAttack = "", false
		} else if en := r.Entities[w.GetActor()]; en != nil {
			en.Pos = proto2pos(w.GetPos())
		}
	case *pb.Event_ResourceChanged:
		if o := b.ResourceChanged; o.GetActor() == r.Self && o.GetResource() == "mana" {
			r.Mana += o.GetDelta()
		}
	case *pb.Event_Companion:
		r.applyCompanion(b.Companion)
	case *pb.Event_InstanceSlots:
		if r.Instance != nil && b.InstanceSlots.GetActor() == r.Self {
			r.Instance.Holders = nil
			for _, h := range b.InstanceSlots.GetHolders() {
				r.Instance.Holders = append(r.Instance.Holders, proto.Clone(h).(*pb.SlotHolder))
			}
		}
	case *pb.Event_SlotSet:
		if o := b.SlotSet; o.GetActor() == r.Self {
			if o.GetAbility() == "" {
				delete(r.Slots, int(o.GetSlot()))
			} else {
				r.Slots[int(o.GetSlot())] = o.GetAbility()
				if _, ok := r.ReadyAtMs[o.GetAbility()]; !ok {
					r.ReadyAtMs[o.GetAbility()] = 0
				}
			}
		}
	case *pb.Event_CastStarted:
		if o := b.CastStarted; o.GetActor() == r.Self {
			r.GCDUntilMs = e.GetGameTimeMs() + r.GCDMs
			r.Cast = &pb.CastState{Ability: o.GetAbility(), Target: o.GetTarget(), Slot: uint32(r.slotOf(o.GetAbility())), EndsAtMs: e.GetGameTimeMs() + o.GetCastMs()}
			r.CastLandsInRound = o.GetLandsInRound()
		}
	case *pb.Event_CastCancelled:
		if b.CastCancelled.GetActor() == r.Self {
			r.Cast, r.CastLandsInRound = nil, 0
		}
	case *pb.Event_CastInterrupted:
		if b.CastInterrupted.GetActor() == r.Self {
			r.Cast, r.CastLandsInRound = nil, 0
		}
	case *pb.Event_AbilityUsed:
		if o := b.AbilityUsed; o.GetActor() == r.Self {
			if o.GetReason() == ToggledOff {
				break // Turning it off is free and sets no cooldown, global or its own
			}
			if r.Cast == nil {
				r.GCDUntilMs = e.GetGameTimeMs() + r.GCDMs // an instant ability starts it when it is used
			}
			r.Cast, r.CastLandsInRound = nil, 0
			if a := r.Abilities[o.GetAbility()]; a != nil && a.GetCooldownMs() > 0 && !Stealthy(a) {
				r.ReadyAtMs[o.GetAbility()] = e.GetGameTimeMs() + a.GetCooldownMs()
			}
		}
	case *pb.Event_EffectApplied:
		// Everything in view carries its effects, not only the character.
		o := b.EffectApplied
		ef := &pb.EffectState{Ability: o.GetAbility(), Source: o.GetSource(), Kind: o.GetKind(), Stat: o.GetStat(), Tags: slices.Clone(o.GetTags())}
		if o.GetTarget() == r.Self {
			r.Effects = dropEffectFrom(r.Effects, o.GetAbility(), o.GetKind(), o.GetStat(), o.GetSource())
			r.Effects = append(r.Effects, ef)
		} else if en := r.Entities[o.GetTarget()]; en != nil {
			en.Effects = dropEffectFrom(en.Effects, o.GetAbility(), o.GetKind(), o.GetStat(), o.GetSource())
			en.Effects = append(en.Effects, ef)
		}
	case *pb.Event_EffectExpired:
		if b.EffectExpired.GetReason() == "resisted" { // nothing was applied, so nothing ends
			return
		}
		if o := b.EffectExpired; o.GetTarget() == r.Self {
			r.Effects = dropEffectFrom(r.Effects, o.GetAbility(), o.GetKind(), o.GetStat(), o.GetSource())
			if a := r.Abilities[o.GetAbility()]; a != nil && o.GetKind() == "stealth" && o.GetSource() == r.Self && a.GetCooldownMs() > 0 {
				r.ReadyAtMs[o.GetAbility()] = e.GetGameTimeMs() + a.GetCooldownMs() // Its cooldown starts as its stealth ends
			}
		} else if en := r.Entities[o.GetTarget()]; en != nil {
			en.Effects = dropEffectFrom(en.Effects, o.GetAbility(), o.GetKind(), o.GetStat(), o.GetSource())
		}
	case *pb.Event_MobReset:
		if en := r.Entities[b.MobReset.GetId()]; en != nil {
			en.Hp, en.Dead = b.MobReset.GetHp(), false
		}
	}
}

func (r *Replica) combat(c *pb.Combat) {
	hp := func(id string, f func(hp, max int64) (int64, bool)) {
		if id == r.Self {
			r.HP, _ = f(r.HP, r.MaxHP)
		} else if en := r.Entities[id]; en != nil {
			en.Hp, _ = f(en.Hp, en.MaxHp)
		}
	}
	if k := c.GetKind(); k == pb.CombatKind_COMBAT_KIND_HIT || k == pb.CombatKind_COMBAT_KIND_MISS {
		r.AttackedBy[c.GetTarget()] = c.GetAttacker()
	}
	switch c.GetKind() {
	case pb.CombatKind_COMBAT_KIND_HIT:
		r.Damage[c.GetTarget()] += c.GetAmount()
		hp(c.GetTarget(), func(h, _ int64) (int64, bool) { return max(h-c.GetAmount(), 0), true })
	case pb.CombatKind_COMBAT_KIND_DEATH:
		hp(c.GetTarget(), func(int64, int64) (int64, bool) { return 0, true })
		if c.GetTarget() == r.Self {
			r.Dead = true
		}
		if en := r.Entities[c.GetTarget()]; en != nil {
			en.Dead = true
		}
		// Nothing is inferred from the death: the server says when a target is
		// cleared (target_cleared, then auto_attack_changed off).
	case pb.CombatKind_COMBAT_KIND_HEAL:
		// The amount is what was restored, so nothing is clamped to a maximum
		// that a buff may have raised since the snapshot. That maximum is at
		// least the health it now has: no event tells another's maximum, and a
		// heal never shows more health than that.
		hp(c.GetTarget(), func(h, m int64) (int64, bool) { return h + c.GetAmount(), true })
		if en := r.Entities[c.GetTarget()]; en != nil && c.GetTarget() != r.Self {
			en.MaxHp = max(en.MaxHp, en.Hp)
		}
	}
}

// EchoSlot is the slot of a Rekindled character's Echo: one
// past the class's eight, on a world whose Echo is on.
const EchoSlot = 9

// slotOf is the slot an ability is in (0: none), the Echo's included.
func (r *Replica) slotOf(ability string) int {
	for s := 1; s <= EchoSlot; s++ {
		if r.Slots[s] == ability {
			return s
		}
	}
	return 0
}

// dropEffectFrom removes the effect of that ability, kind, stat and source from
// a list of effects.
// ToggledOff is an ability_used event's reason when the use turned the
// ability off.
const ToggledOff = "toggled_off"

// Stealthy says whether the ability's effects include stealth: used
// again while its stealth is on, it ends it, and its cooldown starts when
// its stealth ends, however that is, not when it is used.
func Stealthy(a *pb.AbilityInfo) bool {
	for _, e := range a.GetEffects() {
		if e.GetKind() == "stealth" {
			return true
		}
	}
	return false
}

// On says whether the character's own toggle or stealth of the
// ability is on it, so that using it again turns it off.
func (r *Replica) On(ability string) bool {
	a := r.Abilities[ability]
	if a == nil || !a.GetToggle() {
		return false
	}
	for _, ef := range r.Effects {
		if ef.GetAbility() == ability && ef.GetSource() == r.Self && (!Stealthy(a) || ef.GetKind() == "stealth") {
			return true
		}
	}
	return false
}

func dropEffectFrom(list []*pb.EffectState, ability, kind, stat, source string) []*pb.EffectState {
	return slices.DeleteFunc(list, func(e *pb.EffectState) bool {
		return e.GetAbility() == ability && e.GetKind() == kind && e.GetStat() == stat && e.GetSource() == source
	})
}

// EffectsOn lists the effects on an entity in view, or on the character itself:
// what the snapshot and the effect events told.
func (r *Replica) EffectsOn(id string) []*pb.EffectState {
	if id == r.Self {
		return r.Effects
	}
	if en := r.Entities[id]; en != nil {
		return en.GetEffects()
	}
	return nil
}

// HasTag says whether any effect on the entity carries the tag (poison,
// disease or curse).
func (r *Replica) HasTag(id, tag string) bool {
	for _, e := range r.EffectsOn(id) {
		if slices.Contains(e.GetTags(), tag) {
			return true
		}
	}
	return false
}

// applyCompanion folds a companion event into the character's companion state.
func (r *Replica) applyCompanion(o *pb.CompanionEvent) {
	if o.GetOwner() != r.Self {
		return
	}
	if r.Companion == nil {
		r.Companion = &pb.CompanionState{}
	}
	c := r.Companion
	switch o.GetReason() {
	case "summoned", "back":
		c.Summoned, c.Present, c.Id = true, true, o.GetCompanion()
		if o.GetText() != "" {
			c.Role = o.GetText()
		}
	case "dismissed":
		c.Summoned, c.Present, c.Id, c.Order = false, false, "", ""
	case "away":
		c.Present, c.Id, c.Order = false, "", ""
	case "stance":
		c.Stance, c.Order = o.GetText(), ""
	case "role", "level":
		c.Role = o.GetText()
	case "order":
		switch o.GetText() {
		case "clear":
			c.Order = ""
		case "attack", "move", "stop":
			c.Order = o.GetText()
		}
	case "unlocked":
		c.Unlocked = true
	}
}

// Dist is the distance in millimetres from the character to a point.
func (r *Replica) Dist(p *pb.Pos) int64 { return Dist(r.Pos, p) }

// Destination is the character's destination and its waypoint, from the
// hints: nil, nil when there is none. The waypoint is the destination itself,
// or the door toward it when it lies in another zone (the hint's zone is then
// that zone's name).
func (r *Replica) Destination() (dest, way *pb.Hint) {
	for _, h := range r.Hints {
		switch h.GetKind() {
		case "destination":
			dest = h
		case "destination_waypoint":
			way = h
		}
	}
	return dest, way
}

// Dist is the distance in millimetres between two points.
func Dist(a, b *pb.Pos) int64 {
	dx, dy := float64(a.GetX()-b.GetX()), float64(a.GetY()-b.GetY())
	return int64(math.Round(math.Hypot(dx, dy)))
}

// Nearest returns the live mob nearest to the point, or nil.
func (r *Replica) Nearest(kind pb.EntityKind, to *pb.Pos) *pb.EntityState {
	var best *pb.EntityState
	for _, id := range r.ids() {
		e := r.Entities[id]
		if e.GetKind() != kind || e.GetDead() {
			continue
		}
		if best == nil || Dist(e.GetPos(), to) < Dist(best.GetPos(), to) {
			best = e
		}
	}
	return best
}

func (r *Replica) ids() []string {
	ids := make([]string, 0, len(r.Entities))
	for id := range r.Entities {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// Compare lists how the replica differs from a fresh snapshot of the same
// character: self (xp, inventory, target, auto-attack, position, hit points),
// the entities in view by id and whether each is dead, and the drops. An empty
// list means that nothing the snapshot shows was lost on the way.
func (r *Replica) Compare(s *pb.Snapshot) []string {
	fresh := newReplica(s)
	var diffs []string
	add := func(format string, args ...any) { diffs = append(diffs, fmt.Sprintf(format, args...)) }
	if r.XP != fresh.XP {
		add("xp %d, snapshot %d", r.XP, fresh.XP)
	}
	if r.Level != fresh.Level || r.Class != fresh.Class {
		add("level %d %q, snapshot %d %q", r.Level, r.Class, fresh.Level, fresh.Class)
	}
	a, b := slices.Clone(r.Inventory), slices.Clone(fresh.Inventory)
	sort.Strings(a)
	sort.Strings(b)
	if !slices.Equal(a, b) {
		add("inventory %v, snapshot %v", a, b)
	}
	if r.Crowns != fresh.Crowns {
		add("crowns %d, snapshot %d", r.Crowns, fresh.Crowns)
	}
	if !slices.Equal(r.Equipped, fresh.Equipped) {
		add("worn %v, snapshot %v", r.Equipped, fresh.Equipped)
	}
	if !slices.Equal(r.Bank, fresh.Bank) {
		add("bank %v, snapshot %v", r.Bank, fresh.Bank)
	}
	if a, b := contractKeys(r.Contracts), contractKeys(fresh.Contracts); !slices.Equal(a, b) {
		add("contracts %v, snapshot %v", a, b)
	}
	if a, b := companionKey(r.Companion), companionKey(fresh.Companion); a != b {
		add("companion %s, snapshot %s", a, b)
	}
	if r.Target != fresh.Target {
		add("target %q, snapshot %q", r.Target, fresh.Target)
	}
	if r.AFK != fresh.AFK {
		add("afk %v, snapshot %v", r.AFK, fresh.AFK)
	}
	if r.Hidden != fresh.Hidden {
		add("hidden %v, snapshot %v", r.Hidden, fresh.Hidden)
	}
	if r.PublicRekindling != nil && fresh.PublicRekindling != nil && *r.PublicRekindling != *fresh.PublicRekindling {
		add("public_rekindling %v, snapshot %v", *r.PublicRekindling, *fresh.PublicRekindling)
	}
	if r.HideHeadgear != fresh.HideHeadgear {
		add("hide headgear %v, snapshot %v", r.HideHeadgear, fresh.HideHeadgear)
	}
	if r.AutoRetaliate != fresh.AutoRetaliate {
		add("auto-retaliate %v, snapshot %v", r.AutoRetaliate, fresh.AutoRetaliate)
	}
	if r.AutoAttack != fresh.AutoAttack {
		add("auto-attack %v, snapshot %v", r.AutoAttack, fresh.AutoAttack)
	}
	if r.Pos.GetX() != fresh.Pos.GetX() || r.Pos.GetY() != fresh.Pos.GetY() {
		add("position %v, snapshot %v", r.Pos, fresh.Pos)
	}
	if r.Dead != fresh.Dead {
		add("dead %v, snapshot %v", r.Dead, fresh.Dead)
	}
	if r.HP != fresh.HP {
		add("hp %d, snapshot %d", r.HP, fresh.HP)
	}
	if r.Mana != fresh.Mana {
		add("mana %d, snapshot %d", r.Mana, fresh.Mana)
	}
	if !slices.Equal(slotList(r.Slots), slotList(fresh.Slots)) {
		add("ability slots %v, snapshot %v", slotList(r.Slots), slotList(fresh.Slots))
	}
	if r.Cast.GetAbility() != fresh.Cast.GetAbility() {
		add("cast %q, snapshot %q", r.Cast.GetAbility(), fresh.Cast.GetAbility())
	}
	if a, b := effectKeys(r.Effects), effectKeys(fresh.Effects); !slices.Equal(a, b) {
		add("effects %v, snapshot %v", a, b)
	}
	if !proto.Equal(r.Instance, fresh.Instance) {
		add("instance %v, snapshot %v", r.Instance, fresh.Instance)
	}
	for id, f := range fresh.Entities {
		e := r.Entities[id]
		switch {
		case e == nil:
			add("%s is in the snapshot and not in the view", id)
		case e.GetDead() != f.GetDead():
			add("%s dead %v, snapshot %v", id, e.GetDead(), f.GetDead())
		case e.GetKind() == pb.EntityKind_ENTITY_KIND_MOB && e.GetHp() != f.GetHp():
			add("%s hp %d, snapshot %d", id, e.GetHp(), f.GetHp())
		default:
			if a, b := effectKeys(e.GetEffects()), effectKeys(f.GetEffects()); !slices.Equal(a, b) {
				add("%s effects %v, snapshot %v", id, a, b)
			}
		}
	}
	for id := range r.Entities {
		if fresh.Entities[id] == nil {
			add("%s is in the view and not in the snapshot", id)
		}
	}
	for id := range fresh.Drops {
		if r.Drops[id] == nil {
			add("drop %s is in the snapshot and not in the view", id)
		}
	}
	// The NPCs in view: the events told of each one the snapshot lists, and
	// of none it does not.
	for id := range fresh.NPCs {
		if r.NPCs[id] == nil {
			add("npc %s is in the snapshot and not in the view", id)
		}
	}
	for id := range r.NPCs {
		if fresh.NPCs[id] == nil {
			add("npc %s is in the view and not in the snapshot", id)
		}
	}
	return diffs
}

func slotList(m map[int]string) []string {
	var out []string
	for s := 1; s <= EchoSlot; s++ {
		if m[s] != "" {
			out = append(out, fmt.Sprintf("%d=%s", s, m[s]))
		}
	}
	return out
}

func effectKeys(es []*pb.EffectState) []string {
	out := make([]string, len(es))
	for i, e := range es {
		out[i] = e.GetAbility() + "/" + e.GetKind() + "/" + e.GetStat() + "/" + e.GetSource()
	}
	sort.Strings(out)
	return out
}

// companionKey is the part of the companion state the events alone keep right:
// a standing order ends by itself and the quest stage is told by snapshot.
func companionKey(c *pb.CompanionState) string {
	if c == nil {
		return "none"
	}
	return fmt.Sprintf("{unlocked %v role %q stance %q summoned %v present %v}", c.GetUnlocked(), c.GetRole(), c.GetStance(), c.GetSummoned(), c.GetPresent())
}

// contractKeys lists the contracts held as "id have/need" in id order, for a
// comparison.
func contractKeys(list []*pb.ContractInfo) []string {
	var out []string
	for _, c := range list {
		out = append(out, fmt.Sprintf("%s %d/%d", c.GetId(), c.GetHave(), c.GetNeed()))
	}
	sort.Strings(out)
	return out
}

// Contract returns the contract the character holds by id, or nil.
func (r *Replica) Contract(id string) *pb.ContractInfo {
	for _, c := range r.Contracts {
		if c.GetId() == id {
			return c
		}
	}
	return nil
}

// HandsIn says whether the board in view takes the hand-in of the contract the
// character holds: the server's word, ContractInfo.hand_in_at, which
// lists the boards in view that take it (any board of the zone it was taken
// in). Whether it is finished is its ready.
func (r *Replica) HandsIn(contract, npc string) bool {
	return slices.Contains(r.Contract(contract).GetHandInAt(), npc)
}

// Offers are the contracts a board in view offers the character, as the last
// snapshot said (a talk to the board brings a fresh one).
func (r *Replica) Offers(npc string) []*pb.ContractOffer {
	return r.NPCs[npc].GetOffers()
}

// BoardLimit is what a contract board in view says about the character's
// account: how many contracts it may take in a rolling hour (limit 0: no
// limit), how many it has, and while it is at the limit how many game ms until
// the next take opens (0: a take is open).
func (r *Replica) BoardLimit(npc string) (limit, taken int, opensInMs int64) {
	n := r.NPCs[npc]
	return int(n.GetContractLimit()), int(n.GetContractsTaken()), n.GetNextContractInMs()
}

// BoardWaits are the contracts a board in view holds back from the character's
// account until their repeat cooldown passes, each with how long it is away.
func (r *Replica) BoardWaits(npc string) []*pb.ContractWait {
	return r.NPCs[npc].GetWaits()
}

// BoardPending are the contracts the character has asked a board in view to
// take whose answer from the account's ledger has not come back: not
// held yet, no longer on offer. The answer follows within a tick or two as a
// `reward` event of kind `contract_accept` (and a fresh snapshot with the
// contract in Contracts), or as a `denied` event with the usual reason.
func (r *Replica) BoardPending(npc string) []*pb.ContractPending {
	return r.NPCs[npc].GetPending()
}

func cloneGear(g *pb.VisibleGear) *pb.VisibleGear {
	if g == nil {
		return nil
	}
	return proto.Clone(g).(*pb.VisibleGear)
}

func cloneHeld(h *pb.HeldForms) *pb.HeldForms {
	if h == nil {
		return nil
	}
	return proto.Clone(h).(*pb.HeldForms)
}

// emptyHeldNil is the held forms an entity_held event tells, or nil when it
// tells that neither hand holds an item with a form.
func emptyHeldNil(h *pb.HeldForms) *pb.HeldForms {
	if h.GetMain() == nil && h.GetOff() == nil {
		return nil
	}
	return cloneHeld(h)
}

// optBool copies an optional bool of a message, so the replica keeps no pointer into it.
func optBool(b *bool) *bool {
	if b == nil {
		return nil
	}
	v := *b
	return &v
}

// ResourceWord is the word for a class's pool: "endurance" for a class
// whose resource is endurance, else "mana". The pool is one number either way.
func ResourceWord(resource string) string {
	if resource == "endurance" {
		return "endurance"
	}
	return "mana"
}

// ResourceName is the word for the character's own pool: from its sheet, else
// from its class.
func (r *Replica) ResourceName() string {
	if res := r.Sheet.GetResource(); res != "" {
		return ResourceWord(res)
	}
	return r.ResourceOf(r.Class)
}

// ResourceOf is the word for the pool of a character of the class (an id), as
// the class menu tells it; "mana" for a class it does not list.
func (r *Replica) ResourceOf(class string) string {
	return ResourceWord(r.ClassResources[class])
}

// ControlTag is the label shown beside the name of a character in the control state: the server's words
// for it, else the defaults a server that sent none would use; "" for a person.
func (r *Replica) ControlTag(c pb.Control) string {
	if c == pb.Control_CONTROL_PERSON {
		return ""
	}
	if r != nil {
		for _, w := range r.ControlWords {
			if w.GetControl() == c && w.GetTag() != "" {
				return w.GetTag()
			}
		}
	}
	return ControlDefaultTag(c)
}

// ControlDefaultTag is the tag for a labelled state when the server gave no words: "[Away]" on an assignment,
// "[Agent]" otherwise; "" for a person.
func ControlDefaultTag(c pb.Control) string {
	switch c {
	case pb.Control_CONTROL_PERSON:
		return ""
	case pb.Control_CONTROL_ASSIGNMENT:
		return "[Away]"
	}
	return "[Agent]"
}

// cloneQuests is a deep copy of a list of chains (nil for none).
func cloneQuests(qs []*pb.QuestInfo) []*pb.QuestInfo {
	var out []*pb.QuestInfo
	for _, q := range qs {
		out = append(out, proto.Clone(q).(*pb.QuestInfo))
	}
	return out
}
