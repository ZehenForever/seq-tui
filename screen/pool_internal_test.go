// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package screen

import (
	"strings"
	"testing"

	"github.com/ZehenForever/seq-tui/model"
	pb "github.com/ZehenForever/seq-tui/protocol/seqv1"
)

// poolWorld is Hale, a "k" with a companion and a party mate, Cora, both of
// class "k", where the class menu says class k spends res.
func poolWorld(res string) *model.Model {
	m := model.New()
	m.Welcome = &pb.Welcome{Classes: []*pb.ClassInfo{{Id: "k", Name: "K", Resource: res}}}
	m.Self.ID, m.Self.Name, m.Self.Class = "hale", "Hale", "k"
	m.Self.HP, m.Self.MaxHP, m.Self.Mana, m.Self.MaxMana = 50, 50, 30, 40
	m.Self.Companion = &pb.CompanionState{Present: true}
	m.Group["comp"] = &model.Member{Entity: &pb.EntityState{Id: "comp", Name: "Pip", Owner: "hale", Class: "k", Hp: 9, MaxHp: 9}, Mana: 5, MaxMana: 8}
	m.Group["cora"] = &model.Member{Entity: &pb.EntityState{Id: "cora", Name: "Cora", Kind: pb.EntityKind_ENTITY_KIND_CHARACTER, Class: "k", Hp: 9, MaxHp: 9}}
	m.Social.Party = &pb.PartyState{Id: "p", Leader: "Hale", Members: []*pb.PartyMemberInfo{
		{Name: "Hale", Online: true, Leader: true},
		{Name: "Cora", Online: true, Level: 5, Hp: 40, MaxHp: 50, Mana: 30, MaxMana: 40}}}
	if res == "none" { // a class with no pool has none to show
		m.Self.Mana, m.Self.MaxMana = 0, 0
		m.Group["comp"].Mana, m.Group["comp"].MaxMana = 0, 0
		m.Social.Party.Members[1].Mana, m.Social.Party.Members[1].MaxMana = 0, 0
	}
	return m
}

// Each panel names the pool as the class spends it: MP for mana,
// Endurance (END where narrow) for endurance, and no row for none.
func TestPanelsNameThePoolByTheClassResource(t *testing.T) {
	panels := map[string]func(m *model.Model, w int) []string{
		"you":       func(m *model.Model, w int) []string { return kitLines(m, View{}, w, Plain()) },
		"companion": func(m *model.Model, w int) []string { return companionLines(m, w, Plain()) },
		"party":     func(m *model.Model, w int) []string { return partyPanel(m, w, Plain()).lines },
	}
	for _, tc := range []struct {
		res        string
		wide, thin string // the word in a wide panel and in a narrow one ("" no pool row)
	}{
		{"mana", " MP ", " MP "},
		{"endurance", " Endurance ", " END "},
		{"none", "", ""},
	} {
		for name, lines := range panels {
			for w, want := range map[int]string{40: tc.wide, 18: tc.thin} {
				got := strings.Join(lines(poolWorld(tc.res), w), "\n")
				pool := strings.Contains(got, "/40") || strings.Contains(got, "5/8")
				switch {
				case want == "" && pool:
					t.Errorf("%s %s w%d: a pool row for a class with none:\n%s", tc.res, name, w, got)
				case want != "" && !strings.Contains(got, want):
					t.Errorf("%s %s w%d: no %q:\n%s", tc.res, name, w, want, got)
				case tc.res != "mana" && strings.Contains(got, " MP "):
					t.Errorf("%s %s w%d: says MP:\n%s", tc.res, name, w, got)
				}
			}
		}
	}
}
