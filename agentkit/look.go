// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package agentkit

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"

	pb "github.com/ZehenForever/seq-tui/protocol/seqv1"
)

// The look of worn gear in words: the one place an ItemLook, a
// VisibleGear and the forms held become a phrase, used by observe, the event
// log and any other line that says what a figure wears.

// LookWords is one item's look as the words content states: empty where
// unstated. It is also the shape the bridge hands a page.
type LookWords struct {
	Family   string `json:"family,omitempty"`
	Material string `json:"material,omitempty"`
	Colour   string `json:"colour,omitempty"`
	Detail   string `json:"detail,omitempty"`
	Trim     string `json:"trim,omitempty"`
}

// enumWord is the content word of an enum value: LOOK_COLOUR_WARM_GREY is
// "warm_grey"; the unspecified value is "".
func enumWord(name, prefix string, n int32) string {
	if n == 0 {
		return ""
	}
	return strings.ToLower(strings.TrimPrefix(name, prefix))
}

// WordsOf is the words of a look; nil stays nil.
func WordsOf(l *pb.ItemLook) *LookWords {
	if l == nil {
		return nil
	}
	return &LookWords{
		Family:   enumWord(l.GetFamily().String(), "LOOK_FAMILY_", int32(l.GetFamily())),
		Material: enumWord(l.GetMaterial().String(), "LOOK_MATERIAL_", int32(l.GetMaterial())),
		Colour:   enumWord(l.GetColour().String(), "LOOK_COLOUR_", int32(l.GetColour())),
		Detail:   enumWord(l.GetDetail().String(), "LOOK_DETAIL_", int32(l.GetDetail())),
		Trim:     enumWord(l.GetTrim().String(), "LOOK_COLOUR_", int32(l.GetTrim())),
	}
}

// lookDetailsJSON is the one table of look-detail phrases, shipped with
// the bridge as look_details.json so a page reads the same words. Each entry
// gives Worn, the words a worn piece puts before its colour and material, and
// Held, a whole noun phrase that replaces a held item's colour, material and
// family ("" keeps the usual phrase). A worn entry with Whole set is
// the item's whole description: it replaces the colour, material and family
// words rather than leading them.
//
//go:embed look_details.json
var lookDetailsJSON []byte

type lookDetail struct {
	Held string `json:"held"`
	Worn string `json:"worn"`
	// Whole marks Worn as the whole description of a worn item.
	Whole bool `json:"whole,omitempty"`
}

var lookDetails = func() map[string]lookDetail {
	m := map[string]lookDetail{}
	if err := json.Unmarshal(lookDetailsJSON, &m); err != nil {
		panic("agentkit: look_details.json: " + err.Error())
	}
	return m
}()

func spaced(w string) string { return strings.ReplaceAll(w, "_", " ") }

// wornPiece is one worn item in full: "brown hide jerkin", "shoes", "studded
// brown trousers trimmed rust".
func wornPiece(l *pb.ItemLook) string {
	w := WordsOf(l)
	var p []string
	d := lookDetails[w.Detail]
	if d.Worn != "" {
		p = append(p, d.Worn)
	}
	for _, x := range []string{w.Colour, w.Material, w.Family} {
		if x != "" && !d.Whole {
			p = append(p, spaced(x))
		}
	}
	s := strings.Join(p, " ")
	if w.Trim != "" {
		s += " trimmed " + spaced(w.Trim)
	}
	return s
}

// wornSlots are the figure slots in the order a phrase names them.
func wornSlots(g *pb.VisibleGear) []*pb.ItemLook {
	return []*pb.ItemLook{g.GetChest(), g.GetHead(), g.GetLegs(), g.GetHands(), g.GetFeet()}
}

// WornPhrase says what a figure wears. Short names the chest and head by
// family; full names every slot with its material and colour. A figure in plain
// clothes is "plain clothes"; "" when the server did not say (g is nil).
func WornPhrase(g *pb.VisibleGear, full bool) string {
	if g == nil {
		return ""
	}
	var parts []string
	for i, l := range wornSlots(g) {
		switch {
		case l == nil || (!full && i > 1):
		case full:
			parts = append(parts, wornPiece(l))
		default:
			if f := WordsOf(l).Family; f != "" {
				parts = append(parts, spaced(f))
			}
		}
	}
	if len(parts) == 0 {
		return "plain clothes"
	}
	return strings.Join(parts, ", ")
}

func article(w string) string {
	if strings.ContainsRune("aeiou", rune(w[0])) {
		return "an " + w
	}
	return "a " + w
}

// heldPiece is one held item: its family, with the colour and material its
// look states, when it has one ("iron" alone for iron metal); a detail with a
// held phrase of its own says that instead.
func heldPiece(f *pb.ItemForm, l *pb.ItemLook) string {
	var p []string
	if w := WordsOf(l); w != nil {
		if h := lookDetails[w.Detail].Held; h != "" {
			return h
		}
		switch {
		case w.Colour == "iron" && w.Material == "metal":
			p = append(p, "iron")
		default:
			for _, x := range []string{w.Colour, w.Material} {
				if x != "" {
					p = append(p, spaced(x))
				}
			}
		}
	}
	return strings.Join(append(p, f.GetFamily()), " ")
}

// HeldPhrase says what a figure holds: "sword and shield" short, "a sword and
// an iron shield" full, "empty hands" for none.
func HeldPhrase(h *pb.HeldForms, g *pb.VisibleGear, full bool) string {
	var parts []string
	for _, x := range []struct {
		f *pb.ItemForm
		l *pb.ItemLook
	}{{h.GetMain(), g.GetMain()}, {h.GetOff(), g.GetOff()}} {
		switch {
		case x.f == nil:
		case full:
			parts = append(parts, article(heldPiece(x.f, x.l)))
		default:
			parts = append(parts, x.f.GetFamily())
		}
	}
	if len(parts) == 0 {
		return "empty hands"
	}
	return strings.Join(parts, " and ")
}

// LookPhrase is the one phrase for a figure: short, "jerkin, hood; sword and
// shield", or full, "brown hide jerkin, olive cloth hood, brown trousers,
// shoes; holds a sword and a round shield". When the server told no look (g is
// nil) it says only what is held, and nothing when that is unknown too.
func LookPhrase(g *pb.VisibleGear, h *pb.HeldForms, full bool) string {
	if g == nil && h == nil {
		return ""
	}
	held := HeldPhrase(h, g, full)
	if full {
		held = LookHeldClause(h, g)
	}
	if g == nil {
		return held
	}
	return WornPhrase(g, full) + "; " + held + LightClause(g, h)
}

// LightPhrase says the light a figure carries, "" for none: "carries a
// lit torch" for a torch or lantern in the off hand, else the strength and
// colour with where it shows from ("a small warm light at the brow", "a pale
// glow at the throat" for a cold neck charm).
func LightPhrase(g *pb.VisibleGear, h *pb.HeldForms) string {
	l := g.GetLight()
	if l == nil {
		return ""
	}
	switch l.GetOrigin() {
	case "off_hand":
		if f := h.GetOff().GetFamily(); f == "torch" || f == "lantern" {
			return "carries a lit " + f
		}
		return "carries " + article(l.GetStrength()+" "+l.GetColour()+" light")
	case "head":
		return article(l.GetStrength()+" "+l.GetColour()+" light") + " at the brow"
	case "body":
		if l.GetColour() == "cold" {
			return "a pale glow at the throat"
		}
		return "a warm glow at the throat"
	}
	return article(l.GetStrength()+" "+l.GetColour()+" light") + " about it"
}

// LightClause is LightPhrase set after a look, "; " first, or "".
func LightClause(g *pb.VisibleGear, h *pb.HeldForms) string {
	if p := LightPhrase(g, h); p != "" {
		return "; " + p
	}
	return ""
}

// EntityLook is LookPhrase of an entity in view. The full phrase, the one an
// explicit look gives, names the body first, "female; brown hide jerkin,
// ...", and a chosen hair after it, "female, auburn hair, style f3;
// ...": the short phrase of an ambient line never does.
func EntityLook(e *pb.EntityState, full bool) string {
	w := BodyWord(e.GetBodyType())
	if h := HairPhrase(e.GetHairStyle(), e.GetHairColour()); h != "" {
		w = strings.TrimPrefix(w+", "+h, ", ")
	}
	if f := VisagePhrase(e.GetFace(), e.GetSkinTone(), e.GetBeard()); f != "" && full {
		w = strings.TrimPrefix(w+", "+f, ", ")
	}
	return withWord(w, LookPhrase(e.GetVisibleGear(), e.GetHeld(), full), full)
}

// FacePhrase is a chosen face and skin tone in words: "olive skin, face fb",
// "deep skin", "face ma"; "" for the default look (neither chosen).
func FacePhrase(face, skin string) string {
	return VisagePhrase(face, skin, "")
}

// VisagePhrase is FacePhrase with a chosen beard after it: "olive skin, face mb, no
// beard", "beard b3"; "" for the default look (none of the three chosen).
func VisagePhrase(face, skin, beard string) string {
	f := facePhrase(face, skin)
	switch {
	case beard == "":
		return f
	case beard == "none":
		beard = "no beard"
	default:
		beard = "beard " + beard
	}
	return strings.TrimPrefix(f+", "+beard, ", ")
}

func facePhrase(face, skin string) string {
	switch {
	case face == "" && skin == "":
		return ""
	case face == "":
		return skin + " skin"
	case skin == "":
		return "face " + face
	}
	return skin + " skin, face " + face
}

// HairPhrase is a chosen hair in words: "auburn hair, style f3", "dark brown
// hair", "hair style m2"; "" for the default look (neither chosen).
func HairPhrase(style, colour string) string {
	c := strings.ReplaceAll(colour, "_", " ")
	switch {
	case style == "" && c == "":
		return ""
	case style == "":
		return c + " hair"
	case c == "":
		return "hair style " + style
	}
	return c + " hair, style " + style
}

// NPCLook is EntityLook of an NPC in view: the detail of one NPC, whose body its
// content may state.
func NPCLook(n *pb.NpcInfo, full bool) string {
	return withBody(n.GetBodyType(), LookPhrase(n.GetVisibleGear(), n.GetHeld(), full), full)
}

// withBody puts the body's word first in a full look; a body that is
// unspecified names none.
func withBody(b pb.BodyType, look string, full bool) string {
	return withWord(BodyWord(b), look, full)
}

// withWord puts w first in a full look.
func withWord(w, look string, full bool) string {
	switch {
	case !full || w == "":
		return look
	case look == "":
		return w
	}
	return w + "; " + look
}

// BodyWord is the word of a body, "female" or "male"; the unspecified
// value, as a mob or an older server sends, names none.
func BodyWord(b pb.BodyType) string {
	switch b {
	case pb.BodyType_BODY_TYPE_MALE:
		return "male"
	case pb.BodyType_BODY_TYPE_FEMALE:
		return "female"
	}
	return ""
}

// ParseBody is the body a word names ("female" or "male", ignoring case and
// spaces); "" is the unspecified body, which the server answers with its
// default. A word that names no body is an error.
func ParseBody(w string) (pb.BodyType, error) {
	switch strings.ToLower(strings.TrimSpace(w)) {
	case "":
		return pb.BodyType_BODY_TYPE_UNSPECIFIED, nil
	case "male":
		return pb.BodyType_BODY_TYPE_MALE, nil
	case "female":
		return pb.BodyType_BODY_TYPE_FEMALE, nil
	}
	return pb.BodyType_BODY_TYPE_UNSPECIFIED, fmt.Errorf("no such body %q: female or male", w)
}

// LookHeldClause is the held half of a full phrase: "holds a sword" or "empty
// hands".
func LookHeldClause(h *pb.HeldForms, g *pb.VisibleGear) string {
	held := HeldPhrase(h, g, true)
	if held == "empty hands" {
		return held
	}
	return "holds " + held
}

// StartsWith is a class's starting gear in words, from the welcome's
// class menu: "Starts with: Worn Dirk, Sooty Jerkin", the worn items then the
// bags'. "" for a class that starts with nothing, or a server that predates it.
func StartsWith(c *pb.ClassInfo) string {
	var names []string
	for _, si := range c.GetStartItems() {
		names = append(names, si.GetName())
	}
	if len(names) == 0 {
		return ""
	}
	return "Starts with: " + strings.Join(names, ", ")
}
