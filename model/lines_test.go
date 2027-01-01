// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package model_test

import (
	"fmt"
	"testing"

	"github.com/ZehenForever/seq-tui/model"
)

// Each line of the signed list is word for word what the terminal says,
// the pieces in braces filled. 102 is removed: the bank view's test shows it gone.
func TestLinesAreTheSignedWords(t *testing.T) {
	f := fmt.Sprintf
	for _, c := range []struct {
		n         int
		got, want string
	}{
		{76, f(model.LinePlanFull, 8), "Your plan is full (8 steps). Press Enter to submit it, or Backspace to remove a step."},
		{77, model.LinePlanIn, "Your plan is in. It counts even if you disconnect."},
		{78, model.LineNoPlan, "You didn't send a plan, so your agent's plan was used, or you stood and defended."},
		{79, model.LineClosing, "The instance closes in 60 seconds."},
		{80, model.LineQuestGivenUp, "You've given up that quest for good. It won't be offered again."},
		{81, f(model.LineQuestOffered, "First Steps", "Speak to Tamsin.") + " " + model.LineQuestOptional, "New quest: First Steps. Speak to Tamsin. You don't have to do it. Type /dismiss to give it up for good."},
		{82, model.LineNoQuest + " " + model.LineNoQuestMore, "You have no quest right now. New characters are offered First Steps in Thornwick. You don't have to do it, but if you give it up, it won't be offered again."},
		{83, model.LineQuestTakeTime, "You don't have to do it, and you can take your time."},
		{84, model.LineChatAttacked, "Chat closed because you're being attacked."},
		{85, model.LineHelperNoTarget, "You have no target. Press Tab to pick one, then Y to send your helper."},
		{86, model.LineHelperAway, "not with you: P calls it"}, // kept: the signed words cannot fit the panel at 80 x 24
		{87, model.LineAwayWorkSet, "Your character has left to work. Type /assignments to see how it's going. Signing in to that character brings it home."},
		{88, model.LineNoAwayWork, "None of your characters are away at work. Type /assign to send one, in a town or at its bind point."},
		{89, model.LineNobodyToDeal, "There's nobody here to trade with, train you or bind you."},
		{90, f(model.LineCantThrowAway, "a Rusty Dagger"), "You can't throw a Rusty Dagger away. You can only throw away worthless items."},
		{91, model.LineNoTell, "Nobody has sent you a tell yet."},
		{92, f(model.LineMadeNotEntered, "the server is busy"), "Your character was made, but couldn't enter the world: the server is busy. Press Enter to try again."},
		{93, model.LineHairInPlay, "You can't change a character's hair while it's being played."},
		{94, model.LineWorldOff, "World chat is off. You won't see it and can't talk in it. Type /world on to turn it back on."},
		{95, model.LineBugSent, "Thanks, your bug report has been sent."},
		{96, f(model.LineMuted, "bob", "bob"), "You won't see bob's chat anymore. Type /unmute bob to see it again."},
		{97, f(model.LineFeeBack, "5 crowns"), "You got your entry fee of 5 crowns back, because the instance couldn't open."},
		{98, f(model.LineFellShort, "Bash"), "Bash missed, because its target was out of reach."},
		{99, f(model.LineRareSeen, "Old Grimtusk", 6), "You see a rare enemy: Old Grimtusk (level 6)."},
		{100, f(model.LineTooFar, 20), "Too far away (20 m). Double-click to walk there."},
		{101, model.LineNoDirections, "They can't give you directions."},
		{103, model.LineFerryIdle, "This ferry isn't running."},
		{104, f(model.LineBankSlots, 10, "200 crowns"), "10 more bank slots cost 200 crowns. Press B to buy them."},
		{105, f(model.LineLockedPurse, "340 crowns"), "Locked purse: 340 crowns. You can't spend these until your bank opens again."},
		{106, model.LineClassesWait, "Waiting for the list of classes…"},
		{107, model.LineChatEmpty, "Nobody has said anything yet. Press / to talk."},
		{108, model.LineWearsUnknown, "You can't tell what it's wearing."},
		{109, model.LineQuestMark + " / " + model.LineQuestMarkLater, "Has a quest for you / Will have a quest for you later"},
		{110, f(model.LineRekindleLocked, "7 items", "340 crowns", model.RekindleFoe), "7 items go to your bank and 340 crowns to your purse. You can add more, but you can't take anything out until you reach the highest level again and defeat the Warren Chief."},
		{111, f(model.LineOfferRanOut, "rekindle"), "That offer has run out. Type /rekindle to ask again."},
		{112, model.LineEchoSilent, "Your class can't use it here."},
		{113, f(model.LineHealth, 120, 4), "Health 120 (4 back every 6 s)"},
		{114, model.LinePartyDifficulty, "The number of characters in your party sets how tough the enemies are, as shown below. This is set when the instance opens, and it doesn't get easier if someone leaves."},
		{115, model.LinePartyPlayers, "The party tier depends on how many players there are, not how many characters. If you bring two characters of your own, you still count as one player."},
		{116, model.LinePartyRewards, "Each player gets one personal reward from each fight that counts for the party tier, and can use it on either character. A second character doesn't get another."},
		{117, model.LinePartyPlaces, "Each character that goes in has a place. If someone leaves, another character can take that place between fights, but no places are added. You can only be in one instance at a time."},
		{118, model.LineStatusWords, "Type /status away or /status autopilot to show a word beside your name, and /status clear to remove it. It changes nothing else."},
		{119, model.LineEnemyDifficulty, "Every enemy is trivial, easy, even, hard or deadly, depending on its level and yours. Trivial ones leave you alone and drop nothing rare. Deadly ones are at least four levels above you."},
	} {
		if c.got != c.want {
			t.Errorf("%d: %q\nwant %q", c.n, c.got, c.want)
		}
	}
}
