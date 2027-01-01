// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package agentkit

import (
	"testing"

	pb "github.com/ZehenForever/seq-tui/protocol/seqv1"
)

// The replica keeps the character's Rekindling record from the snapshot and its current preview
// from the events: a preview until a confirm, a cancel or its lapse; another character's changes nothing.
func TestReplicaKeepsTheRekindlingPreview(t *testing.T) {
	r := NewReplica(&pb.Snapshot{Space: "thornwick", Self: &pb.SelfState{Entity: &pb.EntityState{Id: "gwen"},
		Rekindle: &pb.RekindleInfo{Count: 1, Title: "the Rekindled", Locked: true, Purse: 40}}})
	if k := r.Rekindle; k.GetCount() != 1 || !k.GetLocked() || r.RekindlePreview != nil {
		t.Fatalf("from the snapshot: %+v %+v", k, r.RekindlePreview)
	}
	ev := func(actor, kind string) *pb.Event {
		return &pb.Event{Body: &pb.Event_Rekindle{Rekindle: &pb.RekindleEvent{Actor: actor, Npc: "binder", Kind: kind, Preview: &pb.RekindlePreviewInfo{Token: "t1"}}}}
	}
	r.Apply(ev("hal", "preview"))
	if r.RekindlePreview != nil {
		t.Fatal("another character's preview was kept")
	}
	for _, end := range []string{"confirm", "cancel", "expired"} {
		r.Apply(ev("gwen", "preview"))
		if r.RekindlePreview.GetPreview().GetToken() != "t1" || r.Clone().RekindlePreview == nil {
			t.Fatalf("the preview: %+v", r.RekindlePreview)
		}
		r.Apply(ev("gwen", "eligible"))
		if r.RekindlePreview == nil {
			t.Fatal("an eligible event ended the preview")
		}
		r.Apply(ev("gwen", end))
		if r.RekindlePreview != nil {
			t.Errorf("a %s left the preview", end)
		}
	}
}

// The replica keeps the character's current boon preview from the events: until the ember is
// spent, the preview is cancelled or lapses, or the character Rekindles; a Rekindling preview's end leaves
// it, and the record's rewards come from the snapshot.
func TestReplicaKeepsTheBoonPreview(t *testing.T) {
	r := NewReplica(&pb.Snapshot{Space: "thornwick", Self: &pb.SelfState{Entity: &pb.EntityState{Id: "gwen"},
		Rekindle: &pb.RekindleInfo{Count: 2, Embers: 2, Spent: 1, Vows: []*pb.VowInfo{{Id: "alone", Broken: true}}}}})
	if ls := RekindleLines(r.Rekindle); len(ls) != 2 || ls[1] != "vows: alone (broken)" {
		t.Fatalf("the record in words: %q", ls)
	}
	ev := func(kind string) *pb.Event {
		return &pb.Event{Body: &pb.Event_Rekindle{Rekindle: &pb.RekindleEvent{Actor: "gwen", Npc: "binder", Kind: kind, Boon: "vigor", BoonPreview: &pb.BoonPreviewInfo{Token: "b1"}}}}
	}
	for _, end := range []string{"ember_spent", "boon_cancel", "boon_expired", "confirm"} {
		r.Apply(ev("boon_preview"))
		r.Apply(ev("cancel")) // a Rekindling preview's end
		if r.BoonPreview.GetBoonPreview().GetToken() != "b1" || r.Clone().BoonPreview == nil {
			t.Fatalf("the boon preview: %+v", r.BoonPreview)
		}
		r.Apply(ev(end))
		if r.BoonPreview != nil {
			t.Errorf("a %s left the boon preview", end)
		}
	}
}

// The replica follows the character's public_rekindling from the event that answers it, the record
// replaced and never edited; the record's words say when it is off.
func TestReplicaFollowsPublicRekindling(t *testing.T) {
	r := NewReplica(&pb.Snapshot{Space: "thornwick", Self: &pb.SelfState{Entity: &pb.EntityState{Id: "gwen"}, Rekindle: &pb.RekindleInfo{Count: 1}}})
	before := r.Rekindle
	ev := func(on bool) *pb.Event {
		return &pb.Event{Body: &pb.Event_Rekindle{Rekindle: &pb.RekindleEvent{Actor: "gwen", Kind: "public_rekindling", PublicRekindling: on}}}
	}
	r.Apply(ev(false))
	if !r.Rekindle.GetPrivate() || r.Rekindle.GetCount() != 1 || before.GetPrivate() {
		t.Fatalf("off: %+v (before %+v)", r.Rekindle, before)
	}
	if ls := RekindleLines(r.Rekindle); len(ls) != 1 {
		t.Errorf("off in words: %q", ls)
	}
	r.Apply(ev(true))
	if r.Rekindle.GetPrivate() {
		t.Error("on again")
	}
}

// A news line of the world is kept apart from a game master's announcement, and the Roll read at its board
// is kept as the last one received.
func TestNewsAndTheRollAreKept(t *testing.T) {
	var s socialState
	s.apply(&pb.ServerMessage{Body: &pb.ServerMessage_Announcement{Announcement: &pb.Announcement{Text: "restart"}}})
	s.apply(&pb.ServerMessage{Body: &pb.ServerMessage_Announcement{Announcement: &pb.Announcement{Kind: "news", Text: "Aria has Rekindled (2)."}}})
	s.apply(&pb.ServerMessage{Body: &pb.ServerMessage_Roll{Roll: &pb.RollBoard{Npc: "roll", Text: "The Roll"}}})
	if len(s.announcements) != 1 || len(s.news) != 1 || s.news[0] != "Aria has Rekindled (2)." || s.roll.GetText() != "The Roll" || s.rolls != 1 {
		t.Errorf("announcements %q, news %q, roll %v (%d)", s.announcements, s.news, s.roll, s.rolls)
	}
}

// A snapshot that arrives after a boon or Echo preview leaves both previews (and the Rekindling's) standing:
// the snapshot carries none of them, and the confirms read them from the view.
func TestASnapshotKeepsThePreviews(t *testing.T) {
	c := &Client{}
	snap := &pb.Snapshot{Space: "thornwick", Self: &pb.SelfState{Entity: &pb.EntityState{Id: "gwen"}}}
	c.onSnapshot(snap)
	for i, k := range []*pb.RekindleEvent{
		{Actor: "gwen", Kind: "boon_preview", Boon: "focus", BoonPreview: &pb.BoonPreviewInfo{Token: "b1"}},
		{Actor: "gwen", Kind: "echo_preview", EchoClass: "druid", EchoAbility: "druid-thorn-bolt", EchoPreview: &pb.EchoPreviewInfo{Token: "e1"}},
		{Actor: "gwen", Kind: "preview", Preview: &pb.RekindlePreviewInfo{Token: "r1"}},
	} {
		c.onEvent(&pb.Event{Seq: uint64(i + 1), Body: &pb.Event_Rekindle{Rekindle: k}})
	}
	c.onSnapshot(snap)
	r := c.replica
	if r.BoonPreview.GetBoonPreview().GetToken() != "b1" || r.EchoPreview.GetEchoPreview().GetToken() != "e1" || r.RekindlePreview.GetPreview().GetToken() != "r1" {
		t.Errorf("after the snapshot: boon %v, echo %v, rekindle %v", r.BoonPreview, r.EchoPreview, r.RekindlePreview)
	}
}
