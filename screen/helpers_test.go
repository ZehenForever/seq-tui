// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package screen_test

import (
	"github.com/ZehenForever/seq-tui/model"
	pb "github.com/ZehenForever/seq-tui/protocol/seqv1"
)

// apply gives m the messages in order.
func apply(m *model.Model, msgs ...*pb.ServerMessage) {
	for _, msg := range msgs {
		m.Apply(msg)
	}
}

func event(seq uint64, body func(*pb.Event)) *pb.ServerMessage {
	e := &pb.Event{Seq: seq, GameTimeMs: int64(seq) * 100}
	body(e)
	return &pb.ServerMessage{Body: &pb.ServerMessage_Event{Event: e}}
}
