// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package agentkit

import (
	"google.golang.org/protobuf/proto"

	pb "github.com/ZehenForever/seq-tui/protocol/seqv1"
)

// ApplyDelta applies one self-view delta: the part of the self view it
// names is replaced by what it holds, as a snapshot would have set it. A
// replica that has applied the deltas that followed a snapshot has the same
// self view as one built from the snapshot that would have been sent in their
// place (Compare).
func (r *Replica) ApplyDelta(d *pb.SelfDelta) {
	switch p := d.GetPart().(type) {
	case *pb.SelfDelta_Inventory:
		v := p.Inventory
		r.Inventory = append([]string(nil), v.GetInventory()...)
		r.Equipped = append([]string(nil), v.GetEquipped()...)
		r.Bank = append([]string(nil), v.GetBank()...)
		r.InventorySize, r.BagSlots = v.GetInventorySize(), v.GetBagSlots()
		r.BankSize, r.BankTiers = v.GetBankSize(), v.GetBankTiers()
		r.BindZone, r.BindPos = v.GetBindZone(), nil
		if b := v.GetBindPos(); b != nil {
			r.BindPos = proto2pos(b)
		}
	case *pb.SelfDelta_Money:
		r.Crowns = p.Money.GetCrowns()
		r.Owed = nil
		for _, o := range p.Money.GetOwed() {
			r.Owed = append(r.Owed, proto.Clone(o).(*pb.OwedPay))
		}
	case *pb.SelfDelta_Stats:
		r.applyStats(p.Stats.GetState())
	case *pb.SelfDelta_Quest:
		r.Quest = nil
		if q := p.Quest.GetQuest(); q != nil {
			r.Quest = proto.Clone(q).(*pb.QuestInfo)
		}
		r.Quests = cloneQuests(p.Quest.GetQuests())
	case *pb.SelfDelta_Companion:
		r.Companion = nil
		if c := p.Companion.GetCompanion(); c != nil {
			r.Companion = proto.Clone(c).(*pb.CompanionState)
		}
	case *pb.SelfDelta_Offers:
		r.Contracts = nil
		for _, c := range p.Offers.GetContracts() {
			r.Contracts = append(r.Contracts, proto.Clone(c).(*pb.ContractInfo))
		}
		r.NPCs = map[string]*pb.NpcInfo{}
		for _, n := range p.Offers.GetNpcs() {
			r.NPCs[n.GetId()] = proto.Clone(n).(*pb.NpcInfo)
		}
	case *pb.SelfDelta_Group:
		r.applyGroup(p.Group.GetGroup())
	case *pb.SelfDelta_Trade:
		r.Trade = nil
		if t := p.Trade.GetTrade(); t != nil {
			r.Trade = proto.Clone(t).(*pb.TradeState)
		}
	case *pb.SelfDelta_Items:
		r.Items = map[string]*pb.ItemInfo{}
		for _, it := range p.Items.GetItems() {
			r.Items[it.GetId()] = proto.Clone(it).(*pb.ItemInfo)
		}
	}
}

// applyStats sets the character's own numbers from the fields of a SelfState
// that a StatsDelta holds, as newReplica sets them from a snapshot.
func (r *Replica) applyStats(self *pb.SelfState) {
	r.HP, r.MaxHP, r.Dead = self.GetEntity().GetHp(), self.GetEntity().GetMaxHp(), self.GetEntity().GetDead()
	r.Level, r.Name = self.GetEntity().GetLevel(), self.GetEntity().GetName()
	r.Pos = proto2pos(self.GetEntity().GetPos())
	r.XP, r.Class = self.GetXp(), self.GetClass()
	r.XPLevelStart, r.XPNextLevel, r.AtCap = self.GetXpLevelStart(), self.GetXpNextLevel(), self.GetAtCap()
	r.SpeedMmS, r.MeleeMm = self.GetStats().GetSpeedMmS(), self.GetStats().GetMeleeRangeMm()
	r.Ground, r.SpeedPct, r.EffectiveSpeedMmS = self.GetGround(), self.GetSpeedPct(), self.GetEffectiveSpeedMmS()
	r.Mana, r.MaxMana, r.GCDMs, r.GCDUntilMs = self.GetMana(), self.GetMaxMana(), self.GetGcdMs(), self.GetGcdUntilMs()
	r.Abilities, r.Slots, r.ReadyAtMs = map[string]*pb.AbilityInfo{}, map[int]string{}, map[string]int64{}
	for _, a := range self.GetAbilities() {
		r.Abilities[a.GetId()] = a
	}
	for _, sl := range self.GetSlots() {
		r.Slots[int(sl.GetSlot())] = sl.GetAbility()
		r.ReadyAtMs[sl.GetAbility()] = sl.GetReadyAtMs()
	}
	r.Cast, r.CastLandsInRound = nil, 0
	if c := self.GetCast(); c != nil {
		r.Cast = proto.Clone(c).(*pb.CastState)
		r.CastLandsInRound = c.GetLandsInRound()
	}
	r.Effects = nil
	for _, e := range self.GetEffects() {
		r.Effects = append(r.Effects, proto.Clone(e).(*pb.EffectState))
	}
}

// applyGroup sets the character's group from a snapshot's group list. Members
// that left it stay in view as the entities they were, which the events keep.
func (r *Replica) applyGroup(group []*pb.GroupMember) {
	for id := range r.Party {
		delete(r.Targets, id)
	}
	r.Party = map[string]*pb.GroupMember{}
	for _, g := range group {
		id := g.GetEntity().GetId()
		r.Entities[id] = cloneEntity(g.GetEntity())
		r.Targets[id] = g.GetTarget()
		r.Party[id] = proto.Clone(g).(*pb.GroupMember)
	}
}
