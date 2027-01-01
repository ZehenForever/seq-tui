// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package agentkit

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync/atomic"

	"google.golang.org/protobuf/reflect/protoreflect"

	pb "github.com/ZehenForever/seq-tui/protocol/seqv1"
)

// Item links. A line of chat or of an NPC's speech carries its links as item parts; a text-only
// client reads the bracketed name in the text, an agent also wants the id.

// LinkedText is a line as an agent reads it: each item link is "[Name](item:id)", the bracketed name followed
// by its item id, the rest as it is said. A line with no item part is text as it was sent.
func LinkedText(text string, parts []*pb.ChatPart) string {
	var b strings.Builder
	linked := false
	for _, p := range parts {
		switch {
		case p.GetItem() != nil:
			linked = true
			fmt.Fprintf(&b, "[%s](item:%s)", p.GetItem().GetName(), p.GetItem().GetId())
		case p.GetCharacter() != nil:
			b.WriteString(p.GetCharacter().GetName())
		default:
			b.WriteString(p.GetText())
		}
	}
	if !linked {
		return text
	}
	return b.String()
}

// ChatLinkedText is a chat line's text with its links shown for an agent (LinkedText).
func ChatLinkedText(m *pb.ChatMessage) string { return LinkedText(m.GetText(), m.GetParts()) }

// DialogueLines are the lines an NPC said, each with its item links shown for an agent (LinkedText).
func DialogueLines(d *pb.Dialogue) []string {
	out := make([]string, len(d.GetLines()))
	for i, l := range d.GetLines() {
		out[i] = l
		if i < len(d.GetLinesParts()) {
			out[i] = LinkedText(l, d.GetLinesParts()[i].GetParts())
		}
	}
	return out
}

// WithLinks adds item links to a chat request (ChatSay and the others): the text holds a placeholder (for
// example "[]") where each link goes, and a link names the item and the code points of the text it replaces.
// The server writes the item's own name there; text typed to look like a link stays plain.
func WithLinks(req SocialRequest, links ...*pb.ItemLink) SocialRequest {
	return func(m *pb.Social) {
		req(m)
		if c := m.GetChat(); c != nil {
			c.Links = links
		}
	}
}

// Link is a link of an item at text[start:end] (code points).
func Link(item string, start, end uint32) *pb.ItemLink {
	return &pb.ItemLink{Item: item, Start: start, End: end}
}

var itemDetailsIDs atomic.Uint64

// ItemDetails asks for an item definition's details by id and waits for the reply: the item as the bags show
// it and the server's comparison with what the character wears. A refusal ("unknown_item", "unavailable") is
// in the reply (Refused), not an error.
func (c *Client) ItemDetails(ctx context.Context, item string) (*pb.ItemDetails, error) {
	id := fmt.Sprintf("d%d", itemDetailsIDs.Add(1))
	c.mu.Lock()
	errs := len(c.errs)
	c.mu.Unlock()
	req := &pb.ItemDetailsRequest{RequestId: id, Item: item}
	if err := c.send(ctx, &pb.ClientMessage{Body: &pb.ClientMessage_ItemDetails{ItemDetails: req}}); err != nil {
		return nil, err
	}
	var rep *pb.ItemDetails
	if err := c.wait(ctx, "the answer to an item details request", false, func() bool {
		rep = c.soc.itemDetails[id]
		return rep != nil || len(c.errs) > errs
	}); err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if rep == nil {
		return nil, fmt.Errorf("item details refused: %v", c.errs[len(c.errs)-1])
	}
	delete(c.soc.itemDetails, id)
	return rep, nil
}

// ItemDetails asks for an item definition's details by id.
func (a *Agent) ItemDetails(ctx context.Context, item string) (*pb.ItemDetails, error) {
	if a.LoggedOut() {
		return nil, ErrLoggedOut
	}
	if closed, _ := a.Client().Closed(); closed {
		if err := a.Reconnect(ctx); err != nil {
			return nil, err
		}
	}
	return a.Client().ItemDetails(ctx, item)
}

// ItemDetailsText is an item's details in words for an agent: its id, name, tier and binding, where it is
// worn, who can wear it, what it adds, what a vendor asks and pays, and the comparison with what the
// character wears (FactText, its pool "mana"). A refused request says why.
func ItemDetailsText(d *pb.ItemDetails) string { return ItemDetailsTextFor(d, "") }

// ItemDetailsTextFor is ItemDetailsText for a character whose pool is pool
// (ResourceWord): the comparison names it.
func ItemDetailsTextFor(d *pb.ItemDetails, pool string) string {
	if r := d.GetRefused(); r != "" {
		switch r {
		case "unknown_item":
			return "no such item: that id names no item."
		}
		return "item details refused: " + r
	}
	it := d.GetItem()
	var b strings.Builder
	b.WriteString(ItemLabel(it, it.GetId()))
	if it.GetSlot() != "" {
		b.WriteString(", worn in " + strings.ReplaceAll(it.GetSlot(), "_", " "))
	}
	if it.GetMinLevel() > 0 {
		fmt.Fprintf(&b, ", level %d", it.GetMinLevel())
	}
	if len(it.GetClasses()) > 0 {
		b.WriteString(", " + strings.Join(it.GetClasses(), "/") + " only")
	}
	var stats []string
	it.GetStats().ProtoReflect().Range(func(f protoreflect.FieldDescriptor, v protoreflect.Value) bool {
		stats = append(stats, fmt.Sprintf("%s %v", strings.ReplaceAll(string(f.Name()), "_", " "), v.Interface()))
		return true
	})
	sort.Strings(stats)
	if len(stats) > 0 {
		b.WriteString("; " + strings.Join(stats, ", "))
	}
	if it.GetPrice() > 0 || it.GetSellPrice() > 0 {
		fmt.Fprintf(&b, "; sold for %d crowns, bought for %d", it.GetPrice(), it.GetSellPrice())
	}
	if t := FactText(d.GetFact(), pool); t != "" {
		b.WriteString("; " + t)
	}
	return b.String()
}
