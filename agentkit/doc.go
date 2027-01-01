// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

// Package agentkit is the agent-client toolkit (M5.5): a client library
// over the canonical protocol, for anything that plays SEQ as a real
// client: the protocol bots, the MCP adapter, a coding agent's own program.
//
// It speaks only the messages of protocol/seqv1: it learns the world from the
// welcome, the snapshot and the events, and acts by intents. It imports
// nothing of the game (no core, sim, store, server or protocol conversions),
// only protocol/wire's version and hello features besides: a test enforces
// that, so that no rule or piece of game knowledge can leak into a client, and
// so that a Replica can never hold more than the character is shown.
//
// Client is one connection, with a log of what the server said. Replica is the
// character's view, built from the snapshot and the events alone. Agent wraps
// a Client with login, character select, and automatic reconnect and resume
// (on the character's own numbered stream of events), and has a typed call for every intent.
package agentkit
