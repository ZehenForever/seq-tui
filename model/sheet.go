// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package model

import (
	"fmt"
	"strings"

	pb "github.com/ZehenForever/seq-tui/protocol/seqv1"
)

// The character sheet and the item comparison facts the server
// told, stacks of identical items, and the log line of a loot-all. The server
// computes the sheet and every verdict; this only keeps and words them.

// slotWords are the gear slots as a player says them.
var slotWords = map[string]string{
	"head": "Head", "chest": "Chest", "legs": "Legs", "hands": "Hands", "feet": "Feet",
	"ring1": "Ring 1", "ring2": "Ring 2", "ring": "Ring", "neck": "Neck", "main_hand": "Main hand", "off_hand": "Off hand",
	"none": "no gear slot", "": "no gear slot",
}

// SlotWord is a gear slot in words: "Main hand", "Ring 1".
func SlotWord(slot string) string {
	if w, ok := slotWords[slot]; ok {
		return w
	}
	return strings.ToUpper(slot[:1]) + strings.ReplaceAll(slot[1:], "_", " ")
}

// Stack is one line of a list of items: the entry that stands for it and how
// many identical copies the character holds. The server keeps one entry for each
// copy; a slotless item with a definition shares a slot among its copies,
// and the screen shows them as "Wolf Pelt ×2".
type Stack struct {
	Inst  string
	Count int
}

// Stackable says an item shares a bag slot with identical copies: it has a
// definition and no gear slot.
func (m *Model) Stackable(inst string) bool {
	it := m.Item(inst)
	return it != nil && (it.GetSlot() == "" || it.GetSlot() == "none")
}

// Stacks groups a list of items (the inventory, the bank) into the lines the
// screen shows, in the order each first appears. A traded copy, which is marked,
// stacks apart from an unmarked one.
func (m *Model) Stacks(list []string) []Stack {
	var out []Stack
	at := map[string]int{}
	for _, inst := range list {
		if !m.Stackable(inst) {
			out = append(out, Stack{Inst: inst, Count: 1})
			continue
		}
		if i, ok := at[inst]; ok {
			out[i].Count++
			continue
		}
		at[inst] = len(out)
		out = append(out, Stack{Inst: inst, Count: 1})
	}
	return out
}

// Fact is what the server says wearing the item would change for this
// character; nil when it said nothing (a trade good it has no definition for).
func (m *Model) Fact(inst string) *pb.ItemFact {
	if f := m.Self.Facts[ItemID(inst)]; f != nil {
		return f
	}
	return m.LinkFacts[ItemID(inst)]
}

// NoteItemDetails keeps the answer to a request for a linked item's details:
// the definition, as the bags show it, and the comparison with what the
// character wears. It returns the refusal in words, "" when the item came.
func (m *Model) NoteItemDetails(d *pb.ItemDetails) string {
	switch d.GetRefused() {
	case "":
	case "unknown_item":
		return "the server knows no such item"
	default:
		return "item details are not available now"
	}
	m.noteItem(d.GetItem())
	if id := d.GetItem().GetId(); id != "" && d.GetFact() != nil {
		if m.LinkFacts == nil {
			m.LinkFacts = map[string]*pb.ItemFact{}
		}
		m.LinkFacts[id] = d.GetFact()
	}
	return ""
}

// Mark is the item's mark in a list: "x" for what this character cannot use,
// "" for the rest. An item shows what it would change, never a verdict.
func (m *Model) Mark(inst string) string {
	if m.NotUsable(inst) {
		return "x"
	}
	return ""
}

// FactWords is what wearing the item would change, in words, from the fact's
// delta: "Compared with Rusty Sword: +1.5 damage a second, +2
// strength"; "Compared with an empty slot: +6 health"; "Same stats as Rusty
// Sword"; "Can't use: needs level 5". "" when there is nothing to say.
func (m *Model) FactWords(inst string) string {
	f := m.Fact(inst)
	switch f.GetVerdict() {
	case "", "not_gear":
		return ""
	case "not_usable":
		if f.GetReason() == "level" {
			return "Can't use: needs level " + f.GetNeed()
		}
		return "Can't use: " + strings.ReplaceAll(f.GetNeed(), ",", ", ") + " only"
	}
	parts := m.DeltaParts(f.GetDelta())
	against := "an empty slot"
	if f.GetAgainst() != "" {
		against = m.ItemName(f.GetAgainst())
	}
	switch {
	case len(parts) > 0:
		return "Compared with " + against + ": " + strings.Join(parts, ", ")
	case f.GetAgainst() != "":
		return "Same stats as " + against
	}
	return ""
}

// DeltaParts is each number that would change, signed: "+1.5 damage a
// second", "-2 armor", the pool named by the character's resource.
func (m *Model) DeltaParts(d *pb.ItemDelta) []string {
	var parts []string
	if d.GetDpsTenths() != 0 {
		parts = append(parts, fmt.Sprintf("%+.1f damage a second", float64(d.GetDpsTenths())/10))
	}
	pool := "mana"
	if m.SelfResource() == "endurance" {
		pool = "Endurance"
	}
	for _, s := range []struct {
		name string
		v    int64
	}{
		{"health", d.GetMaxHp()}, {pool, d.GetMaxMana()}, {"armor", d.GetArmor()}, {"accuracy", d.GetAccuracy()},
		{"strength", d.GetStrength()}, {"agility", d.GetAgility()}, {"stamina", d.GetStamina()},
		{"intellect", d.GetIntellect()}, {"wisdom", d.GetWisdom()},
	} {
		if s.v != 0 {
			parts = append(parts, fmt.Sprintf("%+d %s", s.v, s.name))
		}
	}
	return parts
}

// NotUsable says the server told this character cannot use the item.
func (m *Model) NotUsable(inst string) bool {
	return m.Fact(inst).GetVerdict() == "not_usable"
}

// factsByItem keeps the facts the server sent by item id.
func factsByItem(fs []*pb.ItemFact) map[string]*pb.ItemFact {
	out := make(map[string]*pb.ItemFact, len(fs))
	for _, f := range fs {
		out[f.GetItem()] = f
	}
	return out
}

// applySheetEvent replaces the sheet or the facts with those the event brings
// when they are this character's (the server re-sends the whole list when it
// changes).
func (m *Model) applySheetEvent(e *pb.Event) {
	switch b := e.GetBody().(type) {
	case *pb.Event_CharacterSheet:
		if b.CharacterSheet.GetActor() == m.Self.ID {
			m.Self.Sheet = b.CharacterSheet.GetSheet()
		}
	case *pb.Event_ItemFacts:
		if b.ItemFacts.GetActor() == m.Self.ID {
			m.Self.Facts = factsByItem(b.ItemFacts.GetFacts())
		}
	}
}

// Slots used in the bags: what the server counts, else one for each entry.
func (m *Model) BagSlotsUsed() int {
	if m.Self.BagSlots > 0 {
		return int(m.Self.BagSlots)
	}
	return len(m.Stacks(m.Self.Inventory))
}

// AlphaNotice is the alpha notice, word for word as the web client says it.
const AlphaNotice = "SEQ is in alpha. It's early, so some things will change, and sometimes something will break. Thanks for playing now, and tell us what you think."

// alphaLog is the notice as the log says it, once a session: it names /feedback.
const alphaLog = AlphaNotice + " (/feedback sends it to us.)"

// tradeTip is said once, the first time the character holds an item that can be
// traded (explain "tradable once" the first time it appears).
const tradeTip = `Tip: tradable once means one trade to another player, then it is bound to them.`

// noteTradeTip logs the tip once, when the character holds a tradable item.
func (m *Model) noteTradeTip(gameMs int64) {
	if m.tipped {
		return
	}
	for _, inst := range m.Self.Inventory {
		if it := m.Item(inst); it != nil && !m.Bound(inst) {
			m.tipped = true
			m.addLog(LogEntry{GameTimeMs: gameMs, Kind: "tip", Text: tradeTip})
			return
		}
	}
}

// lootRun is the loot-all in progress: the rewards it sent one by one, in the one
// log line that lists them.
type lootRun struct {
	seq    uint64
	atMs   int64
	items  []string // names in the order taken, with their counts
	counts map[string]int
	crowns int64
}

// mergeLoot folds a reward of loot or coin this character took into the line of
// the loot-all it belongs to. It returns false when the reward is not one, or is
// the first of a run (then the caller logs the server's own line).
func (m *Model) mergeLoot(e *pb.Event, name string) bool {
	w := e.GetReward()
	if w.GetRecipient() != m.Self.ID || (w.GetKind() != "loot" && w.GetKind() != "crowns") {
		m.run = nil
		return false
	}
	add := func(r *lootRun) {
		if w.GetKind() == "crowns" {
			r.crowns += w.GetAmount()
			return
		}
		if r.counts[name] == 0 {
			r.items = append(r.items, name)
		}
		r.counts[name]++
	}
	if r := m.run; r != nil && r.atMs == e.GetGameTimeMs() {
		// The line is among the last few: a tip or a quiet event may follow it.
		for i := len(m.Log) - 1; i >= 0 && i >= len(m.Log)-8; i-- {
			if m.Log[i].Seq != r.seq || m.Log[i].Kind != "reward" {
				continue
			}
			add(r)
			m.Log[i].Text, m.Log[i].Seq = r.text(), m.evSeq
			r.seq = m.evSeq
			return true
		}
	}
	r := &lootRun{seq: m.evSeq, atMs: e.GetGameTimeMs(), counts: map[string]int{}}
	add(r)
	m.run = r
	return false
}

// text is the one line that lists what the loot-all took.
func (r *lootRun) text() string {
	var parts []string
	for _, n := range r.items {
		if c := r.counts[n]; c > 1 {
			n = fmt.Sprintf("%s ×%d", n, c)
		}
		parts = append(parts, n)
	}
	if r.crowns > 0 {
		parts = append(parts, crowns(r.crowns))
	}
	return "You took " + strings.Join(parts, ", ")
}
