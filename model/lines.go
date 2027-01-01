// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package model

// The words of the terminal's own lines as signed, letter for
// letter: one place holds them, so a table test checks each against the list.
// A format's verbs fill the pieces in braces as the line filled them before.
const (
	LinePlanFull       = "Your plan is full (%d steps). Press Enter to submit it, or Backspace to remove a step."
	LinePlanIn         = "Your plan is in. It counts even if you disconnect."
	LineNoPlan         = "You didn't send a plan, so your agent's plan was used, or you stood and defended."
	LineClosing        = "The instance closes in 60 seconds."
	LineQuestGivenUp   = "You've given up that quest for good. It won't be offered again."
	LineQuestOffered   = "New quest: %s. %s"
	LineQuestOptional  = "You don't have to do it. Type /dismiss to give it up for good."
	LineNoQuest        = "You have no quest right now."
	LineNoQuestMore    = "New characters are offered First Steps in Thornwick. You don't have to do it, but if you give it up, it won't be offered again."
	LineQuestTakeTime  = "You don't have to do it, and you can take your time."
	LineChatAttacked   = "Chat closed because you're being attacked."
	LineHelperNoTarget = "You have no target. Press Tab to pick one, then Y to send your helper."
	// LineHelperAway keeps its old words: at 80 x 24 the Companion panel is 26
	// columns and two rows, too small for the signed "Not with you. Press P to
	// call it." whole (a line that cannot fit may keep its words).
	LineHelperAway      = "not with you: P calls it"
	LineAwayWorkSet     = "Your character has left to work. Type /assignments to see how it's going. Signing in to that character brings it home."
	LineNoAwayWork      = "None of your characters are away at work. Type /assign to send one, in a town or at its bind point."
	LineNobodyToDeal    = "There's nobody here to trade with, train you or bind you."
	LineCantThrowAway   = "You can't throw %s away. You can only throw away worthless items."
	LineNoTell          = "Nobody has sent you a tell yet."
	LineMadeNotEntered  = "Your character was made, but couldn't enter the world: %s. Press Enter to try again."
	LineHairInPlay      = "You can't change a character's hair while it's being played."
	LineWorldOff        = "World chat is off. You won't see it and can't talk in it. Type /world on to turn it back on."
	LineBugSent         = "Thanks, your bug report has been sent."
	LineMuted           = "You won't see %s's chat anymore. Type /unmute %s to see it again."
	LineFeeBack         = "You got your entry fee of %s back, because the instance couldn't open."
	LineFellShort       = "%s missed, because its target was out of reach."
	LineRareSeen        = "You see a rare enemy: %s (level %d)."
	LineTooFar          = "Too far away (%d m). Double-click to walk there."
	LineNoDirections    = "They can't give you directions."
	LineFerryIdle       = "This ferry isn't running."
	LineBankSlots       = "%d more bank slots cost %s. Press B to buy them."
	LineLockedPurse     = "Locked purse: %s. You can't spend these until your bank opens again."
	LineClassesWait     = "Waiting for the list of classes…"
	LineChatEmpty       = "Nobody has said anything yet. Press / to talk."
	LineWearsUnknown    = "You can't tell what it's wearing."
	LineQuestMark       = "Has a quest for you"
	LineQuestMarkLater  = "Will have a quest for you later"
	LineTrainMark       = "Has training for you" // a trainer with an ability to teach now
	LineRekindleLocked  = "%s go to your bank and %s to your purse. You can add more, but you can't take anything out until you reach the highest level again and defeat %s."
	LineOfferRanOut     = "That offer has run out. Type /%s to ask again."
	LineEchoSilent      = "Your class can't use it here."
	LineHealth          = "Health %d (%d back every 6 s)"
	LinePartyDifficulty = "The number of characters in your party sets how tough the enemies are, as shown below. This is set when the instance opens, and it doesn't get easier if someone leaves."
	LinePartyPlayers    = "The party tier depends on how many players there are, not how many characters. If you bring two characters of your own, you still count as one player."
	LinePartyRewards    = "Each player gets one personal reward from each fight that counts for the party tier, and can use it on either character. A second character doesn't get another."
	LinePartyPlaces     = "Each character that goes in has a place. If someone leaves, another character can take that place between fights, but no places are added. You can only be in one instance at a time."
	LineStatusWords     = "Type /status away or /status autopilot to show a word beside your name, and /status clear to remove it. It changes nothing else."
	LineEnemyDifficulty = "Every enemy is trivial, easy, even, hard or deadly, depending on its level and yours. Trivial ones leave you alone and drop nothing rare. Deadly ones are at least four levels above you."
)

// RekindleFoe fills the foe of LineRekindleLocked: the gate a Rekindled
// character meets again is a Warren Chief kill at the level cap.
// The server does not say it, so the client does.
const RekindleFoe = "the Warren Chief"
