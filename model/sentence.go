// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package model

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Sentence is a status or log line as a whole sentence (rule
// 72): its first letter a capital and a full stop at its end, the words
// otherwise as they are. A line that already ends a sentence ("." "!" "?" "…"),
// or ends in a colon that leads on, keeps its end; one that opens with a
// command ("/world") or a number keeps its first word.
func Sentence(s string) string {
	t := strings.TrimRight(s, " ")
	if t == "" {
		return s
	}
	r, n := utf8.DecodeRuneInString(t)
	first, _, _ := strings.Cut(t, " ")
	if unicode.IsLower(r) && !strings.ContainsAny(first, "-_0123456789") { // an id keeps its case
		t = string(unicode.ToUpper(r)) + t[n:]
	}
	last, _ := utf8.DecodeLastRuneInString(t)
	switch last {
	case '.', '!', '?', '…', ':':
		return t
	case '"', '\'', ')':
		if p, _ := utf8.DecodeLastRuneInString(strings.TrimRight(t, "\"')")); p == '.' || p == '!' || p == '?' {
			return t
		}
	}
	return t + "."
}
