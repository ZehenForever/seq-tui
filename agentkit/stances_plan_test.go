// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package agentkit

import (
	"testing"

	pb "github.com/ZehenForever/seq-tui/protocol/seqv1"
)

func describeSteps(steps []Step) []string {
	var out []string
	for _, st := range steps {
		p := &pb.PlanStep{}
		st(p)
		switch b := p.GetBody().(type) {
		case *pb.PlanStep_Move:
			out = append(out, "move")
		case *pb.PlanStep_Stop:
			out = append(out, "stop")
		case *pb.PlanStep_Target:
			out = append(out, "target "+b.Target.GetTarget())
		case *pb.PlanStep_Attack:
			out = append(out, "attack")
		case *pb.PlanStep_UseAbility:
			out = append(out, "ability "+string(rune('0'+b.UseAbility.GetSlot()))+" "+b.UseAbility.GetTarget())
		}
	}
	return out
}

// A stance in a turn-based instance plays the plan it would have sent.
func TestStanceMakesAPlanOfWhatItWouldSend(t *testing.T) {
	r, s := stanceRig()
	s.Name = "assist"
	if got := describeSteps(s.RoundPlan(r)); !eq(got, []string{"target mob-1", "ability 1 mob-1"}) {
		t.Errorf("assist, in reach of the leader's target: %v", got)
	}
	r, s = stanceRig()
	s.Name = "follow"
	r.Target = "mob-1"
	if got := describeSteps(s.RoundPlan(r)); !eq(got, []string{"target ", "move"}) {
		t.Errorf("follow, 10 m from the leader: %v", got)
	}
	// A plan holds one movement and one action: the rest are dropped.
	more := PlanSteps([]Intent{MoveTo(1, 1), MoveTo(2, 2), UseAbility(1, "m"), Attack(true), Stop()})
	if got := describeSteps(more); !eq(got, []string{"move", "ability 1 m", "stop"}) {
		t.Errorf("a plan of two movements and two actions: %v", got)
	}
}
