// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package agentkit

import (
	"fmt"
	"strings"

	"google.golang.org/protobuf/proto"

	pb "github.com/ZehenForever/seq-tui/protocol/seqv1"
)

// The character sheet and item comparison facts in words. The server
// computes the numbers; these only say them.

// SwingText is the character's swing now, bare hands included: "Swing: 5-9 every
// 2.2s (about 3.2 damage/s)".
func SwingText(s *pb.CharacterSheet) string {
	if s == nil {
		return ""
	}
	return fmt.Sprintf("swing %d-%d every %.1fs (about %.1f damage/s)", s.GetSwingMin(), s.GetSwingMax(), float64(s.GetDelayMs())/1000, float64(s.GetDpsTenths())/10)
}

// SheetLines are the lines of the character sheet.
func SheetLines(s *pb.CharacterSheet) []string {
	if s == nil {
		return nil
	}
	out := []string{
		fmt.Sprintf("health %d (regen %d a tick)", s.GetMaxHp(), s.GetRegen()),
	}
	if s.GetMaxMana() > 0 {
		out = append(out, fmt.Sprintf("%s %d (regen %d a tick, %d resting)", ResourceWord(s.GetResource()), s.GetMaxMana(), s.GetManaRegen(), s.GetManaRegenResting()))
	}
	out = append(out,
		fmt.Sprintf("armour %d (cuts %d%% of the damage of an attacker of your level)", s.GetArmor(), s.GetArmorCutPct()),
		fmt.Sprintf("accuracy %d (%d%% to hit a target of your level)", s.GetAccuracy(), s.GetHitPct()),
		SwingText(s))
	var attrs []string
	for _, a := range s.GetAttributes() {
		t := fmt.Sprintf("%s %d", a.GetName(), a.GetBase()+a.GetGear())
		if a.GetGear() != 0 {
			t += fmt.Sprintf(" (%d base %+d gear)", a.GetBase(), a.GetGear())
		}
		attrs = append(attrs, t)
	}
	if len(attrs) > 0 {
		out = append(out, strings.Join(attrs, ", "))
	}
	if bs := s.GetBoons(); len(bs) > 0 {
		var boons []string
		for _, b := range bs {
			boons = append(boons, fmt.Sprintf("%s rank %d (+%d%% %s)", b.GetName(), b.GetRanks(), b.GetPct(), strings.ReplaceAll(b.GetStat(), "_", " ")))
		}
		out = append(out, "boons: "+strings.Join(boons, ", "))
	}
	return out
}

// RekindleLines are the character's Rekindling rewards in words: its
// embers, the run's vows, its earned classes and its Echo (or the Echoes it
// may choose); nil for none.
func RekindleLines(k *pb.RekindleInfo) []string {
	if k == nil {
		return nil
	}
	var out []string
	if k.GetEmbers() > 0 {
		out = append(out, fmt.Sprintf("embers: %d earned, %d spent, %d you may spend on a boon now (boon_preview at the Rekindling NPC)", k.GetEmbers(), k.GetSpent(), k.GetEmberCapLeft()))
	}
	if vs := k.GetVows(); len(vs) > 0 {
		var vows []string
		for _, v := range vs {
			state := "holding"
			switch {
			case v.GetKept():
				state = "kept"
			case v.GetBroken():
				state = "broken"
			}
			vows = append(vows, v.GetId()+" ("+state+")")
		}
		out = append(out, "vows: "+strings.Join(vows, ", "))
	}
	if k.GetPrivate() {
		out = append(out, "off the Roll of the Hearth and its news (public_rekindling off)")
	}
	if cs := k.GetEarnedClasses(); len(cs) > 0 {
		out = append(out, "earned classes: "+strings.Join(cs, ", "))
	}
	if e := k.GetEcho(); e != nil {
		state := fmt.Sprintf("in slot %d", e.GetSlot())
		if !e.GetActive() {
			state = "silent: your class cannot use it here"
		}
		out = append(out, fmt.Sprintf("echo: %s (%s:%s), %s", e.GetName(), e.GetClassId(), e.GetAbilityId(), state))
	} else if os := k.GetEchoOffer(); len(os) > 0 {
		var echoes []string
		for _, o := range os {
			echoes = append(echoes, fmt.Sprintf("%s (%s:%s, level %d)", o.GetName(), o.GetClassId(), o.GetAbilityId(), o.GetLevel()))
		}
		out = append(out, "echoes you may choose at the Rekindling NPC: "+strings.Join(echoes, ", "))
	}
	return out
}

// FactMark is "x" for what this character cannot use, and "" for the rest:
// the comparison says what would change, and the player decides.
func FactMark(f *pb.ItemFact) string {
	if f.GetVerdict() == "not_usable" {
		return "x"
	}
	return ""
}

// FactText says a fact in words: "Compared with Rusty Sword: +2.2
// damage a second, +2 strength", "Compared with an empty slot: +4 armor",
// "Same stats as Rusty Sword", "Can't use: needs level 5". pool is the word for
// the character's pool (ResourceWord, ResourceOf): "Endurance" for an endurance
// class, else "mana". Empty for an item that has no gear slot, and for one that
// changes nothing in an empty slot.
func FactText(f *pb.ItemFact, pool string) string {
	switch f.GetVerdict() {
	case "", "not_gear":
		return ""
	case "not_usable":
		if f.GetReason() == "level" {
			return "Can't use: needs level " + f.GetNeed()
		}
		return "Can't use: " + strings.ReplaceAll(f.GetNeed(), ",", ", ") + " only"
	}
	if pool == "endurance" || pool == "Endurance" {
		pool = "Endurance"
	} else {
		pool = "mana"
	}
	d := f.GetDelta()
	var parts []string
	add := func(name string, v int64) {
		if v != 0 {
			parts = append(parts, fmt.Sprintf("%+d %s", v, name))
		}
	}
	if d.GetDpsTenths() != 0 {
		parts = append(parts, fmt.Sprintf("%+.1f damage a second", float64(d.GetDpsTenths())/10))
	}
	add("health", d.GetMaxHp())
	add(pool, d.GetMaxMana())
	add("armor", d.GetArmor())
	add("accuracy", d.GetAccuracy())
	add("strength", d.GetStrength())
	add("agility", d.GetAgility())
	add("stamina", d.GetStamina())
	add("intellect", d.GetIntellect())
	add("wisdom", d.GetWisdom())
	a := f.GetAgainst()
	if len(parts) == 0 {
		if a == "" {
			return ""
		}
		return "Same stats as " + a
	}
	if a == "" {
		a = "an empty slot"
	}
	return "Compared with " + a + ": " + strings.Join(parts, ", ")
}

// FactText is the fact in words for this character: its pool's word, and the
// worn item by name where the replica knows it.
func (r *Replica) FactText(f *pb.ItemFact) string {
	if a := f.GetAgainst(); a != "" {
		if it := r.Items[strings.TrimRight(a, "!~")]; it != nil && it.GetName() != "" {
			c := proto.Clone(f).(*pb.ItemFact)
			c.Against = it.GetName()
			f = c
		}
	}
	return FactText(f, r.ResourceName())
}
