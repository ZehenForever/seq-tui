// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package agentkit

import (
	"testing"

	pb "github.com/ZehenForever/seq-tui/protocol/seqv1"
	"google.golang.org/protobuf/proto"
)

// The Replica carries a mob's appearance and the forms of what a figure
// holds, from the snapshot and as entity_held and entity_appeared tell them.

func TestReplicaCarriesAppearanceAndHeld(t *testing.T) {
	t.Parallel()
	sword := &pb.ItemForm{Family: "sword", LengthM: 0.9, Hands: "one"}
	mace := &pb.ItemForm{Family: "mace", LengthM: 0.7, Hands: "one"}
	held := func(f *pb.ItemForm) *pb.HeldForms { return &pb.HeldForms{Main: f} }
	r := NewReplica(&pb.Snapshot{
		Self:     &pb.SelfState{Entity: &pb.EntityState{Id: "c1", Held: held(sword)}},
		Entities: []*pb.EntityState{{Id: "m1", Kind: pb.EntityKind_ENTITY_KIND_MOB, Appearance: "a bone crown"}, {Id: "c2", Held: held(mace)}},
	})
	if !proto.Equal(r.Held, held(sword)) || r.Entities["m1"].GetAppearance() != "a bone crown" || !proto.Equal(r.Entities["c2"].GetHeld(), held(mace)) {
		t.Fatalf("snapshot: self %v, mob %v, c2 %v", r.Held, r.Entities["m1"], r.Entities["c2"])
	}
	cl := r.Clone()
	for _, c := range []struct {
		name string
		ev   *pb.Event_EntityHeld
		self *pb.HeldForms
		c2   *pb.HeldForms
	}{
		{"self swaps", &pb.Event_EntityHeld{EntityHeld: &pb.EntityHeld{Id: "c1", Held: held(mace)}}, held(mace), held(mace)},
		{"another unequips: told empty", &pb.Event_EntityHeld{EntityHeld: &pb.EntityHeld{Id: "c2", Held: &pb.HeldForms{}}}, held(mace), nil},
		{"one out of view: nothing happens", &pb.Event_EntityHeld{EntityHeld: &pb.EntityHeld{Id: "gone", Held: held(sword)}}, held(mace), nil},
	} {
		r.Apply(&pb.Event{Body: c.ev})
		if !proto.Equal(r.Held, c.self) || !proto.Equal(r.Entities["c2"].GetHeld(), c.c2) {
			t.Errorf("%s: self %v, c2 %v; want %v, %v", c.name, r.Held, r.Entities["c2"].GetHeld(), c.self, c.c2)
		}
	}
	if !proto.Equal(cl.Held, held(sword)) {
		t.Errorf("a clone shares the replica's held: %v", cl.Held)
	}
	// An entity that comes into view carries both.
	r.Apply(&pb.Event{Body: &pb.Event_EntityAppeared{EntityAppeared: &pb.EntityAppeared{Entity: &pb.EntityState{Id: "m2", Appearance: "a rusty helm", Held: held(sword)}}}})
	if e := r.Entities["m2"]; e.GetAppearance() != "a rusty helm" || !proto.Equal(e.GetHeld(), held(sword)) {
		t.Errorf("appeared: %v", e)
	}
}
