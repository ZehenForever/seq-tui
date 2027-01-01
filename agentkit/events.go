// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package agentkit

import (
	"fmt"
	"slices"
	"strings"
	"time"

	pb "github.com/ZehenForever/seq-tui/protocol/seqv1"
)

// EventKind names the kind of an event: the name of its body in the protocol
// ("combat", "reward", "loot_dropped", "target_cleared" ...), or "" for an
// event with no body.
func EventKind(e *pb.Event) string {
	m := e.ProtoReflect()
	if f := m.WhichOneof(m.Descriptor().Oneofs().ByName("body")); f != nil {
		return string(f.Name())
	}
	return ""
}

// EventKinds lists every kind of event the protocol has, for a tool to offer.
func EventKinds() []string {
	fields := (&pb.Event{}).ProtoReflect().Descriptor().Oneofs().ByName("body").Fields()
	out := make([]string, 0, fields.Len())
	for i := range fields.Len() {
		out = append(out, string(fields.Get(i).Name()))
	}
	return out
}

// Involves reports whether the event names the entity (as actor, target,
// owner, recipient, mob or subject).
func Involves(e *pb.Event, id string) bool {
	if id == "" {
		return false
	}
	switch b := e.GetBody().(type) {
	case *pb.Event_EntityAppeared:
		return b.EntityAppeared.GetEntity().GetId() == id
	case *pb.Event_EntityMoved:
		return b.EntityMoved.GetId() == id
	case *pb.Event_EntityTurned:
		return b.EntityTurned.GetId() == id
	case *pb.Event_EntityHeld:
		return b.EntityHeld.GetId() == id
	case *pb.Event_EntityLeft:
		return b.EntityLeft.GetId() == id
	case *pb.Event_NpcAppeared:
		return b.NpcAppeared.GetNpc().GetId() == id
	case *pb.Event_NpcMoved:
		return b.NpcMoved.GetId() == id
	case *pb.Event_NpcLeft:
		return b.NpcLeft.GetId() == id
	case *pb.Event_Combat:
		return b.Combat.GetAttacker() == id || b.Combat.GetTarget() == id
	case *pb.Event_EncounterOpened:
		return b.EncounterOpened.GetOwner() == id || b.EncounterOpened.GetMob() == id
	case *pb.Event_EncounterClosed:
		return b.EncounterClosed.GetOwner() == id || b.EncounterClosed.GetMob() == id
	case *pb.Event_EncounterLeft:
		return b.EncounterLeft.GetActor() == id || b.EncounterLeft.GetMob() == id
	case *pb.Event_Denied:
		return b.Denied.GetActor() == id || b.Denied.GetTarget() == id
	case *pb.Event_Reward:
		return b.Reward.GetRecipient() == id || b.Reward.GetSource() == id
	case *pb.Event_TargetChanged:
		return b.TargetChanged.GetActor() == id || b.TargetChanged.GetTarget() == id
	case *pb.Event_TargetCleared:
		return b.TargetCleared.GetActor() == id || b.TargetCleared.GetTarget() == id
	case *pb.Event_AutoAttackChanged:
		return b.AutoAttackChanged.GetActor() == id || b.AutoAttackChanged.GetTarget() == id
	case *pb.Event_AutoRetaliateChanged:
		return b.AutoRetaliateChanged.GetActor() == id
	case *pb.Event_ShowHeadgearChanged:
		return b.ShowHeadgearChanged.GetActor() == id
	case *pb.Event_AfkChanged:
		return b.AfkChanged.GetActor() == id
	case *pb.Event_ControlChanged:
		return b.ControlChanged.GetActor() == id
	case *pb.Event_HandoffChanged:
		return b.HandoffChanged.GetActor() == id || b.HandoffChanged.GetBy() == id
	case *pb.Event_HiddenChanged:
		return b.HiddenChanged.GetActor() == id
	case *pb.Event_LootDropped:
		return b.LootDropped.GetMob() == id || b.LootDropped.GetDrop() == id
	case *pb.Event_MobReset:
		return b.MobReset.GetId() == id
	case *pb.Event_Released:
		return b.Released.GetActor() == id
	case *pb.Event_Respawned:
		return b.Respawned.GetActor() == id
	case *pb.Event_Traveled:
		return b.Traveled.GetActor() == id
	case *pb.Event_LootGone:
		return b.LootGone.GetDrop() == id
	case *pb.Event_InstanceOpened:
		return b.InstanceOpened.GetInstance() == id
	case *pb.Event_InstanceOpenFailed:
		return b.InstanceOpenFailed.GetInstance() == id
	case *pb.Event_InstanceEnded:
		return b.InstanceEnded.GetInstance() == id
	case *pb.Event_InstanceClosing:
		return b.InstanceClosing.GetInstance() == id
	case *pb.Event_InstanceCurrent:
		return b.InstanceCurrent.GetInstance() == id
	case *pb.Event_InstanceStirred:
		return b.InstanceStirred.GetActor() == id
	case *pb.Event_InstanceSlots:
		return b.InstanceSlots.GetActor() == id
	case *pb.Event_InstanceJoined:
		return b.InstanceJoined.GetActor() == id || b.InstanceJoined.GetInstance() == id
	case *pb.Event_EntitlementTaken:
		return b.EntitlementTaken.GetActor() == id || b.EntitlementTaken.GetTaker() == id
	case *pb.Event_AbilityUsed:
		return b.AbilityUsed.GetActor() == id || b.AbilityUsed.GetTarget() == id
	case *pb.Event_CastStarted:
		return b.CastStarted.GetActor() == id || b.CastStarted.GetTarget() == id
	case *pb.Event_CastCancelled:
		return b.CastCancelled.GetActor() == id || b.CastCancelled.GetTarget() == id
	case *pb.Event_CastInterrupted:
		return b.CastInterrupted.GetActor() == id || b.CastInterrupted.GetTarget() == id
	case *pb.Event_EffectApplied:
		return b.EffectApplied.GetSource() == id || b.EffectApplied.GetTarget() == id
	case *pb.Event_EffectExpired:
		return b.EffectExpired.GetSource() == id || b.EffectExpired.GetTarget() == id
	case *pb.Event_ResourceChanged:
		return b.ResourceChanged.GetActor() == id
	case *pb.Event_SlotSet:
		return b.SlotSet.GetActor() == id
	case *pb.Event_CombatState:
		return b.CombatState.GetActor() == id || slices.Contains(b.CombatState.GetAttackers(), id)
	case *pb.Event_AttackBegan:
		return b.AttackBegan.GetActor() == id || b.AttackBegan.GetMob() == id
	case *pb.Event_Trade:
		return b.Trade.GetActor() == id || b.Trade.GetTarget() == id
	case *pb.Event_Dialogue:
		return b.Dialogue.GetActor() == id || b.Dialogue.GetNpc() == id
	case *pb.Event_Directions:
		return b.Directions.GetActor() == id || b.Directions.GetNpc() == id
	case *pb.Event_Rekindle:
		return b.Rekindle.GetActor() == id || b.Rekindle.GetNpc() == id
	case *pb.Event_DestinationEnded:
		return b.DestinationEnded.GetActor() == id
	case *pb.Event_Quest:
		return b.Quest.GetQuest() == id
	case *pb.Event_Companion:
		return b.Companion.GetOwner() == id || b.Companion.GetCompanion() == id
	case *pb.Event_WorldEvent:
		return b.WorldEvent.GetEvent() == id
	case *pb.Event_PlaceChanged:
		return b.PlaceChanged.GetActor() == id
	case *pb.Event_ObjectiveHints:
		return b.ObjectiveHints.GetActor() == id
	case *pb.Event_CharacterSheet:
		return b.CharacterSheet.GetActor() == id
	case *pb.Event_ItemFacts:
		return b.ItemFacts.GetActor() == id
	case *pb.Event_LevelUp:
		return b.LevelUp.GetActor() == id
	case *pb.Event_HandIn:
		return b.HandIn.GetActor() == id
	case *pb.Event_RoundStarted:
		return slices.Contains(b.RoundStarted.GetSubmitted(), id)
	case *pb.Event_RoundResolved:
		return slices.Contains(b.RoundResolved.GetSubmitted(), id)
	}
	return false
}

// DescribeEvent is a compact, readable line for an event, reasons included:
// "#41 t=12300ms combat: hit orc-1 -> c1 for 7".
func DescribeEvent(e *pb.Event) string {
	var d string
	switch b := e.GetBody().(type) {
	case *pb.Event_EntityAppeared:
		en := b.EntityAppeared.GetEntity()
		d = fmt.Sprintf("%s %q (%s) came into view at %s", en.GetId(), en.GetName(), kindName(en.GetKind()), posString(en.GetPos()))
	case *pb.Event_EntityMoved:
		d = fmt.Sprintf("%s moved to %s", b.EntityMoved.GetId(), posString(b.EntityMoved.GetPos()))
	case *pb.Event_EntityTurned:
		d = fmt.Sprintf("%s turned to %d°", b.EntityTurned.GetId(), b.EntityTurned.GetHeadingDeg())
	case *pb.Event_EntityHeld:
		if g := b.EntityHeld.GetVisibleGear(); g != nil {
			d = fmt.Sprintf("%s now wears %s; %s", b.EntityHeld.GetId(), WornPhrase(g, true), LookHeldClause(b.EntityHeld.GetHeld(), g)+LightClause(g, b.EntityHeld.GetHeld()))
		} else {
			d = fmt.Sprintf("%s now holds %s", b.EntityHeld.GetId(), heldString(b.EntityHeld.GetHeld()))
		}
	case *pb.Event_EntityLeft:
		d = fmt.Sprintf("%s left view", b.EntityLeft.GetId())
	case *pb.Event_NpcAppeared:
		n := b.NpcAppeared.GetNpc()
		d = fmt.Sprintf("%s %q (%s) came into view at %s", n.GetId(), n.GetName(), n.GetRole(), posString(n.GetPos()))
	case *pb.Event_NpcMoved:
		d = fmt.Sprintf("%s moved to %s", b.NpcMoved.GetId(), posString(b.NpcMoved.GetPos()))
	case *pb.Event_NpcLeft:
		d = fmt.Sprintf("%s left view", b.NpcLeft.GetId())
	case *pb.Event_Combat:
		c := b.Combat
		switch c.GetKind() {
		case pb.CombatKind_COMBAT_KIND_HIT:
			d = fmt.Sprintf("%s hit %s for %d", c.GetAttacker(), c.GetTarget(), c.GetAmount())
			if c.GetAbility() != "" {
				d += " with " + c.GetAbility()
				if c.GetSchool() != "" {
					d += " (" + c.GetSchool() + ")"
				}
			}
			if c.GetCritical() {
				d += " (critical)"
			}
			if c.GetPeriodic() {
				d += " over time"
			}
		case pb.CombatKind_COMBAT_KIND_MISS:
			d = fmt.Sprintf("%s missed %s", c.GetAttacker(), c.GetTarget())
			if c.GetAbility() != "" {
				d += " with " + c.GetAbility()
			}
		case pb.CombatKind_COMBAT_KIND_ABSORB:
			d = fmt.Sprintf("%s's shield absorbed %d of %s's damage", c.GetTarget(), c.GetAmount(), c.GetAttacker())
		case pb.CombatKind_COMBAT_KIND_DEATH:
			d = fmt.Sprintf("%s died (killed by %s)", c.GetTarget(), c.GetAttacker())
		case pb.CombatKind_COMBAT_KIND_HEAL:
			d = fmt.Sprintf("%s healed %d", c.GetTarget(), c.GetAmount())
			if c.GetAttacker() != "" {
				d = fmt.Sprintf("%s healed %s for %d with %s", c.GetAttacker(), c.GetTarget(), c.GetAmount(), c.GetAbility())
				if c.GetPeriodic() {
					d += " over time"
				}
			}
		default:
			d = "unspecified combat"
		}
	case *pb.Event_EncounterOpened:
		o := b.EncounterOpened
		d = fmt.Sprintf("encounter %s: %s owns the fight with %s", o.GetId(), o.GetOwner(), o.GetMob())
	case *pb.Event_EncounterClosed:
		o := b.EncounterClosed
		d = fmt.Sprintf("encounter %s with %s closed (reason: %s)", o.GetId(), o.GetMob(), o.GetReason())
	case *pb.Event_EncounterLeft:
		o := b.EncounterLeft
		d = fmt.Sprintf("%s left encounter %s with %s", o.GetActor(), o.GetId(), o.GetMob())
	case *pb.Event_Denied:
		o := b.Denied
		d = fmt.Sprintf("DENIED %s by %s on %q (reason: %s)", o.GetIntent(), o.GetActor(), o.GetTarget(), o.GetReason())
	case *pb.Event_Reward:
		w := b.Reward
		switch w.GetKind() {
		case "loot":
			d = fmt.Sprintf("%s received item %s from %s", w.GetRecipient(), ItemLabel(w.GetItemInfo(), w.GetItem()), w.GetSource())
		case "crowns":
			d = fmt.Sprintf("%s received %d crowns from %s", w.GetRecipient(), w.GetAmount(), w.GetSource())
		case "buy":
			d = fmt.Sprintf("%s bought %s x%s from %s for %d crowns", w.GetRecipient(), ItemLabel(w.GetItemInfo(), w.GetItem()), w.GetDetail(), w.GetSource(), w.GetAmount())
		case "sell":
			d = fmt.Sprintf("%s sold %s to %s for %d crowns", w.GetRecipient(), ItemLabel(w.GetItemInfo(), w.GetItem()), w.GetSource(), w.GetAmount())
		case "train":
			d = fmt.Sprintf("%s learned %s from %s for %d crowns", w.GetRecipient(), w.GetDetail(), w.GetSource(), w.GetAmount())
		case "bind":
			d = fmt.Sprintf("%s bound at %s for %d crowns", w.GetRecipient(), w.GetSource(), w.GetAmount())
		case "fee":
			d = fmt.Sprintf("%s paid an entry fee of %d crowns", w.GetRecipient(), w.GetAmount())
		case "refund":
			d = fmt.Sprintf("%s was refunded the entry fee of %d crowns: the instance could not be opened", w.GetRecipient(), w.GetAmount())
		case "equip":
			d = fmt.Sprintf("%s changed gear: %s (%s)", w.GetRecipient(), w.GetItem(), w.GetDetail())
		case "bank":
			d = fmt.Sprintf("%s banked: %s %s", w.GetRecipient(), w.GetDetail(), w.GetItem())
		case "trade":
			d = fmt.Sprintf("the trade between %s and %s is saved", w.GetRecipient(), w.GetSource())
		case "contract_accept":
			d = fmt.Sprintf("%s took the contract %s from %s", w.GetRecipient(), w.GetDetail(), w.GetSource())
		case "contract_abandon":
			d = fmt.Sprintf("%s gave up the contract %s", w.GetRecipient(), w.GetDetail())
		case "contract_progress":
			d = fmt.Sprintf("%s: contract %s is at %d", w.GetRecipient(), w.GetDetail(), w.GetAmount())
		case "contract_turn_in", "world_event":
			what := "turned in the contract"
			if w.GetKind() == "world_event" {
				what = "was paid for taking part in the world event"
			}
			d = fmt.Sprintf("%s %s %s: %d xp, %d crowns", w.GetRecipient(), what, w.GetDetail(), w.GetXp(), w.GetAmount())
			if w.GetItem() != "" {
				d += ", " + ItemLabel(w.GetItemInfo(), w.GetItem())
			}
			if w.GetLevel() > 0 {
				d += fmt.Sprintf(" (now level %d)", w.GetLevel())
			}
		case "quest":
			d = questRewardText(w)
		case "personal":
			d = fmt.Sprintf("%s took this account's %s %s", w.GetRecipient(), w.GetDetail(), w.GetEntitlement())
			if w.GetItem() != "" {
				d += ": " + ItemLabel(w.GetItemInfo(), w.GetItem())
			}
		default:
			d = fmt.Sprintf("%s received %d %s from %s", w.GetRecipient(), w.GetAmount(), w.GetKind(), w.GetSource())
		}
	case *pb.Event_Dialogue:
		o := b.Dialogue
		var opts []string
		for _, op := range o.GetOptions() {
			if op.GetAction() == "" {
				opts = append(opts, op.GetLabel())
			} else {
				opts = append(opts, op.GetLabel()+" ("+op.GetAction()+")")
			}
		}
		d = fmt.Sprintf("%s says %q; options: %s", o.GetNpc(), strings.Join(DialogueLines(o), " / "), names(opts))
		if st := StandingText(o.GetStanding()); st != "" {
			d += "; standing: " + st
		}
	case *pb.Event_WorldEvent:
		o := b.WorldEvent
		label := o.GetEvent()
		if o.GetName() != "" {
			label = fmt.Sprintf("%s (%s)", o.GetName(), o.GetEvent())
		}
		d = fmt.Sprintf("world event %s %s: %s", label, o.GetKind(), o.GetText())
		if k, ok := strings.CutPrefix(o.GetKind(), "trouble_"); ok { // a recurring trouble: its contracts and words are on only while it is started
			d = fmt.Sprintf("trouble %s %s: %s", label, k, o.GetText())
			if k == "started" && o.GetEndsInMs() > 0 { // the server says when its window ends
				d += fmt.Sprintf(" (on for %d min more)", max(1, (o.GetEndsInMs()+59_999)/60_000))
			}
		}
		if o.GetKind() == "leak" || o.GetKind() == "won" || o.GetKind() == "lost" {
			d += fmt.Sprintf(" (%d got through)", o.GetLeaks())
		}
	case *pb.Event_RulesTick:
		d = "rules tick"
	case *pb.Event_SpaceChanged:
		d = fmt.Sprintf("now in space %s", b.SpaceChanged.GetSpace())
	case *pb.Event_TargetChanged:
		if t := b.TargetChanged.GetTarget(); t != "" {
			d = fmt.Sprintf("%s targeted %s", b.TargetChanged.GetActor(), t)
		} else {
			d = fmt.Sprintf("%s cleared the target", b.TargetChanged.GetActor())
		}
	case *pb.Event_TargetCleared:
		o := b.TargetCleared
		d = fmt.Sprintf("%s's target %s was cleared (reason: %s)", o.GetActor(), o.GetTarget(), o.GetReason())
	case *pb.Event_AutoAttackChanged:
		o := b.AutoAttackChanged
		d = fmt.Sprintf("%s auto-attack %s (target %q)", o.GetActor(), onOff(o.GetOn()), o.GetTarget())
	case *pb.Event_AfkChanged:
		o := b.AfkChanged
		d = fmt.Sprintf("%s AFK %s", o.GetActor(), onOff(o.GetOn()))
	case *pb.Event_ControlChanged:
		o := b.ControlChanged
		d = fmt.Sprintf("%s is driven by %s", o.GetActor(), controlWord(o.GetControl()))
	case *pb.Event_HandoffChanged:
		o := b.HandoffChanged
		d = fmt.Sprintf("%s's turn-based handoff: %s (round %d)", o.GetActor(), o.GetState(), o.GetRound())
		if o.GetBy() != "" {
			d += " by " + o.GetBy()
		}
	case *pb.Event_HiddenChanged:
		o := b.HiddenChanged
		d = fmt.Sprintf("%s hidden %s", o.GetActor(), onOff(o.GetOn()))
	case *pb.Event_AutoRetaliateChanged:
		o := b.AutoRetaliateChanged
		d = fmt.Sprintf("%s auto-retaliate %s", o.GetActor(), onOff(o.GetOn()))
	case *pb.Event_ShowHeadgearChanged:
		o := b.ShowHeadgearChanged
		d = fmt.Sprintf("%s show headgear %s", o.GetActor(), onOff(o.GetOn()))
	case *pb.Event_Trade:
		o := b.Trade
		d = fmt.Sprintf("trade %s: %s with %s", o.GetKind(), o.GetActor(), o.GetTarget())
		if o.GetItem() != "" {
			d += " item " + o.GetItem()
		}
		if o.GetAmount() != 0 {
			d += fmt.Sprintf(" crowns %d", o.GetAmount())
		}
		if o.GetReason() != "" {
			d += " (" + o.GetReason() + ")"
		}
	case *pb.Event_LootDropped:
		o := b.LootDropped
		if o.GetItem() == "" {
			d = fmt.Sprintf("%s dropped %d crowns as %s at %s", o.GetMob(), o.GetCrowns(), o.GetDrop(), posString(o.GetPos()))
		} else {
			d = fmt.Sprintf("%s dropped %s as %s at %s", o.GetMob(), o.GetItem(), o.GetDrop(), posString(o.GetPos()))
			if o.GetItemInfo() != nil {
				d += ": " + ItemLabel(o.GetItemInfo(), o.GetItem())
			}
		}
		if !o.GetCanLoot() {
			d += " (not yours to loot)"
		}
	case *pb.Event_Released:
		d = fmt.Sprintf("%s released and respawns in %d ms", b.Released.GetActor(), b.Released.GetRespawnInMs())
	case *pb.Event_Respawned:
		o := b.Respawned
		d = fmt.Sprintf("%s respawned at %s with %d hp", o.GetActor(), posString(o.GetPos()), o.GetHp())
	case *pb.Event_Traveled:
		o := b.Traveled
		d = fmt.Sprintf("%s traveled to %s", o.GetActor(), posString(o.GetPos()))
	case *pb.Event_LootGone:
		d = fmt.Sprintf("drop %s is gone (%s)", b.LootGone.GetDrop(), b.LootGone.GetReason())
	case *pb.Event_InstanceOpened:
		o := b.InstanceOpened
		d = fmt.Sprintf("instance %s opened from preset %s (party cap %d); enter it with use_door", o.GetInstance(), o.GetPreset(), o.GetPartyCap())
		if o.GetSlots() > 0 { // slots and the group tier are fixed for the whole run
			d += fmt.Sprintf("; %d slots for %d players, fixed now", o.GetSlots(), o.GetPlayers())
			if o.GetGroupTier() != "" {
				d += ", group tier " + o.GetGroupTier()
			}
		}
	case *pb.Event_InstanceStirred:
		d = b.InstanceStirred.GetText()
	case *pb.Event_InstanceSlots:
		var hs []string
		for _, h := range b.InstanceSlots.GetHolders() {
			hs = append(hs, fmt.Sprintf("%d %s %s (%s)", h.GetSlot(), h.GetPlayer(), h.GetName(), h.GetState()))
		}
		d = "the instance's slots changed: " + strings.Join(hs, "; ")
	case *pb.Event_InstanceJoined:
		o := b.InstanceJoined
		d = fmt.Sprintf("%s joined instance %s (preset %s, tier %s): %d players", o.GetActor(), o.GetInstance(), o.GetPreset(), o.GetTier(), o.GetPlayers())
		if o.GetGroupTier() != "" {
			d += ", group tier " + o.GetGroupTier()
		}
		if o.GetStirred() > 0 {
			d += ", stirred"
		}
	case *pb.Event_EntitlementTaken:
		o := b.EntitlementTaken
		d = fmt.Sprintf("%s took this account's %s %s", o.GetTaker(), o.GetKind(), o.GetEntitlement())
	case *pb.Event_InstanceOpenFailed:
		o := b.InstanceOpenFailed
		d = fmt.Sprintf("the instance could not be opened (reason: %s)", o.GetReason())
		if o.GetInstance() != "" {
			d += fmt.Sprintf("; %s is already open", o.GetInstance())
		}
		if o.GetName() != "" {
			d += fmt.Sprintf(" (%s: the party's, and only its leader starts another)", o.GetName())
		}
	case *pb.Event_InstanceEnded:
		d = fmt.Sprintf("instance %s ended (reason: %s)", b.InstanceEnded.GetInstance(), b.InstanceEnded.GetReason())
	case *pb.Event_InstanceClosing:
		o := b.InstanceClosing
		d = fmt.Sprintf("instance %s (%s) was closed by its leader: it ends in %d seconds, and everyone inside is taken to the entrance", o.GetInstance(), o.GetName(), o.GetSeconds())
	case *pb.Event_InstanceCurrent:
		o := b.InstanceCurrent
		if o.GetInstance() == "" {
			d = "you hold no place in an instance: opening or joining one replaces nothing"
		} else {
			d = fmt.Sprintf("your current instance is %s (%s); opening another would %s it, and joining another group's leaves it", o.GetInstance(), o.GetName(), o.GetReplace())
		}
	case *pb.Event_RoundStarted:
		o := b.RoundStarted
		d = fmt.Sprintf("round %d is open for %d; game time is paused until everyone has submitted a plan or the deadline passes (%s); submitted so far: %s", o.GetRound(), o.GetParticipants(), time.UnixMilli(o.GetDeadlineMs()).UTC().Format(time.RFC3339), names(o.GetSubmitted()))
	case *pb.Event_RoundResolved:
		o := b.RoundResolved
		var plays []string
		for _, p := range o.GetPlays() {
			plays = append(plays, p.GetCharacter()+" "+p.GetSource())
		}
		d = fmt.Sprintf("round %d ran with %d (waited for: %s); plans of their own from: %s; played: %s", o.GetRound(), o.GetParticipants(), o.GetReason(), names(o.GetSubmitted()), names(plays))
	case *pb.Event_AbilityUsed:
		o := b.AbilityUsed
		d = fmt.Sprintf("%s used %s (slot %d) on %s", o.GetActor(), o.GetAbility(), o.GetSlot(), o.GetTarget())
		if o.GetReason() == ToggledOff { // a stance turned off, or a stealth ended by its second use
			d += " (reason: " + ToggledOff + ")"
		}
	case *pb.Event_CastStarted:
		o := b.CastStarted
		d = fmt.Sprintf("%s began casting %s on %s (%d ms)", o.GetActor(), o.GetAbility(), o.GetTarget(), o.GetCastMs())
		if o.GetLandsInRound() > 0 {
			d += fmt.Sprintf("; it lands in round %d", o.GetLandsInRound())
		}
	case *pb.Event_CastCancelled:
		o := b.CastCancelled
		d = fmt.Sprintf("%s's cast of %s was cancelled (reason: %s)", o.GetActor(), o.GetAbility(), o.GetReason())
	case *pb.Event_CastInterrupted:
		o := b.CastInterrupted
		d = fmt.Sprintf("%s's cast of %s was interrupted (reason: %s)", o.GetActor(), o.GetAbility(), o.GetReason())
	case *pb.Event_EffectApplied:
		o := b.EffectApplied
		d = fmt.Sprintf("%s from %s's %s lies on %s", o.GetKind(), o.GetSource(), o.GetAbility(), o.GetTarget())
		if o.GetStat() != "" {
			d += " (" + o.GetStat() + ")"
		}
		if len(o.GetTags()) > 0 {
			d += " [" + strings.Join(o.GetTags(), ", ") + "]"
		}
		if o.GetDurationMs() > 0 {
			d += fmt.Sprintf(" for %d ms", o.GetDurationMs())
		}
	case *pb.Event_EffectExpired:
		o := b.EffectExpired
		d = fmt.Sprintf("%s from %s's %s ended on %s", o.GetKind(), o.GetSource(), o.GetAbility(), o.GetTarget())
		switch o.GetReason() { // the wording of core.RootEndLine; the toolkit may not import core
		case "broken":
			d = fmt.Sprintf("%s breaks free of %s", o.GetTarget(), o.GetAbility())
		case "resisted":
			d = fmt.Sprintf("%s resists %s", o.GetTarget(), o.GetAbility())
		case ToggledOff, "drained": // a toggle's end, and a stealth's ended by its second use
			d += " (reason: " + o.GetReason() + ")"
		}
	case *pb.Event_ResourceChanged:
		o := b.ResourceChanged
		d = fmt.Sprintf("%s %s %+d (%s)", o.GetActor(), o.GetResource(), o.GetDelta(), o.GetReason())
	case *pb.Event_SlotSet:
		o := b.SlotSet
		d = fmt.Sprintf("%s set slot %d to %q", o.GetActor(), o.GetSlot(), o.GetAbility())
	case *pb.Event_CombatState:
		o := b.CombatState
		if o.GetInCombat() {
			d = fmt.Sprintf("%s is in combat with %s", o.GetActor(), strings.Join(o.GetAttackers(), ", "))
		} else {
			d = fmt.Sprintf("%s is out of combat", o.GetActor())
		}
	case *pb.Event_AttackBegan:
		d = AttackText(b.AttackBegan)
	case *pb.Event_Quest:
		o := b.Quest
		switch o.GetReason() {
		case "offered":
			d = fmt.Sprintf("quest %q offered: %s", o.GetName(), o.GetText())
		case "step":
			d = fmt.Sprintf("quest %q step %d done%s; next: %s", o.GetName(), o.GetStep(), rewardText(o.GetReward()), o.GetText())
		case "done":
			d = fmt.Sprintf("quest %q finished%s", o.GetName(), rewardText(o.GetReward()))
		case "dismissed":
			d = fmt.Sprintf("quest %q dismissed", o.GetName())
		case "credit_away":
			d = fmt.Sprintf("quest %q step %d: %s", o.GetName(), o.GetStep(), o.GetText())
		case "pointer", "notice": // where the next quest is, or a line about a quest held, in the server's words
			d = o.GetText()
		default:
			d = fmt.Sprintf("quest %q %s", o.GetName(), o.GetReason())
		}
	case *pb.Event_Companion:
		o := b.Companion
		switch o.GetReason() {
		case "summoned":
			d = fmt.Sprintf("%s's companion %s (%s) came to its side", o.GetOwner(), o.GetCompanion(), o.GetText())
		case "back":
			d = fmt.Sprintf("%s is back, and so is its companion %s (%s)", o.GetOwner(), o.GetCompanion(), o.GetText())
		case "dismissed":
			d = fmt.Sprintf("%s sent its companion away", o.GetOwner())
		case "away":
			d = fmt.Sprintf("%s's connection dropped and its companion %s went too", o.GetOwner(), o.GetCompanion())
		case "stance":
			d = fmt.Sprintf("%s's companion is now on %s", o.GetOwner(), o.GetText())
		case "role":
			d = fmt.Sprintf("%s's companion is now a %s", o.GetOwner(), o.GetText())
		case "order":
			d = fmt.Sprintf("%s ordered its companion: %s", o.GetOwner(), o.GetText())
		case "unlocked":
			d = fmt.Sprintf("%s has earned a house companion: choose its role at the Watch Captain", o.GetOwner())
		case "level":
			d = fmt.Sprintf("%s's companion %s (%s) is now level %d", o.GetOwner(), o.GetCompanion(), o.GetText(), o.GetAmount())
		default:
			d = fmt.Sprintf("%s's companion: %s", o.GetOwner(), o.GetReason())
		}
	case *pb.Event_MobReset:
		d = fmt.Sprintf("%s reset to %d hp", b.MobReset.GetId(), b.MobReset.GetHp())
	case *pb.Event_PlaceChanged:
		d = fmt.Sprintf("%s is now in %q", b.PlaceChanged.GetActor(), b.PlaceChanged.GetPlace())
		// An entry line rides on the event's text; the plain enter and
		// leave words add nothing to the description.
		if t := e.GetText(); t != "" && !strings.HasPrefix(t, "You enter ") && !strings.HasPrefix(t, "You leave ") {
			d += ": " + t
		}
	case *pb.Event_Directions:
		d = fmt.Sprintf("%s lists %d places to go", b.Directions.GetNpc(), len(b.Directions.GetEntries()))
	case *pb.Event_DestinationEnded:
		d = b.DestinationEnded.GetText()
	case *pb.Event_Rekindle:
		d = b.Rekindle.GetText()
	case *pb.Event_ObjectiveHints:
		d = fmt.Sprintf("%s has %d objective hints", b.ObjectiveHints.GetActor(), len(b.ObjectiveHints.GetHints()))
	case *pb.Event_CharacterSheet:
		d = fmt.Sprintf("%s's sheet changed: %s", b.CharacterSheet.GetActor(), SwingText(b.CharacterSheet.GetSheet()))
	case *pb.Event_ItemFacts:
		d = fmt.Sprintf("%s has the facts of %d items", b.ItemFacts.GetActor(), len(b.ItemFacts.GetFacts()))
	case *pb.Event_LevelUp:
		o := b.LevelUp
		d = fmt.Sprintf("%s reached level %d (health %d to %d, mana %d to %d)", o.GetActor(), o.GetLevel(), o.GetHpBefore(), o.GetHpAfter(), o.GetManaBefore(), o.GetManaAfter())
		for _, g := range o.GetGains() {
			d += fmt.Sprintf(", %s +%d", g.GetName(), g.GetAmount())
		}
		for _, tr := range o.GetTrainable() {
			d += fmt.Sprintf("; can train %s (%s) from %s (%s) for %d crowns", tr.GetName(), tr.GetAbility(), tr.GetTrainerName(), tr.GetTrainer(), tr.GetCost())
		}
	case *pb.Event_HandIn:
		o := b.HandIn
		d = fmt.Sprintf("%s handed in the %s %q: %d xp, %d crowns", o.GetActor(), strings.ReplaceAll(o.GetKind(), "_", " "), o.GetName(), o.GetXp(), o.GetCrowns())
		if o.GetItem() != "" {
			d += ", " + o.GetItem()
		}
		if o.GetLevelUp() != nil {
			d += fmt.Sprintf(" (now level %d)", o.GetLevelUp().GetLevel())
		}
	default:
		d = "an event this toolkit does not know"
	}
	if t := e.GetText(); t != "" {
		// The server's own words: names, no coordinates. They come first;
		// the line after them keeps the ids a program reads, unchanged and last.
		d = t + " — " + d
	}
	return fmt.Sprintf("#%d t=%dms %s: %s", e.GetSeq(), e.GetGameTimeMs(), EventKind(e), d)
}

// ItemLabel is an item as the protocol describes it: its id with its name, tier
// and binding ("scuttler-blade (Scuttler Blade, rare, bind on pickup)"), or the
// id alone when the event came without the details.
func ItemLabel(info *pb.ItemInfo, id string) string {
	if info == nil {
		return id
	}
	label := id + " (" + info.GetName() + ", " + info.GetTier()
	if info.GetBindOnPickup() {
		label += ", bind on pickup"
	}
	if info.GetTest() {
		label += ", test"
	}
	return label + ")"
}

func names(ids []string) string {
	if len(ids) == 0 {
		return "nobody"
	}
	return strings.Join(ids, ", ")
}

func kindName(k pb.EntityKind) string {
	return strings.ToLower(strings.TrimPrefix(k.String(), "ENTITY_KIND_"))
}

func posString(p *pb.Pos) string { return fmt.Sprintf("(%d,%d)", p.GetX(), p.GetY()) }

func onOff(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

// EventReason is the reason an event carries, if it carries one: a denial, a
// closed encounter, a cleared target.
func EventReason(e *pb.Event) string {
	switch b := e.GetBody().(type) {
	case *pb.Event_Denied:
		return b.Denied.GetReason()
	case *pb.Event_EncounterClosed:
		return b.EncounterClosed.GetReason()
	case *pb.Event_TargetCleared:
		return b.TargetCleared.GetReason()
	case *pb.Event_LootGone:
		return b.LootGone.GetReason()
	case *pb.Event_InstanceOpenFailed:
		return b.InstanceOpenFailed.GetReason()
	case *pb.Event_InstanceEnded:
		return b.InstanceEnded.GetReason()
	case *pb.Event_RoundResolved:
		return b.RoundResolved.GetReason()
	case *pb.Event_CastCancelled:
		return b.CastCancelled.GetReason()
	case *pb.Event_CastInterrupted:
		return b.CastInterrupted.GetReason()
	case *pb.Event_ResourceChanged:
		return b.ResourceChanged.GetReason()
	case *pb.Event_Trade:
		return b.Trade.GetReason()
	}
	return ""
}

// rewardText is " (paid 20 xp, 15 crowns, an item)" for a reward, empty for none.
func rewardText(r *pb.RewardInfo) string {
	var parts []string
	if r.GetXp() > 0 {
		parts = append(parts, fmt.Sprintf("%d xp", r.GetXp()))
	}
	if r.GetCrowns() > 0 {
		parts = append(parts, fmt.Sprintf("%d crowns", r.GetCrowns()))
	}
	if r.GetItem() != "" {
		parts = append(parts, r.GetItem())
	}
	if len(parts) == 0 {
		return ""
	}
	return " (paid " + strings.Join(parts, ", ") + ")"
}

// AttackText is the line for a mob that began attacking the character:
// "Hedge Brigand (lvl 4, hard) began attacking <id>", with "DANGER: " first when
// the mob is hard or deadly to it.
func AttackText(o *pb.AttackBegan) string {
	d := fmt.Sprintf("%s (lvl %d, %s) began attacking %s", o.GetName(), o.GetLevel(), o.GetCon(), o.GetActor())
	if o.GetDanger() {
		d = "DANGER: " + d
	}
	return d
}

// heldString is what the held forms of an entity say in a few words.
func heldString(h *pb.HeldForms) string {
	hand := func(name string, f *pb.ItemForm) string {
		if f == nil {
			return ""
		}
		return fmt.Sprintf("%s: %s %.1fm", name, f.GetFamily(), f.GetLengthM())
	}
	var parts []string
	for _, p := range []string{hand("main", h.GetMain()), hand("off", h.GetOff())} {
		if p != "" {
			parts = append(parts, p)
		}
	}
	if len(parts) == 0 {
		return "nothing with a form"
	}
	return strings.Join(parts, ", ")
}

// questRewardText is the ledger's record of a quest chain's change (its detail
// "<chain>:<what>"), with what it paid, if anything: "brann finished the quest
// first-steps: 5 xp, 4 crowns".
func questRewardText(w *pb.Reward) string {
	chain, what, _ := strings.Cut(w.GetDetail(), ":")
	if chain == "" {
		chain = "(unnamed)"
	}
	who := w.GetRecipient()
	var d string
	switch what {
	case "offered":
		d = fmt.Sprintf("%s was offered the quest %s", who, chain)
	case "talked":
		d = fmt.Sprintf("%s spoke to someone for the quest %s", who, chain)
	case "kill":
		return fmt.Sprintf("%s: the quest %s counts %d kill(s)", who, chain, w.GetAmount())
	case "took":
		return fmt.Sprintf("%s handed over %d item(s) for the quest %s", who, w.GetAmount(), chain)
	case "step":
		d = fmt.Sprintf("%s did a step of the quest %s", who, chain)
	case "done":
		d = fmt.Sprintf("%s finished the quest %s", who, chain)
	case "dismissed":
		d = fmt.Sprintf("%s dismissed the quest %s", who, chain)
	default:
		d = fmt.Sprintf("%s: the quest %s changed (%s)", who, chain, what)
	}
	var pay []string
	if w.GetXp() > 0 {
		pay = append(pay, fmt.Sprintf("%d xp", w.GetXp()))
	}
	if w.GetAmount() > 0 {
		pay = append(pay, fmt.Sprintf("%d crowns", w.GetAmount()))
	}
	if w.GetItem() != "" {
		pay = append(pay, ItemLabel(w.GetItemInfo(), w.GetItem()))
	}
	if len(pay) > 0 {
		d += ": " + strings.Join(pay, ", ")
	}
	if w.GetLevel() > 0 {
		d += fmt.Sprintf(" (now level %d)", w.GetLevel())
	}
	return d
}

// controlWord names a control state for an event line.
func controlWord(c pb.Control) string {
	switch c {
	case pb.Control_CONTROL_PARTNER:
		return "an agent, as a partner to its player"
	case pb.Control_CONTROL_ON_ITS_OWN:
		return "an agent on its own"
	case pb.Control_CONTROL_STAND_IN:
		return "an agent standing in"
	case pb.Control_CONTROL_ASSIGNMENT:
		return "the server, on an assignment"
	}
	return "a person"
}
