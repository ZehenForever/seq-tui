// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package agentkit

import (
	"testing"

	pb "github.com/ZehenForever/seq-tui/protocol/seqv1"
)

// CaveWords says a cave place in words: the rock, the floor, the wear, the note
// and what stands there.
func TestCaveWords(t *testing.T) {
	sq := []*pb.Pos{{X: 0, Y: 0}, {X: 10000, Y: 0}, {X: 10000, Y: 10000}, {X: 0, Y: 10000}}
	m := &pb.ZoneMap{Areas: []*pb.Area{
		{Id: "hall", Kind: "building", Poly: sq, Look: &pb.AreaLook{Form: "hall"}},
		{Id: "den", Kind: "floor", Poly: sq, Look: &pb.AreaLook{Note: "smoke-dark", Cave: &pb.CaveLook{
			Formation: "cut", Shape: "chamber", Rock: "limestone", Surface: "trodden", Wear: "old",
			Props: []*pb.CaveProp{{Kind: "sack"}, {Kind: "flame"}, {Kind: "sack"}}}}},
	}}
	lane := &pb.ZoneMap{Areas: []*pb.Area{{Id: "lane", Kind: "road", Poly: sq, Look: &pb.AreaLook{Cave: &pb.CaveLook{
		Props: []*pb.CaveProp{{Kind: "torch"}, {Kind: "bedroll"}}}}}}}
	for _, c := range []struct {
		name string
		m    *pb.ZoneMap
		at   *pb.Pos
		want string
	}{
		{"inside", m, &pb.Pos{X: 5000, Y: 5000}, "The place: cut limestone chamber, trodden floor, old, smoke-dark. Here: flame, sack x2."},
		{"outside", m, &pb.Pos{X: 20000, Y: 5000}, ""},
		{"an outdoor area's props", lane, &pb.Pos{X: 5000, Y: 5000}, "Here: bedroll, torch."},
		{"no position", m, nil, ""},
		{"no map", nil, &pb.Pos{}, ""},
	} {
		if got := CaveWords(c.m, c.at); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}
