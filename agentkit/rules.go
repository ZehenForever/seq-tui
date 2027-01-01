// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package agentkit

import (
	"fmt"
	"sort"
	"strings"

	pb "github.com/ZehenForever/seq-tui/protocol/seqv1"
)

// The published party-size rules. The zone map lists each instance
// preset with its per-size factors and its group tier, so an agent or a client
// can read the rules before it opens an instance. There is no composition
// scaling: the party's size sets the factor, and distinct players (accounts,
// not characters) set the group tier.

// PartyRules describes how the preset's difficulty follows the party's size and
// what its group tier needs, one line each. It is empty for a preset with
// neither.
func PartyRules(p *pb.InstancePreset) []string {
	var out []string
	rules := append([]*pb.PartySizeRule(nil), p.GetPartySize()...)
	sort.Slice(rules, func(i, j int) bool { return rules[i].GetSize() < rules[j].GetSize() })
	for _, r := range rules {
		var parts []string
		for _, f := range []struct {
			name string
			pct  int64
		}{{"mobs", r.GetMobPct()}, {"mob health", r.GetMobHpPct()}, {"mob damage", r.GetMobDamagePct()}} {
			if f.pct != 0 && f.pct != 100 {
				parts = append(parts, fmt.Sprintf("%s at %d%%", f.name, f.pct))
			}
		}
		if len(parts) == 0 {
			parts = append(parts, "as the tier sets them")
		}
		out = append(out, fmt.Sprintf("party of %d: %s", r.GetSize(), strings.Join(parts, ", ")))
	}
	if g := p.GetGroupTier(); g != nil {
		s := fmt.Sprintf("group tier %q: %d or more players (distinct accounts, not characters)", g.GetName(), g.GetMinPlayers())
		if g.GetBonus() != "" {
			s += fmt.Sprintf("; each player earns one %s for the tier's marked encounter (its boss), usable on either character", g.GetBonus())
		}
		out = append(out, s)
	}
	return out
}
