// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package screen

import (
	"fmt"
	"slices"
	"strings"

	"github.com/ZehenForever/seq-tui/model"
)

// The ? help screen: ten short pages, in the words the design signed,
// then every key. It opens from
// every view and closes from it; the keys page is drawn from Bindings, the same
// table the program's tests hold the key handler to, so it cannot drift. What a
// player types in a command is in capitals (/tell NAME WORDS).

// Binding is a key of the main view, and what it does.
type Binding struct {
	Keys  []string // the names the program receives for it
	Show  string   // how the help writes it
	What  string
	Group string
	// When limits the row: "" always, "companion" a character with a house
	// companion, "duo" a client with a second character, "turn" a turn-based round
	// (its row replaces nothing: the plan keys are listed with the rest), "echo"
	// always listed but bound only once the character has an Echo.
	When string
}

// Groups are the headings of the keys page, in order.
var Groups = []string{"Moving", "Fighting", "People and things", "Screens", "Leaving and help", "Plans (turn-based rounds)", "Helpers"}

// Bindings is every key of the main view. Screens that open from it list their
// own keys on their last line.
var Bindings = []Binding{
	{Keys: []string{"up", "down", "left", "right", "w", "a", "s", "d"}, Show: "Arrows, W A S D", What: "Tap to take one step. Hold to keep walking.", Group: "Moving"},
	{Keys: []string{"e", "enter"}, Show: "E, Enter", What: "Use the nearest door. Stand next to it first.", Group: "Moving"},
	{Keys: []string{"m"}, Show: "M", What: "Open the large map. Double-click a spot to walk there.", Group: "Moving"},
	{Keys: []string{"M"}, Show: "Shift+M", What: "See every zone and how to get there.", Group: "Moving"},
	{Keys: []string{"+", "=", "-", "_"}, Show: "+ / -", What: "Zoom (the scroll wheel does too)", Group: "Moving"},
	{Keys: []string{"W"}, Show: "Shift+W", What: "Walk to what you clicked last, or to your target.", Group: "Moving"},
	{Keys: []string{"ctrl+a"}, Show: "Ctrl+A", What: "Show or hide the names of everything on the map.", Group: "Moving"},
	{Keys: []string{"X"}, Show: "Shift+X", What: "Clear the place you're heading for.", Group: "Moving"},
	{Keys: []string{"tab"}, Show: "Tab", What: "Choose the next enemy.", Group: "Fighting"},
	{Keys: []string{"f1"}, Show: "F1", What: "Target yourself", Group: "Fighting"},
	{Keys: []string{"f2", "f3", "f4", "f5", "f6"}, Show: "F2-F6", What: "Choose a party member.", Group: "Fighting"},
	{Keys: []string{"esc"}, Show: "Esc", What: "Close a window, then clear the target (first it stops a double-click walk)", Group: "Fighting"},
	{Keys: []string{"f", "space"}, Show: "F, Space", What: "Start or stop attacking.", Group: "Fighting"},
	{Keys: []string{"ctrl+r"}, Show: "Ctrl+R", What: "auto-retaliate on or off: fight back at once when something attacks you (on by default)", Group: "Fighting"},
	{Keys: []string{"1", "2", "3", "4", "5", "6", "7", "8"}, Show: "1-8", What: "Use the ability in that slot.", Group: "Fighting"},
	{Keys: []string{"9"}, Show: "9", What: "Use your Echo, once you have one.", Group: "Fighting", When: "echo"},
	{Keys: []string{"b"}, Show: "B", What: "Choose which abilities go in your slots, when you're not fighting.", Group: "Fighting"},
	{Keys: []string{"H"}, Show: "Shift+H", What: "Drink a healing draught.", Group: "Fighting"},
	{Keys: []string{"r"}, Show: "R", What: "When you're dead, wake up at your bind point.", Group: "Fighting"},
	{Keys: []string{"g"}, Show: "G", What: "Talk to the nearest person.", Group: "People and things"},
	{Keys: []string{"r"}, Show: "R", What: "Answer the last tell.", Group: "People and things"},
	{Keys: []string{"l"}, Show: "L", What: "Take all loot in reach (what you may take)", Group: "People and things"},
	{Keys: []string{"k"}, Show: "K", What: "See the contracts you've taken.", Group: "People and things"},
	{Keys: []string{"ctrl+k"}, Show: "Ctrl+K", What: "See your quest. Press X there to give it up for good.", Group: "People and things"},
	{Keys: []string{"n"}, Show: "N", What: "Buy, sell, train, bank or set your bind point with someone nearby.", Group: "People and things"},
	{Keys: []string{"c"}, Show: "C", What: "Open your character: Gear, Bags and Stats.", Group: "People and things"},
	{Keys: []string{"t"}, Show: "T", What: "Trade with a player next to you.", Group: "People and things"},
	{Keys: []string{"i"}, Show: "I", What: "Open an instance here. Then everyone walks to its door and presses E.", Group: "People and things"},
	{Keys: []string{"I"}, Show: "Shift+I", What: "details of an item linked in chat or speech, against what you wear (1-9 picks); L in C links one", Group: "People and things"},
	{Keys: []string{"/"}, Show: "/", What: "Type a command, such as /quest, /rekindle, /embers, /boon, /echo, /roll or /set.", Group: "Screens"},
	{Keys: []string{"pgup", "pgdown", "home", "end"}, Show: "PgUp, PgDn", What: "Scroll back. End returns to the newest line.", Group: "Screens"},
	{Keys: []string{"C"}, Show: "Shift+C", What: "Open the chat over the map.", Group: "Screens"},
	{Keys: []string{"N"}, Show: "Shift+N", What: "Choose a name in chat. Tab moves on, and Enter opens the person's card.", Group: "Screens"},
	{Keys: []string{"[", "]"}, Show: "[ and ]", What: "Switch between Events, Chat and Party.", Group: "Screens"},
	{Keys: []string{"ctrl+l"}, Show: "Ctrl+L", What: "See your past sessions.", Group: "Screens"},
	{Keys: []string{"v"}, Show: "V", What: "Show more or less in the log.", Group: "Screens"},
	{Keys: []string{"?"}, Show: "?", What: "this help (from any screen; not while typing); ? turns the page, Esc closes", Group: "Leaving and help"},
	{Keys: []string{"o"}, Show: "O", What: "Log out.", Group: "Leaving and help"},
	{Keys: []string{"q", "ctrl+c"}, Show: "Q, Ctrl+C", What: "Close the game. Your character stays in the world for a short while.", Group: "Leaving and help"},
	{Keys: []string{"x"}, Show: "X", What: "in a round: stop where you are", Group: "Plans (turn-based rounds)", When: "turn"},
	{Keys: []string{"enter", "backspace", "esc"}, Show: "Enter, Backspace, Esc", What: "On your turn: send your plan, remove its last step, or clear it.", Group: "Plans (turn-based rounds)", When: "turn"},
	{Keys: []string{"p"}, Show: "P", What: "Call your companion or send it away.", Group: "Helpers", When: "companion"},
	{Keys: []string{"h", "y", "u", "j", "z"}, Show: "H, Y, U, J, Z", What: "Tell your helper: change stance, attack my target, come here, stop, forget the order.", Group: "Helpers", When: "companion"},
	{Keys: []string{"."}, Show: ".", What: "the other helper (when you have two)", Group: "Helpers", When: "companion"},
	{Keys: []string{"p"}, Show: "P", What: "bring your second character in or out", Group: "Helpers", When: "duo"},
	{Keys: []string{"h", "y", "u", "j", "z"}, Show: "H Y U J Z", What: "its stance, attack my target, come here, stop, back to its stance", Group: "Helpers", When: "duo"},
	{Keys: []string{"x"}, Show: "X", What: "direct it (its screen, its keys); X again: back to you", Group: "Helpers", When: "duo"},
}

// helpPage is one page of the help: a title and its lines at the width given.
// The lines are markup: a line with no indent is a section title, {braces} mark a
// key, and a line led by preStyled is already drawn (the legend's).
type helpPage struct {
	title string
	lines func(m *model.Model, v View, w int, st Styler) []string
}

// preStyled leads a help line that is already styled and is only indented.
const preStyled = "\x03"

// page is a help page of sections alone.
func page(ss ...section) func(*model.Model, View, int, Styler) []string {
	return func(_ *model.Model, _ View, w int, _ Styler) []string { return sections(w, ss) }
}

var helpPages = []helpPage{
	{"Getting started", page(partMoving, partPeople, partMessages)},
	{"Reading the map", mapPage},
	{"Using the mouse", page(partMouse, partCharacter)},
	{"Quests and fighting", page(partQuests, partFighting)},
	{"Enemies and experience", page(partEnemies, partExperience)},
	{"Chat and friends", page(partTalking, partPeopleList, partTellingUs)},
	{"Parties and instances", partyPage},
	{"Agents and away work", page(partAgents, partAwayWork)},
	{"Your past sessions", page(partSessions)},
	{"Every key", func(m *model.Model, v View, w int, _ Styler) []string { return keyLines(m, v, w) }},
}

// HelpPages is how many pages the help has.
func HelpPages() int { return len(helpPages) }

// section is a titled part of a page: the keys of it as a table, then a little
// prose (the prose first when bodyFirst).
type section struct {
	head      string
	keys      [][2]string // key, what it does
	body      []string
	bodyFirst bool
}

// keyColW is the narrowest the key column of a table is.
const keyColW = 18

var partMoving = section{head: "Moving", keys: [][2]string{
	{"Arrows, W A S D", "Tap to take one step. Hold to keep walking."},
	{"E", "Use the nearest door. Stand next to it first."},
	{"M", "Open the large map. Double-click a spot to walk there."},
	{"Shift+M", "See every zone and how to get there."},
}, body: []string{
	"A door (D) leads to another zone or into an instance. If a door is shut, the line under the log tells you why.",
	"The Nearby panel lists the people, doors and places around you.",
}}

var partPeople = section{head: "People and contracts", keys: [][2]string{
	{"G", "Talk to the nearest person."},
	{"N", "Buy, sell, train, bank or set your bind point with someone nearby."},
	{"K", "See the contracts you've taken."},
}, body: []string{
	"Contract boards offer hunting, gathering and scouting. When you've finished a contract, hand it in at any board in the zone where you took it.",
	"You don't have to do any of it, and you can play in any order.",
}}

var partMessages = section{head: "Messages", body: []string{
	"News from the server shows at the top of the screen and stays in Events. If you can't do something, the reason shows in red.",
}}

var partQuestMarks = section{head: "Quest marks", body: []string{
	"A gold ! means someone has a quest for you. A gold ? means you can hand one in. A grey ? means you're still working on it, and a grey ! means they'll have a quest for you later.",
	"Enemies you need for a contract are gold, and so is the next door on your way.",
	"If the place you're going is off the map, an arrow at the edge points to it and shows how far it is.",
}}

var partOtherMarks = section{head: "Other marks", body: []string{
	"A gold ; is a place to scout. In a world event, raiders appear at a purple v and head for a purple ◆.",
	"When you ask a guard the way, a gold ◉ marks the place. Press Shift+X to clear it.",
	"The ░ line is the edge of the zone.",
	"Hover over anything to see its name. Press Shift+L to see what the person or enemy nearest you is wearing.",
}}

var partDanger = section{head: "Danger", body: []string{
	"If something attacks you while a window is open, the window's border turns red. Press Esc to close it, then F to fight back.",
	"If a hard or deadly enemy attacks you, you'll see a ⚠ Danger warning.",
}}

// mapPage is the page on reading the map: the legend, then the marks and the danger.
func mapPage(m *model.Model, _ View, w int, st Styler) []string {
	out := []string{"Legend"}
	for _, l := range legendLines(m, w-2, st, nil) {
		out = append(out, preStyled+"  "+l)
	}
	return append(append(out, ""), sections(w, []section{partQuestMarks, partOtherMarks, partDanger})...)
}

var partMouse = section{head: "The mouse", keys: [][2]string{
	{"Click", "Choose an enemy or a person. Click again to attack or talk."},
	{"Click loot", "Pick up everything within reach."},
	{"Double-click", "Walk there. On an enemy, walk up and attack. On a person, walk up and talk."},
	{"Right-click, Esc", "Choose nothing."},
	{"Hover", "See the name."},
	{"Wheel", "Zoom the map, or scroll the log and chat."},
}, body: []string{
	"A plain click never moves you. If double-click doesn't work in your terminal, click first and then press Shift+W.",
	"You can play the whole game without a mouse.",
}}

var partCharacter = section{head: "Your character", keys: [][2]string{
	{"C", "Open your character: Gear, Bags and Stats."},
	{"Shift+J", "At a merchant, sell all your junk."},
	{"A", "At a merchant, sell the whole stack you've chosen."},
}, body: []string{
	"Each item shows what would change if you wore it. An x means you can't use it, and the item's card says why.",
}}

var partQuests = section{head: "Quests", keys: [][2]string{
	{"Ctrl+K", "See your quest. Press X there to give it up for good."},
}, body: []string{
	"New characters are offered First Steps in Thornwick. You'll meet the Watch greeter and your trainer, take a contract and leave through the East Gate. There's a small reward at the end.",
	"You don't have to do it, and you can take your time. If you give a quest up, it won't be offered again.",
	"Some quests ask you to watch a place. The watch stops if you leave or get into a fight, and carries on when you're back.",
	"Quest items are marked [quest]. You can't sell, bank or trade them, and they're gone when the quest ends.",
}}

var partFighting = section{head: "Fighting", keys: [][2]string{
	{"Tab", "Choose the next enemy."},
	{"F, Space", "Start or stop attacking."},
	{"1-8", "Use the ability in that slot."},
	{"B", "Choose which abilities go in your slots, when you're not fighting."},
	{"Shift+H", "Drink a healing draught."},
	{"R", "When you're dead, wake up at your bind point."},
}, body: []string{
	"You fight back by yourself when something attacks you. Press Ctrl+R to turn that off or on.",
	"Walking stops when a fight starts. To get away, press F to stop attacking, then Esc, then walk.",
}}

var partEnemies = section{head: "What enemies do", body: []string{
	model.LineEnemyDifficulty,
	"Some enemies cast spells, which take a few seconds. A stun or a blow such as a warrior's Bash can stop them.",
	"Shamans heal the enemies beside them, so defeat the shaman first.",
	"A badly hurt goblin may run away once. It will come back.",
	"Enemies in a camp may help each other, and a chief can call for guards.",
}}

var partExperience = section{head: "Experience", body: []string{
	"You get more experience when you're in a party with other players.",
	"An enemy never gives more than one 3 levels above you would. The log says when that happens.",
	"You can take contracts up to 3 levels above yours.",
	"Level 12 is the highest level. You still get crowns and items after that.",
}}

var partTalking = section{head: "Talking", keys: [][2]string{
	{"/say WORDS", "Talk to people near you."},
	{"/p WORDS", "Talk to your party."},
	{"/tell NAME WORDS", "Talk to one person."},
	{"R", "Answer the last tell."},
	{"/world WORDS", "Talk to everyone online who has World chat on."},
	{"/world off, /world on", "Turn World chat off or on."},
	{"Shift+C", "Open the chat over the map."},
}, body: []string{
	"Press / to type a command. Press Tab there to choose who you're talking to.",
	"To show an item in chat, press C, choose the item and press L. Press Shift+I to look at an item someone else has shown.",
}}

var partPeopleList = section{head: "People", keys: [][2]string{
	{"/who", "See who is playing."},
	{"/whois NAME", "Learn about one player."},
	{"/friends", "See your friends."},
	{"/friend add NAME", "Add a friend."},
	{"/mute NAME", "Stop seeing what someone says. /unmute brings it back."},
	{"/afk", "Show that you're away from the keyboard."},
	{"/anon on", "Hide your zone from other players. /anon off shows it again."},
}}

var partTellingUs = section{head: "Telling us something", keys: [][2]string{
	{"/report NAME WHAT HAPPENED", "Report a player to the game masters. The latest chat goes with it."},
	{"/bug WORDS", "Tell us about a problem."},
	{"/feedback WORDS", "Tell us what you think."},
	{"/news", "Read what's new in the game."},
}}

var partParty = section{head: "Your party", keys: [][2]string{
	{"/invite NAME", "Invite someone to your party."},
	{"Y, N", "Accept or decline an invitation."},
	{"/leave", "Leave your party."},
	{"/kick NAME", "Remove someone, if you're the leader."},
	{"F2-F6", "Choose a party member."},
	{"I", "Open an instance here. Then everyone walks to its door and presses E."},
}}

// partyPage is the party's keys, then the party-size rules and this zone's
// instances (groupRulesPage).
func partyPage(m *model.Model, _ View, w int, _ Styler) []string {
	return append(append(sections(w, []section{partParty}), ""), groupRulesPage(m, w)...)
}

var partAgents = section{head: "Characters played by an agent", bodyFirst: true, body: []string{
	"[Agent] beside a name means an AI agent is playing that character. [Away] means the character is working while its player is gone. If you send either one a tell, you get an automatic reply.",
}, keys: [][2]string{
	{"/handoff on", "Let your agent take your turns in a turn-based instance."},
	{"/handoff off", "Take your turns back. Making a plan of your own does too."},
	{"/agents stop", "Stop all your agents and bring all away work home. /agents resume lets your agents play again."},
}}

var partAwayWork = section{head: "Away work", keys: [][2]string{
	{"/assign", "Send your character to hunt, trade, gather or run errands while you're gone."},
	{"/assignments", "See how it's going and read the report."},
	{"/assignments stop NAME", "Bring a character home."},
}, body: []string{
	"You can send a character from a town or from its bind point.",
}}

var partSessions = section{head: "Your past sessions", keys: [][2]string{
	{"Ctrl+L", "See your past sessions."},
	{"Enter", "Watch one again. Left and Right step through it, and Esc comes back."},
	{"E", "Save one to a file."},
}, body: []string{
	"If you installed the client, every session is recorded on your own computer. Your sign-in is never part of it.",
}}

// keyCol is the width of the key column for the tables given: the widest key
// and two cells, keyColW at least, so a page's tables line up.
func keyCol(tables ...[][2]string) int {
	col := keyColW
	for _, rows := range tables {
		for _, r := range rows {
			col = max(col, width(r[0])+2)
		}
	}
	return col
}

// keyTable lays out rows as a table of w cells, its key column its own.
func keyTable(rows [][2]string, w int) []string { return keyTableCol(rows, keyCol(rows), w) }

// keyTableCol lays out rows as a table of w cells: the key in a column of col,
// what it does beside it, wrapped under itself.
func keyTableCol(rows [][2]string, col, w int) []string {
	var out []string
	for _, r := range rows {
		key := "{" + r[0] + "}"
		pad := strings.Repeat(" ", max(col-width(r[0]), 1))
		avail := max(w-2-col, 10)
		for i, l := range wrapIndent(r[1], avail, "") {
			if i == 0 {
				out = append(out, "  "+key+pad+l)
				continue
			}
			out = append(out, strings.Repeat(" ", 2+col)+l)
		}
	}
	return out
}

// sections wraps the sections to w cells: a title, its key table and its prose.
func sections(w int, ss []section) []string {
	var tables [][][2]string
	for _, s := range ss {
		tables = append(tables, s.keys)
	}
	col := keyCol(tables...)
	var out []string
	for i, s := range ss {
		if i > 0 {
			out = append(out, "")
		}
		out = append(out, s.head)
		var prose []string
		for _, p := range s.body {
			prose = append(prose, wrapIndent("  "+p, w, "  ")...)
		}
		table := keyTableCol(s.keys, col, w)
		first, second := table, prose
		if s.bodyFirst {
			first, second = prose, table
		}
		out = append(out, first...)
		if len(first) > 0 && len(second) > 0 {
			out = append(out, "")
		}
		out = append(out, second...)
	}
	return out
}

// mwidth is the width of a line of markup as drawn: the braces and warning marks
// are not cells.
func mwidth(s string) int {
	return width(strings.NewReplacer("{", "", "}", "", warnOpen, "", warnClose, "").Replace(s))
}

// wrapIndent breaks s at spaces into lines of at most w cells, each after the first
// starting with indent.
func wrapIndent(s string, w int, indent string) []string {
	lead := s[:len(s)-len(strings.TrimLeft(s, " "))]
	var out []string
	line := lead
	for _, word := range strings.Fields(s) {
		switch {
		case strings.TrimSpace(line) == "":
			line += word
		case mwidth(line)+1+mwidth(word) <= w:
			line += " " + word
		default:
			out = append(out, line)
			line = indent + word
		}
	}
	if strings.TrimSpace(line) != "" {
		out = append(out, line)
	}
	return out
}

// KeyLines is the keys page as plain text: the Bindings the character can use, grouped.
func KeyLines(m *model.Model, v View, w int) []string {
	lines := keyLines(m, v, w)
	for i, l := range lines {
		lines[i] = strings.NewReplacer("{", "", "}", "").Replace(l)
	}
	return lines
}

// keyLines is the keys page as markup.
func keyLines(m *model.Model, v View, w int) []string {
	var heads []string
	var tables [][][2]string
	for _, g := range Groups {
		var rows [][2]string
		for _, b := range Bindings {
			if b.Group == g && bindingShown(b, m, v) {
				rows = append(rows, [2]string{b.Show, b.What})
			}
		}
		if len(rows) > 0 {
			heads, tables = append(heads, g), append(tables, rows)
		}
	}
	heads = append(heads, "Map and log")
	tables = append(tables, [][2]string{
		{"Legend", "on its own page (? turns the page)"},
		{"Shift+L", "look: what the person or enemy nearest you (or the large map's cursor) wears and holds; Esc closes the card"},
		{"! in the log", "a refusal, a cast that did not land, a walk a fight stopped"},
		{"< x + *", "a hit on you; a kill; a reward, level or quest step; a world event"},
	})
	col := keyCol(tables...)
	var out []string
	for i, rows := range tables {
		if i > 0 {
			out = append(out, "")
		}
		out = append(append(out, heads[i]), keyTableCol(rows, col, w)...)
	}
	return out
}

func bindingShown(b Binding, m *model.Model, v View) bool {
	switch b.When {
	case "companion":
		return m.Companion() != nil
	case "duo":
		return v.Duo != nil || v.Directing != ""
	case "turn":
		return true
	}
	return true
}

// helpLines draws the open page of the help, scrolled: section titles in the
// panel-title style, key names as the hint bar shows them.
func helpLines(m *model.Model, v View, w, h int, st Styler) []string {
	page := helpPages[min(max(v.HelpPage, 0), len(helpPages)-1)]
	lines := page.lines(m, v, w-2, st)
	body := h - 1
	top := min(max(v.HelpScroll, 0), max(len(lines)-body, 0))
	rows := make([]string, 0, h)
	for _, l := range lines[top:min(top+body, len(lines))] {
		switch {
		case strings.HasPrefix(l, preStyled):
			l = " " + strings.TrimPrefix(l, preStyled)
			rows = append(rows, l+strings.Repeat(" ", max(w-visibleWidth(l), 0)))
		case l != "" && !strings.HasPrefix(l, " "):
			rows = append(rows, st.Accent(fit(" "+l, w)))
		default:
			rows = append(rows, keyed(" "+l, w, ident, st))
		}
	}
	for len(rows) < body {
		rows = append(rows, strings.Repeat(" ", w))
	}
	more := ""
	if len(lines) > body {
		more = "  Up, Down scroll"
	}
	return append(rows, st.Dim(fit(fmt.Sprintf(" Page %d of %d%s  ? next page  Left, Right turn  Esc closes", v.HelpPage+1, len(helpPages), more), w)))
}

// visibleWidth is the cells of a styled string: its escape sequences take none.
func visibleWidth(s string) int {
	n, in := 0, false
	for _, r := range s {
		switch {
		case r == 0x1b:
			in = true
		case in:
			in = r != 'm'
		default:
			n++
		}
	}
	return n
}

// HelpTitle is the title of the help box.
func HelpTitle(page int) string {
	page = min(max(page, 0), len(helpPages)-1)
	return "Help: " + helpPages[page].title
}

// HelpText is every page of the help as plain text at width w, for a test.
func HelpText(m *model.Model, v View, w int) string {
	var b strings.Builder
	for _, p := range helpPages {
		for _, l := range p.lines(m, v, w, Plain()) {
			b.WriteString(strings.NewReplacer("{", "", "}", "", preStyled, "").Replace(l))
			b.WriteByte('\n')
		}
	}
	return b.String()
}

// HelpBindingKeys lists every key name the Bindings name, for a test.
func HelpBindingKeys() []string {
	var out []string
	for _, b := range Bindings {
		for _, k := range b.Keys {
			if !slices.Contains(out, k) {
				out = append(out, k)
			}
		}
	}
	return out
}

// HelpMaxScroll is how far the open page of the help can scroll at w x h.
func HelpMaxScroll(m *model.Model, v View, w, h int) int {
	page := helpPages[min(max(v.HelpPage, 0), len(helpPages)-1)]
	lh := min(6+(h-MinHeight)/3, 14)
	th := h - lh - 1
	body := th + lh - 2 - 1
	return max(len(page.lines(m, v, w-4, Plain()))-body, 0)
}
