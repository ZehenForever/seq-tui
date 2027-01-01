// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package agentkit

import (
	"testing"

	pb "github.com/ZehenForever/seq-tui/protocol/seqv1"
)

func TestLinkedTextAndDialogueLines(t *testing.T) {
	t.Parallel()
	txt := func(s string) *pb.ChatPart { return &pb.ChatPart{Body: &pb.ChatPart_Text{Text: s}} }
	item := &pb.ChatPart{Body: &pb.ChatPart_Item{Item: &pb.ItemRef{Id: "hearth-draught", Name: "Hearth Draught"}}}
	who := &pb.ChatPart{Body: &pb.ChatPart_Character{Character: &pb.CharacterRef{Id: "bram", Name: "Bram"}}}
	for _, c := range []struct {
		name, text string
		parts      []*pb.ChatPart
		want       string
	}{
		{"no parts", "hello", nil, "hello"},
		{"no item: as sent", "hi Bram", []*pb.ChatPart{txt("hi "), who}, "hi Bram"},
		{"an item shows its id", "try [Hearth Draught] now", []*pb.ChatPart{txt("try "), item, txt(" now")}, "try [Hearth Draught](item:hearth-draught) now"},
		{"a name beside an item", "Bram [Hearth Draught]", []*pb.ChatPart{who, txt(" "), item}, "Bram [Hearth Draught](item:hearth-draught)"},
	} {
		if got := LinkedText(c.text, c.parts); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	d := &pb.Dialogue{Lines: []string{"Plain.", "Try [Hearth Draught]."}, LinesParts: []*pb.LineParts{{Parts: []*pb.ChatPart{txt("Plain.")}}, {Parts: []*pb.ChatPart{txt("Try "), item, txt(".")}}}}
	if got := DialogueLines(d); got[0] != "Plain." || got[1] != "Try [Hearth Draught](item:hearth-draught)." {
		t.Errorf("dialogue lines: %q", got)
	}
	if got := DialogueLines(&pb.Dialogue{Lines: []string{"a"}}); len(got) != 1 || got[0] != "a" {
		t.Errorf("a dialogue with no parts: %q", got)
	}
}
