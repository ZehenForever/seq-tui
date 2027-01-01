// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package agentkit

import (
	"strings"
	"testing"

	pb "github.com/ZehenForever/seq-tui/protocol/seqv1"
)

// The replica keeps the place and the hints, and the event
// lines use the server's words.

func TestReplicaKeepsThePlaceAndTheHints(t *testing.T) {
	r := NewReplica(&pb.Snapshot{Seq: 5, Space: "thornwick", Self: &pb.SelfState{
		Entity: &pb.EntityState{Id: "c1", Pos: &pb.Pos{}}, Stats: &pb.Stats{}, Place: "Hawthorn Square",
		Hints: []*pb.Hint{{Kind: "objective", Id: "greeter", Label: "Talk to Tamsin Hale"}}}})
	if r.Place != "Hawthorn Square" || len(r.Hints) != 1 || r.Hints[0].GetId() != "greeter" {
		t.Fatalf("snapshot: %q %v", r.Place, r.Hints)
	}
	r.Apply(&pb.Event{Seq: 6, Body: &pb.Event_PlaceChanged{PlaceChanged: &pb.PlaceChanged{Actor: "c1", Place: "Trainers' Lane"}}})
	r.Apply(&pb.Event{Seq: 7, Body: &pb.Event_ObjectiveHints{ObjectiveHints: &pb.ObjectiveHints{Actor: "c1", Hints: []*pb.Hint{{Kind: "objective", Id: "trainer"}}}}})
	if r.Place != "Trainers' Lane" || len(r.Hints) != 1 || r.Hints[0].GetId() != "trainer" {
		t.Errorf("events: %q %v", r.Place, r.Hints)
	}
	r.Apply(&pb.Event{Seq: 8, Body: &pb.Event_PlaceChanged{PlaceChanged: &pb.PlaceChanged{Actor: "someone-else", Place: "Elsewhere"}}})
	if r.Place != "Trainers' Lane" {
		t.Error("another character's place changed ours")
	}
	if c := r.Clone(); len(c.Hints) != 1 || c.Hints[0] == r.Hints[0] {
		t.Error("the clone shares the hints")
	}
}

func TestEventLinesUseTheServersWords(t *testing.T) {
	denied := &pb.Event{Seq: 3, Text: "You're too far away to talk to Captain Rhosyn Hart", Body: &pb.Event_Denied{Denied: &pb.Denied{
		Intent: "talk", Target: "captain", Reason: "out_of_range", Actor: "c1", Text: "You're too far away to talk to Captain Rhosyn Hart"}}}
	d := DescribeEvent(denied)
	if !strings.Contains(d, "too far away to talk to Captain Rhosyn Hart") || !strings.Contains(d, "(reason: out_of_range)") {
		t.Errorf("denied: %s", d)
	}
	respawn := &pb.Event{Seq: 4, Text: "You return to life in Hawthorn Square", Body: &pb.Event_Respawned{Respawned: &pb.Respawned{
		Actor: "c1", Pos: &pb.Pos{X: 12000, Y: 150000}, Hp: 100, Place: "Hawthorn Square"}}}
	if d := DescribeEvent(respawn); !strings.Contains(d, "You return to life in Hawthorn Square") {
		t.Errorf("respawned: %s", d)
	}
	for _, e := range []*pb.Event{
		{Seq: 5, Text: "You enter Trainers' Lane", Body: &pb.Event_PlaceChanged{PlaceChanged: &pb.PlaceChanged{Actor: "c1", Place: "Trainers' Lane"}}},
		{Seq: 6, Text: "You reached level 2! Health 100 → 120", Body: &pb.Event_LevelUp{LevelUp: &pb.LevelUp{Actor: "c1", Level: 2}}},
		{Seq: 7, Text: "You handed in the contract X", Body: &pb.Event_HandIn{HandIn: &pb.HandIn{Actor: "c1", Name: "X"}}},
		{Seq: 8, Text: "Objective: Talk to Tamsin Hale", Body: &pb.Event_ObjectiveHints{ObjectiveHints: &pb.ObjectiveHints{Actor: "c1"}}},
	} {
		if d := DescribeEvent(e); !strings.Contains(d, e.GetText()) || strings.Contains(d, "does not know") {
			t.Errorf("%s: %s", EventKind(e), d)
		}
		if !Involves(e, "c1") {
			t.Errorf("%s does not involve its character", EventKind(e))
		}
	}
}
