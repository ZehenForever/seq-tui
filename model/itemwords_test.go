// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package model_test

import (
	"testing"

	"github.com/ZehenForever/seq-tui/model"
	pb "github.com/ZehenForever/seq-tui/protocol/seqv1"
)

// An item says what wearing it would change against what is worn in its slot,
// never whether it is better; only what cannot be used is marked.
func TestFactWordsAndMarkSayTheChangeNotAVerdict(t *testing.T) {
	for _, c := range []struct {
		name, resource string
		fact           *pb.ItemFact
		words, mark    string
	}{
		{"against a worn item", "endurance", &pb.ItemFact{Verdict: "upgrade", Against: "rusty-sword", Delta: &pb.ItemDelta{MaxMana: 4, Wisdom: 1}}, "Compared with Rusty Sword: +4 Endurance, +1 wisdom", ""},
		{"a loss keeps its sign", "mana", &pb.ItemFact{Verdict: "downgrade", Against: "rusty-sword", Delta: &pb.ItemDelta{DpsTenths: -15, MaxMana: 2, Armor: -3}}, "Compared with Rusty Sword: -1.5 damage a second, +2 mana, -3 armor", ""},
		{"an empty slot", "mana", &pb.ItemFact{Verdict: "upgrade", Slot: "ring1", Delta: &pb.ItemDelta{DpsTenths: 15, MaxHp: 10}}, "Compared with an empty slot: +1.5 damage a second, +10 health", ""},
		{"the same stats", "mana", &pb.ItemFact{Verdict: "sidegrade", Against: "rusty-sword"}, "Same stats as Rusty Sword", ""},
		{"nothing against an empty slot", "mana", &pb.ItemFact{Verdict: "sidegrade", Slot: "neck"}, "", ""},
		{"too low a level", "mana", &pb.ItemFact{Verdict: "not_usable", Reason: "level", Need: "5"}, "Can't use: needs level 5", "x"},
		{"another class", "mana", &pb.ItemFact{Verdict: "not_usable", Reason: "class", Need: "wizard,cleric"}, "Can't use: wizard, cleric only", "x"},
		{"not gear", "mana", &pb.ItemFact{Verdict: "not_gear"}, "", ""},
	} {
		m := model.New()
		m.Items = map[string]*pb.ItemInfo{"rusty-sword": {Id: "rusty-sword", Name: "Rusty Sword"}, "it": {Id: "it", Name: "It"}}
		m.Self.Sheet = &pb.CharacterSheet{Resource: c.resource}
		c.fact.Item = "it"
		m.Self.Facts = map[string]*pb.ItemFact{"it": c.fact}
		if got := m.FactWords("it"); got != c.words {
			t.Errorf("%s: FactWords = %q, want %q", c.name, got, c.words)
		}
		if got := m.Mark("it"); got != c.mark {
			t.Errorf("%s: Mark = %q, want %q", c.name, got, c.mark)
		}
	}
}
