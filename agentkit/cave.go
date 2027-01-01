// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package agentkit

import (
	"fmt"
	"sort"
	"strings"

	pb "github.com/ZehenForever/seq-tui/protocol/seqv1"
)

// CaveWords is a cave area's look in words: what
// the place at pos is, from the first floor or rock area of the map that holds
// pos and has a cave look. A text client has no meshes, so this is its look;
// it is "" for a place that has none. The look is the same one every client
// gets, its note included.
func CaveWords(m *pb.ZoneMap, pos *pb.Pos) string {
	for _, a := range m.GetAreas() {
		c := a.GetLook().GetCave()
		if c == nil || pos == nil || !polyHolds(a.GetPoly(), pos) {
			continue
		}
		var parts []string
		if c.GetFormation() != "" || c.GetRock() != "" {
			parts = append(parts, strings.TrimSpace(c.GetFormation()+" "+c.GetRock()+" "+c.GetShape()))
		}
		if c.GetSurface() != "" {
			parts = append(parts, c.GetSurface()+" floor")
		}
		if c.GetWear() != "" {
			parts = append(parts, c.GetWear())
		}
		if n := a.GetLook().GetNote(); n != "" {
			parts = append(parts, n)
		}
		out, kinds := strings.Join(parts, ", "), propKinds(c.GetProps())
		switch {
		case out == "" && kinds == "":
			return ""
		case out == "": // an outdoor area's props, with no words of the place
			return "Here: " + kinds + "."
		case kinds != "":
			out += ". Here: " + kinds
		}
		return "The place: " + out + "."
	}
	return ""
}

// propKinds lists the kinds of props, each once with its count, in name order.
func propKinds(ps []*pb.CaveProp) string {
	n := map[string]int{}
	for _, p := range ps {
		n[p.GetKind()]++
	}
	var kinds []string
	for k := range n {
		kinds = append(kinds, k)
	}
	sort.Strings(kinds)
	for i, k := range kinds {
		if n[k] > 1 {
			kinds[i] = fmt.Sprintf("%s x%d", k, n[k])
		}
	}
	return strings.Join(kinds, ", ")
}

// polyHolds reports whether the polygon holds p (even-odd).
func polyHolds(poly []*pb.Pos, p *pb.Pos) bool {
	in := false
	for i, j := 0, len(poly)-1; i < len(poly); j, i = i, i+1 {
		a, b := poly[i], poly[j]
		if (a.GetY() > p.GetY()) != (b.GetY() > p.GetY()) &&
			float64(p.GetX()) < float64(b.GetX()-a.GetX())*float64(p.GetY()-a.GetY())/float64(b.GetY()-a.GetY())+float64(a.GetX()) {
			in = !in
		}
	}
	return in
}
