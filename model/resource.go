// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package model

import "strings"

// The pool a class spends: "mana", "endurance" or "none", as the
// server's class menu and the character sheet say. The terminal names the
// pool by it; it decides no rule.

// ResourceOf is the pool the class with that id spends, "" when the menu does
// not say (an older server, or a class it does not list).
func (m *Model) ResourceOf(class string) string {
	if class == "" {
		return ""
	}
	return m.Class(class).GetResource()
}

// SelfResource is the character's own pool: the sheet's word, else its class's.
func (m *Model) SelfResource() string {
	if r := m.Self.Sheet.GetResource(); r != "" {
		return r
	}
	return m.ResourceOf(m.Self.Class)
}

// classOfName is the class of the character with that name, from what is in
// view, else from the who list; "" when unknown.
func (m *Model) classOfName(name string) string {
	if id := m.playerID(name); id != "" {
		if g := m.Group[id]; g != nil && g.Entity.GetClass() != "" {
			return g.Entity.GetClass()
		}
		if e := m.Entities[id]; e.GetClass() != "" {
			return e.GetClass()
		}
	}
	return m.Social.Known[Key(name)].Class
}

// EntityResource is the pool of the entity with that id (in the group or in
// view), "" when unknown.
func (m *Model) EntityResource(id string) string {
	if g := m.Group[id]; g != nil {
		return m.ResourceOf(g.Entity.GetClass())
	}
	return m.ResourceOf(m.Entities[id].GetClass())
}

// OwnPoolWord is the word for the character's own pool in the terminal's own
// sentences: "endurance" for an endurance class, else "mana".
func (m *Model) OwnPoolWord() string {
	if m.SelfResource() == "endurance" {
		return "endurance"
	}
	return "mana"
}

// Pooled is a sentence the terminal words itself about the character's own
// pool, with " mana" said as " endurance" for an endurance class. A
// reason code in it, such as no_mana, stays as the server named it.
func (m *Model) Pooled(s string) string {
	if m.OwnPoolWord() != "endurance" {
		return s
	}
	return strings.ReplaceAll(s, " mana", " endurance")
}
