// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package agentkit

import (
	"testing"

	"google.golang.org/protobuf/proto"

	pb "github.com/ZehenForever/seq-tui/protocol/seqv1"
)

// A PartyVitals changes only the fields it carries, on a copy, so a party
// state already handed out stays as it was.
func TestPartyVitalsKeepPartyCurrent(t *testing.T) {
	var s socialState
	s.apply(&pb.ServerMessage{Body: &pb.ServerMessage_PartyVitals{PartyVitals: &pb.PartyVitals{Name: "Aria", Hp: proto.Int32(1)}}})
	if s.party != nil {
		t.Fatal("vitals before any party state made a party")
	}
	s.apply(&pb.ServerMessage{Body: &pb.ServerMessage_Party{Party: &pb.PartyState{Id: "p1", Members: []*pb.PartyMemberInfo{
		{Name: "Aria", Online: true, Hp: 50, MaxHp: 50, Mana: 20, MaxMana: 20}, {Name: "Bram", Online: true, Hp: 40, MaxHp: 40}}}}})
	before := s.party
	s.apply(&pb.ServerMessage{Body: &pb.ServerMessage_PartyVitals{PartyVitals: &pb.PartyVitals{Name: "Aria", Hp: proto.Int32(31), Mana: proto.Int32(0)}}})
	a, b := s.party.GetMembers()[0], s.party.GetMembers()[1]
	if a.GetHp() != 31 || a.GetMana() != 0 || a.GetMaxHp() != 50 || a.GetMaxMana() != 20 || b.GetHp() != 40 {
		t.Errorf("party after the change: %v", s.party)
	}
	if before.GetMembers()[0].GetHp() != 50 {
		t.Error("a party state handed out earlier was changed")
	}
}
