// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package model_test

import (
	"go/scanner"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/ZehenForever/seq-tui/model"
)

// The refusals say the server's signed words for the same code,
// with no code beside them.
func TestRefusalsSayTheServersWords(t *testing.T) {
	for code, want := range map[string]string{
		"not_in_instance": "You're not in an instance.",
		"no_mana":         "You don't have enough mana or endurance for that.",
		"on_cooldown":     "That ability isn't ready yet",
		"party_too_large": "Your party is too large for that instance.",
		"plan_required":   "This place is played in turns. Add what you want to do to your plan, then submit it.",
		"no_instance":     "There's no instance open there.",
		"out_of_reach":    "You're too far from the door to use it",
		"not_for_sale":    "That isn't sold here.",
		"unknown_target":  "You can't see that from here",
		"not_eligible":    "You can't Rekindle yet. Reach the highest level and defeat the gate's foe first.",
		"offline_where":   "Away work is set in a town or at your bind point.", // the server has no words: the terminal's own
		"not_a_code":      "not_a_code",
	} {
		if got := model.Words(code); got != want {
			t.Errorf("%s: %q, want %q", code, got, want)
		}
	}
}

func TestSentence(t *testing.T) {
	for in, want := range map[string]string{
		"you left the party":        "You left the party.",
		"You left the party.":       "You left the party.",
		"is it?":                    "Is it?",
		"instance opened (up to 4)": "Instance opened (up to 4).",
		"tui-ann-1: message 3":      "tui-ann-1: message 3.",
		"":                          "",
	} {
		if got := model.Sentence(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

// No player text of the terminal holds "usage:" (rule 75), a reason code in
// brackets (rule 71), or "ooc" but in a command's name (rule 73). The string
// literals of the client's packages are read with the tokenizer: a literal with
// no space in it is a key or an id, not words.
func TestNoPlayerTextHoldsUsageACodeOrOoc(t *testing.T) {
	code := regexp.MustCompile(`\([a-z]+_[a-z_]+\)`)
	ooc := regexp.MustCompile(`(?i)(^|[^/a-z])ooc\b`)
	for _, dir := range []string{"../model", "../app", "../screen", "../client"} {
		files, _ := filepath.Glob(filepath.Join(dir, "*.go"))
		for _, f := range files {
			if strings.HasSuffix(f, "_test.go") {
				continue
			}
			src, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			var s scanner.Scanner
			fs := token.NewFileSet()
			s.Init(fs.AddFile(f, -1, len(src)), src, nil, 0)
			for {
				pos, tok, lit := s.Scan()
				if tok == token.EOF {
					break
				}
				if tok != token.STRING {
					continue
				}
				text, err := strconv.Unquote(lit)
				if err != nil || !strings.Contains(text, " ") {
					continue
				}
				if strings.Contains(strings.ToLower(text), "usage:") || code.MatchString(text) || ooc.MatchString(text) {
					t.Errorf("%s: %q", fs.Position(pos), text)
				}
			}
		}
	}
	for _, c := range []string{"no_mana", "bad_name", "name_taken", "offline_kind", "not_in_instance"} {
		if w := model.Words(c); strings.Contains(w, "(") || strings.Contains(w, c) {
			t.Errorf("%s: %q", c, w)
		}
	}
}
