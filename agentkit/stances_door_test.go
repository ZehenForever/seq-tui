// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package agentkit

import (
	"testing"

	pb "github.com/ZehenForever/seq-tui/protocol/seqv1"
)

// A character on a stance follows its leader through a door.

func TestAStanceFollowsItsLeaderThroughADoor(t *testing.T) {
	r, st := stanceRig()
	st.Name = "follow"
	r.Map = &pb.ZoneMap{Space: r.Space, Doors: []*pb.Door{
		{Id: "far-gate", Kind: pb.DoorKind_DOOR_KIND_ZONE_LINE, Pos: &pb.Pos{X: -60000, Y: 0}},
		{Id: "gate", Kind: pb.DoorKind_DOOR_KIND_ZONE_LINE, Pos: &pb.Pos{X: -2000, Y: 0}}}}
	st.Next(r) // the leader is seen, at (0,0), beside the gate
	delete(r.Entities, "c1")

	ins := st.Next(r)
	var m pb.Intent
	if len(ins) != 1 {
		t.Fatalf("the leader left by the gate and the stance sent %v, want a move to it", describe(ins))
	}
	ins[0](&m)
	if m.GetMove().GetDestination().GetX() != -2000 {
		t.Fatalf("it walks to %v, not to the gate it saw its leader leave by", m.GetMove())
	}
	if again := st.Next(r); len(again) != 0 {
		t.Errorf("it sent %d more orders while the walk stands", len(again))
	}

	// within reach of the gate it uses it
	r.Pos.X = -1000
	ins = st.Next(r)
	var d pb.Intent
	if len(ins) != 1 {
		t.Fatalf("at the gate the stance sent %v, want use_door", describe(ins))
	}
	ins[0](&d)
	if d.GetUseDoor().GetDoor() != "gate" {
		t.Errorf("it sent %v, want use_door gate", &d)
	}

	// in the new space it starts over: no leader seen, nothing to chase
	r.Space = "thornwick"
	r.Map = nil
	if got := st.Next(r); len(got) != 0 {
		t.Errorf("in the new space, without its leader, it sent %v", describe(got))
	}
}

func TestAStanceDoesNotChaseALeaderThatLeftAwayFromAnyDoor(t *testing.T) {
	r, st := stanceRig()
	st.Name = "follow"
	r.Map = &pb.ZoneMap{Space: r.Space, Doors: []*pb.Door{{Id: "far-gate", Kind: pb.DoorKind_DOOR_KIND_ZONE_LINE, Pos: &pb.Pos{X: -60000, Y: 0}}}}
	st.Next(r)
	delete(r.Entities, "c1")
	if got := st.Next(r); len(got) != 0 {
		t.Errorf("a leader gone with no door near sent the stance off: %v", describe(got))
	}
}

func TestAStancePlanHoldsTheDoorAsItsMovement(t *testing.T) {
	steps := PlanSteps([]Intent{UseDoor("gate")})
	if len(steps) != 1 {
		t.Fatalf("a door became %d steps", len(steps))
	}
	var p pb.PlanStep
	steps[0](&p)
	if p.GetUseDoor().GetDoor() != "gate" {
		t.Errorf("step %v", &p)
	}
	if got := PlanSteps([]Intent{MoveTo(1, 2), UseDoor("gate")}); len(got) != 1 {
		t.Errorf("a plan holds one movement, got %d steps", len(got))
	}
}
