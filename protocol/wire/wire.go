// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

// Package wire holds the names of the client protocol that are not messages:
// the version a build speaks and the optional features a hello may ask for.
// It imports nothing but the standard library, so a client can take these
// names without taking any of the server's code. Package protocol gives them on
// under the same names.
package wire

import "slices"

// Version is the protocol version this build speaks; MinVersion is the oldest
// it still supports (the current version and the one before it).
// A breaking change to the .proto files bumps Version; additive changes do
// not. The heading_deg fields, entity_turned event and chat sequence, and the
// appearance, held forms and entity_held event, are
// additive, so the version stayed 1. Version 2 adds the look of worn
// gear (visible_gear on entities, NPCs and entity_held, look on items); a
// version 1 client still connects and ignores it. The carried light
// (light on visible_gear) is additive, so the version stays 2.
const (
	Version    = 2
	MinVersion = 1
)

// Supported reports whether a client's declared version can be served.
func Supported(v uint32) bool { return v >= MinVersion && v <= Version }

// FeatureTickFrames is the hello feature that asks for TickFrame messages and
// self-view deltas.
const FeatureTickFrames = "tick_frames"

// FeatureTakenOver is the hello feature that says the client understands being
// taken over and won't resume by itself after it. A select takes
// a held character from another session only for a connection that listed it.
const FeatureTakenOver = "taken_over"

// Features is the part of the requested features this build serves, in the
// order asked, without repeats.
func Features(requested []string) []string {
	var out []string
	for _, f := range requested {
		if (f == FeatureTickFrames || f == FeatureTakenOver) && !slices.Contains(out, f) {
			out = append(out, f)
		}
	}
	return out
}

// Has says whether the feature is among them.
func Has(features []string, feature string) bool { return slices.Contains(features, feature) }
