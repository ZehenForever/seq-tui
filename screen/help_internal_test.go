// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package screen

import (
	"regexp"
	"strings"
	"testing"

	"github.com/ZehenForever/seq-tui/model"
	pb "github.com/ZehenForever/seq-tui/protocol/seqv1"
)

// signedHelp is the help sheet's 20 parts, as signed: the page each is on, its keys and its
// paragraphs. {braces} are what the game fills in.
var signedHelp = []struct {
	n     int
	page  string
	keys  [][2]string
	paras []string
}{
	{1, "Getting started", [][2]string{
		{"Arrows, W A S D", "Tap to take one step. Hold to keep walking."},
		{"E", "Use the nearest door. Stand next to it first."},
		{"M", "Open the large map. Double-click a spot to walk there."},
		{"Shift+M", "See every zone and how to get there."},
	}, []string{
		"A door (D) leads to another zone or into an instance. If a door is shut, the line under the log tells you why.",
		"The Nearby panel lists the people, doors and places around you.",
	}},
	{2, "Getting started", [][2]string{
		{"G", "Talk to the nearest person."},
		{"N", "Buy, sell, train, bank or set your bind point with someone nearby."},
		{"K", "See the contracts you've taken."},
	}, []string{
		"Contract boards offer hunting, gathering and scouting. When you've finished a contract, hand it in at any board in the zone where you took it.",
		"You don't have to do any of it, and you can play in any order.",
	}},
	{3, "Getting started", nil, []string{
		"News from the server shows at the top of the screen and stays in Events. If you can't do something, the reason shows in red.",
	}},
	{4, "Reading the map", nil, []string{
		"A gold ! means someone has a quest for you. A gold ? means you can hand one in. A grey ? means you're still working on it, and a grey ! means they'll have a quest for you later.",
		"Enemies you need for a contract are gold, and so is the next door on your way.",
		"If the place you're going is off the map, an arrow at the edge points to it and shows how far it is.",
	}},
	{5, "Reading the map", nil, []string{
		"A gold ; is a place to scout. In a world event, raiders appear at a purple v and head for a purple ◆.",
		"When you ask a guard the way, a gold ◉ marks the place. Press Shift+X to clear it.",
		"The ░ line is the edge of the zone.",
		"Hover over anything to see its name. Press Shift+L to see what the person or enemy nearest you is wearing.",
	}},
	{6, "Reading the map", nil, []string{
		"If something attacks you while a window is open, the window's border turns red. Press Esc to close it, then F to fight back.",
		"If a hard or deadly enemy attacks you, you'll see a ⚠ Danger warning.",
	}},
	{7, "Using the mouse", [][2]string{
		{"Click", "Choose an enemy or a person. Click again to attack or talk."},
		{"Click loot", "Pick up everything within reach."},
		{"Double-click", "Walk there. On an enemy, walk up and attack. On a person, walk up and talk."},
		{"Right-click, Esc", "Choose nothing."},
		{"Hover", "See the name."},
		{"Wheel", "Zoom the map, or scroll the log and chat."},
	}, []string{
		"A plain click never moves you. If double-click doesn't work in your terminal, click first and then press Shift+W.",
		"You can play the whole game without a mouse.",
	}},
	{8, "Using the mouse", [][2]string{
		{"C", "Open your character: Gear, Bags and Stats."},
		{"Shift+J", "At a merchant, sell all your junk."},
		{"A", "At a merchant, sell the whole stack you've chosen."},
	}, []string{
		"Each item shows what would change if you wore it. An x means you can't use it, and the item's card says why.",
	}},
	{9, "Quests and fighting", [][2]string{
		{"Ctrl+K", "See your quest. Press X there to give it up for good."},
	}, []string{
		"New characters are offered First Steps in Thornwick. You'll meet the Watch greeter and your trainer, take a contract and leave through the East Gate. There's a small reward at the end.",
		"You don't have to do it, and you can take your time. If you give a quest up, it won't be offered again.",
		"Some quests ask you to watch a place. The watch stops if you leave or get into a fight, and carries on when you're back.",
		"Quest items are marked [quest]. You can't sell, bank or trade them, and they're gone when the quest ends.",
	}},
	{10, "Quests and fighting", [][2]string{
		{"Tab", "Choose the next enemy."},
		{"F, Space", "Start or stop attacking."},
		{"1-8", "Use the ability in that slot."},
		{"B", "Choose which abilities go in your slots, when you're not fighting."},
		{"Shift+H", "Drink a healing draught."},
		{"R", "When you're dead, wake up at your bind point."},
	}, []string{
		"You fight back by yourself when something attacks you. Press Ctrl+R to turn that off or on.",
		"Walking stops when a fight starts. To get away, press F to stop attacking, then Esc, then walk.",
	}},
	{11, "Enemies and experience", nil, []string{
		"{the difficulty line you agreed to, number 119}",
		"Some enemies cast spells, which take a few seconds. A stun or a blow such as a warrior's Bash can stop them.",
		"Shamans heal the enemies beside them, so defeat the shaman first.",
		"A badly hurt goblin may run away once. It will come back.",
		"Enemies in a camp may help each other, and a chief can call for guards.",
	}},
	{12, "Enemies and experience", nil, []string{
		"You get more experience when you're in a party with other players.",
		"An enemy never gives more than one 3 levels above you would. The log says when that happens.",
		"You can take contracts up to 3 levels above yours.",
		"Level 12 is the highest level. You still get crowns and items after that.",
	}},
	{13, "Chat and friends", [][2]string{
		{"/say {words}", "Talk to people near you."},
		{"/p {words}", "Talk to your party."},
		{"/tell {name} {words}", "Talk to one person."},
		{"R", "Answer the last tell."},
		{"/world {words}", "Talk to everyone online who has World chat on."},
		{"/world off, /world on", "Turn World chat off or on."},
		{"Shift+C", "Open the chat over the map."},
	}, []string{
		"Press / to type a command. Press Tab there to choose who you're talking to.",
		"To show an item in chat, press C, choose the item and press L. Press Shift+I to look at an item someone else has shown.",
	}},
	{14, "Chat and friends", [][2]string{
		{"/who", "See who is playing."},
		{"/whois {name}", "Learn about one player."},
		{"/friends", "See your friends."},
		{"/friend add {name}", "Add a friend."},
		{"/mute {name}", "Stop seeing what someone says. /unmute brings it back."},
		{"/afk", "Show that you're away from the keyboard."},
		{"/anon on", "Hide your zone from other players. /anon off shows it again."},
	}, nil},
	{15, "Chat and friends", [][2]string{
		{"/report {name} {what happened}", "Report a player to the game masters. The latest chat goes with it."},
		{"/bug {words}", "Tell us about a problem."},
		{"/feedback {words}", "Tell us what you think."},
		{"/news", "Read what's new in the game."},
	}, nil},
	{16, "Parties and instances", [][2]string{
		{"/invite {name}", "Invite someone to your party."},
		{"Y, N", "Accept or decline an invitation."},
		{"/leave", "Leave your party."},
		{"/kick {name}", "Remove someone, if you're the leader."},
		{"F2-F6", "Choose a party member."},
		{"I", "Open an instance here. Then everyone walks to its door and presses E."},
	}, []string{"{the party rules you agreed to, numbers 114 to 118, and this zone's instances}"}},
	{17, "Agents and away work", [][2]string{
		{"/handoff on", "Let your agent take your turns in a turn-based instance."},
		{"/handoff off", "Take your turns back. Making a plan of your own does too."},
		{"/agents stop", "Stop all your agents and bring all away work home. /agents resume lets your agents play again."},
	}, []string{
		"[Agent] beside a name means an AI agent is playing that character. [Away] means the character is working while its player is gone. If you send either one a tell, you get an automatic reply.",
	}},
	{18, "Agents and away work", [][2]string{
		{"/assign", "Send your character to hunt, trade, gather or run errands while you're gone."},
		{"/assignments", "See how it's going and read the report."},
		{"/assignments stop {name}", "Bring a character home."},
	}, []string{"You can send a character from a town or from its bind point."}},
	{19, "Your past sessions", [][2]string{
		{"Ctrl+L", "See your past sessions."},
		{"Enter", "Watch one again. Left and Right step through it, and Esc comes back."},
		{"E", "Save one to a file."},
	}, []string{"If you installed the client, every session is recorded on your own computer. Your sign-in is never part of it."}},
	{20, "Every key", [][2]string{
		{"Shift+W", "Walk to what you clicked last, or to your target."},
		{"Ctrl+A", "Show or hide the names of everything on the map."},
		{"Shift+X", "Clear the place you're heading for."},
		{"/", "Type a command, such as /quest, /rekindle, /embers, /boon, /echo, /roll or /set."},
		{"9", "Use your Echo, once you have one."},
		{"T", "Trade with a player next to you."},
		{"Shift+N", "Choose a name in chat. Tab moves on, and Enter opens the person's card."},
		{"[ and ]", "Switch between Events, Chat and Party."},
		{"PgUp, PgDn", "Scroll back. End returns to the newest line."},
		{"V", "Show more or less in the log."},
		{"O", "Log out."},
		{"Q", "Close the game. Your character stays in the world for a short while."},
		{"Enter, Backspace, Esc", "On your turn: send your plan, remove its last step, or clear it."},
		{"P", "Call your companion or send it away."},
		{"H, Y, U, J, Z", "Tell your helper: change stance, attack my target, come here, stop, forget the order."},
	}, nil},
}

var braces = regexp.MustCompile(`\{[^}]*\}`)

// filled is a line of the sheet as the page writes it: the game's own lines in
// place of the two it names, and what the player types in capitals.
func filled(s string) string {
	switch {
	case strings.HasPrefix(s, "{the difficulty line"):
		return model.LineEnemyDifficulty
	case strings.HasPrefix(s, "{the party rules"):
		return model.LinePartyDifficulty
	}
	return braces.ReplaceAllStringFunc(s, func(b string) string { return strings.ToUpper(b[1 : len(b)-1]) })
}

// pageText is a page's lines at w cells, plain, with its runs of space as one.
func pageText(m *model.Model, v View, title string, w int) string {
	for _, p := range helpPages {
		if p.title == title {
			plain := strings.NewReplacer("{", "", "}", "", preStyled, "").Replace(strings.Join(p.lines(m, v, w, Plain()), "\n"))
			return strings.Join(strings.Fields(plain), " ")
		}
	}
	return ""
}

func TestTheHelpPagesHoldTheSignedWords(t *testing.T) {
	m := model.New()
	m.Self.Companion = &pb.CompanionState{} // its keys are on the keys page
	var titles []string
	for _, p := range helpPages {
		titles = append(titles, p.title)
	}
	if got := strings.Join(titles, ", "); got != "Getting started, Reading the map, Using the mouse, Quests and fighting, Enemies and experience, Chat and friends, Parties and instances, Agents and away work, Your past sessions, Every key" {
		t.Errorf("the pages are %s", got)
	}
	for _, part := range signedHelp {
		text := pageText(m, View{}, part.page, 120)
		for _, k := range part.keys {
			for _, s := range []string{filled(k[0]), filled(k[1])} {
				if !strings.Contains(text, s) {
					t.Errorf("part %d: %q is not on %s", part.n, s, part.page)
				}
			}
		}
		for _, p := range part.paras {
			if !strings.Contains(text, filled(p)) {
				t.Errorf("part %d: %q is not on %s", part.n, filled(p), part.page)
			}
		}
	}
	// Part 17's paragraph comes before its table; the legend heads the map's page.
	if text := pageText(m, View{}, "Agents and away work", 120); strings.Index(text, "[Agent] beside") > strings.Index(text, "/handoff on") {
		t.Error("part 17's table comes before its paragraph")
	}
	if !strings.HasPrefix(pageText(m, View{}, "Reading the map", 120), "Legend") {
		t.Error("the legend does not head Reading the map")
	}
}

func TestEveryHelpPageFitsEightyColumnsUncut(t *testing.T) {
	m := model.New()
	m.Self.Companion = &pb.CompanionState{} // its keys are on the keys page
	for _, p := range helpPages {
		for _, l := range p.lines(m, View{}, 78, Plain()) {
			if strings.HasPrefix(l, preStyled) {
				continue // the legend is drawn to the width by itself
			}
			if mwidth(l) > 78 {
				t.Errorf("%s: %q is wider than the page", p.title, l)
			}
		}
	}
}
