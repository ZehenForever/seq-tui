// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package screen

import (
	"fmt"
	"strings"

	"github.com/ZehenForever/seq-tui/model"
	pb "github.com/ZehenForever/seq-tui/protocol/seqv1"
)

// Playing together (M9): the chat panel, the Party panel, the invitation
// prompt, the command line, and the Social screen with the chat scrollback, the
// who list and the friends list. The screen shows what the server said and
// decides nothing.

// Line is the command line, open while the player types a chat line or a
// command; nil when closed.
type Line struct {
	Text string
	// Channel is what plain text is sent as (say, party or tell, to Target) and
	// Prompt says so; text that starts with a slash is a command, whatever it is.
	Channel, Target string
	// Links are the items put in the text, in the order they stand in it.
	// Each is written "[Name]" in the text; what is sent is the item's id and where.
	Links []LineLink
}

// LineLink is an item linked into the chat line: its id and the name written
// in brackets in the text.
type LineLink struct{ Item, Name string }

// The tabs of the Social screen.
const (
	TabChat = iota
	TabWho
	TabFriends
	tabs
)

var tabNames = [tabs]string{"Chat", "Who", "Friends"}

// SocialUI is the Social screen, nil when closed. Scroll is how many lines the
// chat is scrolled back; Sel the row chosen on the who and friends lists. Who is
// the last answer to a who request, and WhoFilter says what was asked.
type SocialUI struct {
	Tab, Scroll, Sel int
	Who              []*pb.WhoEntry
	WhoAsked         bool
	WhoFilter        string
	// WhoZone is the zone the answer counted (the query's, else the asker's
	// own) and WhoCount the server's count of it (WhoList.zone_count).
	WhoZone  string
	WhoCount uint32
	// WhoZoneAsked: the query named the zone, so a count of 0 is said too.
	WhoZoneAsked bool
}

// NextTab moves to the next tab.
func (s *SocialUI) NextTab() { s.Tab, s.Sel = (s.Tab+1)%tabs, 0 }

// PartyKeys is how many of the party's other members have a key: F2 to F6.
const PartyKeys = 5

// PartyKey is the key name of the n-th other member (0 is F2).
func PartyKey(n int) string { return fmt.Sprintf("F%d", n+2) }

// partyPanel is the Party panel: the party's other members with their key (F2
// to F6), health, mana, level and, in another zone, the zone. It is nil outside
// a party. owner says, line by line, whose line it is (Name "" for none), for a
// click on it to target them.
func partyPanel(m *model.Model, iw int, st Styler) *panel {
	slots := slotRows(m, iw, st)
	if !m.InParty() && len(slots) == 0 {
		return nil
	}
	rows := slots
	owner := make([]PartyHit, len(slots))
	add := func(own PartyHit, rs ...string) {
		for _, r := range rs {
			rows, owner = append(rows, r), append(owner, own)
		}
	}
	n := 0
	for _, mt := range m.Mates() {
		if mt.Me {
			continue
		}
		own := PartyHit{Name: mt.Name, ID: mt.ID}
		key := "   "
		if n < PartyKeys {
			key = PartyKey(n) + " "
		}
		n++
		mark := " "
		if mt.Leader {
			mark = "*"
		}
		head := fmt.Sprintf(" %s%s%s", key, mark, model.Titled(mt.Name, mt.Title)) + m.ControlNote(mt.Control) + statusTag(mt.Status)
		if mt.Level > 0 {
			head += fmt.Sprintf("  Lv %d", mt.Level)
		}
		if !mt.Online {
			add(own, st.Dim(fit(head+"  away", iw)))
			continue
		}
		if mt.Elsewhere {
			head += "  " + mt.Zone
		}
		head = fit(head, iw)
		if mt.Dead {
			add(own, head, st.Red(fit("   DEAD", iw)))
			continue
		}
		hp := fmt.Sprintf("   HP %d/%d ", mt.HP, mt.MaxHP)
		mp := ""
		if mt.MaxMana > 0 {
			mp = fmt.Sprintf(" %s %d/%d", poolWord(mt.Resource, true), mt.Mana, mt.MaxMana)
			if iw-width(hp)-width(mp)-1 < minPoolBar {
				mp = fmt.Sprintf(" %s %d/%d", poolWord(mt.Resource, false), mt.Mana, mt.MaxMana)
			}
		}
		line := hp + bar(mt.HP, mt.MaxHP, max(min(iw-width(hp)-width(mp)-1, 8), 0)) + mp
		row := fit(line, iw)
		if mt.MaxHP > 0 && mt.HP*4 <= mt.MaxHP {
			row = st.Red(row)
		}
		add(own, head, row)
	}
	if len(rows) == 0 {
		rows = append(rows, st.Dim(fit(" just you so far", iw)))
		owner = append(owner, PartyHit{})
	}
	title := "Party, led by " + m.Social.Party.GetLeader()
	switch {
	case !m.InParty():
		title = "Party slots"
	case m.IsLeader():
		title = "Party, you lead"
	}
	return &panel{title, rows, owner}
}

// inviteBanner is the one-row prompt for a party invitation waiting for an
// answer, "" when there is none.
func inviteBanner(m *model.Model, w int, st Styler) string {
	inv := m.Social.Invite
	if inv == nil {
		return ""
	}
	return st.Reverse(st.Bold(fit(fmt.Sprintf(" PARTY INVITE  %s invites you to a party.  Y accept  N decline", inv.From), w)))
}

// bannerRows is the most rows a server message takes at the top of the screen.
const bannerRows = 3

// serverBanner is a server message as banner rows, led by tag: wrapped to w and
// cut at bannerRows (the log keeps an announcement whole), in bold reverse so it
// cannot be missed.
func serverBanner(tag, text string, w int, st Styler) []string {
	lines := wrap(clean(tag+"  "+text), max(w-2, 8))
	if len(lines) > bannerRows {
		lines = lines[:bannerRows]
		lines[bannerRows-1] = strings.TrimRight(lines[bannerRows-1], " ") + "…"
	}
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		out = append(out, st.Reverse(st.Bold(fit(" "+l, w))))
	}
	return out
}

// announceBanner is the server announcement on show, nil when there is none.
func announceBanner(m *model.Model, w int, st Styler) []string {
	if m.Banner == nil {
		return nil
	}
	return serverBanner("SERVER", m.Banner.Text, w, st)
}

// cutBanner is the server's own words for a connection it ended or a login it
// refused, while the client is off the server; nil otherwise.
func cutBanner(v View, w int, st Styler) []string {
	if v.Cut == "" || v.Conn != ConnReconnecting {
		return nil
	}
	return serverBanner("DISCONNECTED", v.Cut+" The client keeps trying to reconnect; Q quits.", w, st)
}

// lineRow is the command line, drawn in the place of the status line: the
// channel it will send on, the text and the keys.
func lineRow(l *Line, w int, st Styler) string {
	hint := "Enter send  Tab channel  Esc cancel"
	prompt := " " + l.Prompt()
	text := prompt + l.Text + "_"
	r := []rune(clean(text))
	if room := w - width(hint) - 2; len(r) > room && room > 4 {
		text = prompt + "…" + string(r[len(r)-(room-width(prompt)):])
		if width(text) > room {
			text = "…" + string(r[len(r)-room+1:])
		}
	}
	if width(text)+1+width(hint) <= w {
		return st.Reverse(fit(fit(text, w-width(hint)-1)+" "+hint, w))
	}
	return st.Reverse(fit(text, w))
}

// socialScreenLines is the Social screen: a row of tabs and the tab's list.
func socialScreenLines(m *model.Model, ui *SocialUI, w, h int, st Styler) []string {
	var tabsRow []string
	for i, n := range tabNames {
		if i == ui.Tab {
			n = "[" + n + "]"
		} else {
			n = " " + n + " "
		}
		tabsRow = append(tabsRow, n)
	}
	rows := []string{fit(" "+strings.Join(tabsRow, " ")+"   Tab switches, Esc closes, / types", w), fit("", w)}
	body := h - len(rows) - 1
	switch ui.Tab {
	case TabChat:
		all := chatRowsOf(m, w, st)
		ui.Scroll = max(min(ui.Scroll, len(all)-body), 0)
		end := len(all) - ui.Scroll
		start := max(end-body, 0)
		rows = append(rows, pad(all[start:end], w, body)...)
		hint := " Up / Down, PgUp / PgDn scroll"
		if ui.Scroll > 0 {
			hint = fmt.Sprintf(" scrolled back %d lines: End goes to the newest", ui.Scroll)
		}
		if len(all) == 0 {
			hint = " nobody has said anything yet: / then a line says it; /p party, /tell name text"
		}
		rows = append(rows, st.Dim(fit(hint, w)))
	case TabWho:
		rows = append(rows, whoRows(m, ui, w, body, st)...)
		rows = append(rows, st.Dim(fit(" I invite  F add friend  R ask again | /who zone=NAME class=ID 3-7", w)))
	case TabFriends:
		rows = append(rows, friendRows(m, ui, w, body, st)...)
		rows = append(rows, st.Dim(fit(" I invite  D remove  R ask again | /friend add NAME", w)))
	}
	return rows
}

func tableRows(head string, lines []string, sel, w, h int, empty string, st Styler) []string {
	rows := []string{st.Bold(fit(head, w))}
	if len(lines) == 0 {
		rows = append(rows, st.Dim(fit(" "+empty, w)))
		return pad(rows, w, h)
	}
	room := h - 1
	start := 0
	if sel >= room {
		start = sel - room + 1
	}
	for i := start; i < len(lines) && len(rows) < h; i++ {
		mark := "  "
		line := fit(mark+lines[i], w)
		if i == sel {
			line = st.Reverse(fit("> "+lines[i], w))
		}
		rows = append(rows, line)
	}
	return pad(rows, w, h)
}

func whoRows(m *model.Model, ui *SocialUI, w, h int, st Styler) []string {
	var lines []string
	nw := 16 // the name column grows for a title beside a name, up to a third of the width
	for _, e := range ui.Who {
		nw = max(nw, min(len([]rune(model.Titled(e.GetName(), e.GetTitle()))), max(w/3, 16)))
	}
	for _, e := range ui.Who {
		zone := e.GetZone()
		if zone == "" {
			zone = "(hidden)"
		}
		name := fit(model.Titled(e.GetName(), e.GetTitle()), nw)
		lines = append(lines, fmt.Sprintf("%s %-10s %3d  %s%s", name, e.GetClassId(), e.GetLevel(), zone, m.ControlNote(e.GetControl())+statusTag(e.GetStatus())+afkWho(e)+hiddenWho(e)))
	}
	ui.Sel = max(min(ui.Sel, len(lines)-1), 0)
	head := fmt.Sprintf("  %-*s %-10s %3s  %s", nw, "Name", "Class", "Lv", "Zone")
	if ui.WhoFilter != "" {
		head += "   (" + ui.WhoFilter + ")"
	}
	empty := "press R to ask who is online"
	if ui.WhoAsked {
		empty = "nobody matches"
		if h >= 3 {
			title := st.Bold(fit(" "+model.WhoTitle(len(ui.Who), ui.WhoCount, ui.WhoZone, ui.WhoZoneAsked), w))
			return append([]string{title}, tableRows(head, lines, ui.Sel, w, h-1, empty, st)...)
		}
	}
	return tableRows(head, lines, ui.Sel, w, h, empty, st)
}

func friendRows(m *model.Model, ui *SocialUI, w, h int, st Styler) []string {
	var lines []string
	for _, f := range m.Social.Friends {
		state := "offline"
		if f.GetOnline() {
			state = "online"
			if f.GetZone() != "" {
				state += ", " + f.GetZone()
			} else {
				state += " (zone hidden)"
			}
		}
		lines = append(lines, fmt.Sprintf("%-16s %s", f.GetName(), state))
	}
	ui.Sel = max(min(ui.Sel, len(lines)-1), 0)
	empty := "no friends yet: /friend add NAME"
	if !m.Social.HasFriends {
		empty = "press R to ask for the list"
	}
	return tableRows(fmt.Sprintf("  %-16s %s", "Name", "Status"), lines, ui.Sel, w, h, empty, st)
}
