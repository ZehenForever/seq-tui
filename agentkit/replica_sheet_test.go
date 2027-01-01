// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package agentkit

import (
	"strings"
	"testing"

	pb "github.com/ZehenForever/seq-tui/protocol/seqv1"
)

// The replica keeps the sheet and the item facts, and says them.

func TestReplicaKeepsTheSheetAndTheFacts(t *testing.T) {
	r := NewReplica(&pb.Snapshot{Seq: 5, Space: "thornwick", Self: &pb.SelfState{
		Entity: &pb.EntityState{Id: "c1", Pos: &pb.Pos{}}, Stats: &pb.Stats{}, BagSlots: 2,
		Sheet: &pb.CharacterSheet{MaxHp: 120, SwingMin: 5, SwingMax: 9, DelayMs: 2200, DpsTenths: 32},
		Facts: []*pb.ItemFact{{Item: "short-sword", Verdict: "upgrade"}}}})
	if r.Sheet.GetSwingMax() != 9 || r.Facts["short-sword"].GetVerdict() != "upgrade" || r.BagSlots != 2 {
		t.Fatalf("snapshot: %v %v", r.Sheet, r.Facts)
	}
	r.Apply(&pb.Event{Seq: 6, Body: &pb.Event_ItemFacts{ItemFacts: &pb.ItemFacts{Actor: "c1", Facts: []*pb.ItemFact{{Item: "dirk", Verdict: "downgrade"}}}}})
	r.Apply(&pb.Event{Seq: 7, Body: &pb.Event_CharacterSheet{CharacterSheet: &pb.CharacterSheetChanged{Actor: "c1", Sheet: &pb.CharacterSheet{SwingMax: 12}}}})
	if _, still := r.Facts["short-sword"]; still || r.Facts["dirk"].GetVerdict() != "downgrade" || r.Sheet.GetSwingMax() != 12 {
		t.Errorf("events: %v %v", r.Sheet, r.Facts)
	}
	r.Apply(&pb.Event{Seq: 8, Body: &pb.Event_CharacterSheet{CharacterSheet: &pb.CharacterSheetChanged{Actor: "someone-else", Sheet: &pb.CharacterSheet{SwingMax: 99}}}})
	if r.Sheet.GetSwingMax() != 12 {
		t.Error("another character's sheet replaced ours")
	}
	if c := r.Clone(); c.Sheet == r.Sheet || len(c.Facts) != 1 {
		t.Error("the clone shares the sheet")
	}
}

func TestFactsAreSaidInWords(t *testing.T) {
	for _, c := range []struct {
		name, pool, text, mark string
		f                      *pb.ItemFact
	}{
		{"gain", "mana", "Compared with Quillwood Pendant: +4 mana, +1 wisdom", "",
			&pb.ItemFact{Verdict: "upgrade", Slot: "neck", Against: "Quillwood Pendant", Delta: &pb.ItemDelta{MaxMana: 4, Wisdom: 1}}},
		{"loss", "mana", "Compared with short-sword: -0.9 damage a second", "",
			&pb.ItemFact{Verdict: "downgrade", Slot: "main_hand", Against: "short-sword", Delta: &pb.ItemDelta{DpsTenths: -9}}},
		{"both", "mana", "Compared with Blade: +1.5 damage a second, -3 armor, +2 strength", "",
			&pb.ItemFact{Verdict: "sidegrade", Slot: "main_hand", Against: "Blade", Delta: &pb.ItemDelta{DpsTenths: 15, Armor: -3, Strength: 2}}},
		{"none", "mana", "Same stats as Blade", "", &pb.ItemFact{Verdict: "sidegrade", Slot: "main_hand", Against: "Blade", Delta: &pb.ItemDelta{}}},
		{"none, empty slot", "mana", "", "", &pb.ItemFact{Verdict: "sidegrade", Slot: "neck"}},
		{"empty slot", "mana", "Compared with an empty slot: +2 armor", "", &pb.ItemFact{Verdict: "upgrade", Slot: "head", Delta: &pb.ItemDelta{Armor: 2}}},
		{"a warrior's pool", "endurance", "Compared with an empty slot: +4 Endurance", "", &pb.ItemFact{Verdict: "upgrade", Slot: "neck", Delta: &pb.ItemDelta{MaxMana: 4}}},
		{"a wizard's pool", "mana", "Compared with an empty slot: +4 mana", "", &pb.ItemFact{Verdict: "upgrade", Slot: "neck", Delta: &pb.ItemDelta{MaxMana: 4}}},
		{"not usable by level", "mana", "Can't use: needs level 5", "x", &pb.ItemFact{Verdict: "not_usable", Reason: "level", Need: "5"}},
		{"not usable by class", "mana", "Can't use: wizard, cleric only", "x", &pb.ItemFact{Verdict: "not_usable", Reason: "class", Need: "wizard,cleric"}},
		{"trade good", "mana", "", "", &pb.ItemFact{Verdict: "not_gear"}},
	} {
		if got, m := FactText(c.f, c.pool), FactMark(c.f); got != c.text || m != c.mark {
			t.Errorf("%s: %q %q, want %q %q", c.name, got, m, c.text, c.mark)
		}
	}
	r := &Replica{Items: map[string]*pb.ItemInfo{"blade": {Id: "blade", Name: "Blade"}}, ClassResources: map[string]string{"warrior": "endurance"}, Class: "warrior"}
	if got := r.FactText(&pb.ItemFact{Verdict: "upgrade", Against: "blade!", Delta: &pb.ItemDelta{MaxMana: 2}}); got != "Compared with Blade: +2 Endurance" {
		t.Errorf("the replica's words: %q", got)
	}
	lines := strings.Join(SheetLines(&pb.CharacterSheet{MaxHp: 120, Armor: 12, ArmorCutPct: 10, HitPct: 75, SwingMin: 5, SwingMax: 9, DelayMs: 2200, DpsTenths: 32,
		Attributes: []*pb.SheetAttribute{{Name: "strength", Base: 14, Gear: 2}}}), "\n")
	for _, want := range []string{"swing 5-9 every 2.2s (about 3.2 damage/s)", "cuts 10%", "strength 16 (14 base +2 gear)"} {
		if !strings.Contains(lines, want) {
			t.Errorf("the sheet lacks %q: %s", want, lines)
		}
	}
}
