// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package agentkit

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"google.golang.org/protobuf/proto"

	pb "github.com/ZehenForever/seq-tui/protocol/seqv1"
)

// An intent is on the wire before any message written after its mark is
// visible: a ping another goroutine sends the moment it sees the intent marked
// (as a client's model marks it, in the intent's body) follows the intent.
func TestAnIntentIsWrittenBeforeAMessageSentAfterItsMark(t *testing.T) {
	var mu sync.Mutex
	var order []string
	got := make(chan struct{}, 8)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer conn.CloseNow()
		for {
			_, b, err := conn.Read(r.Context())
			if err != nil {
				return
			}
			var m pb.ClientMessage
			if proto.Unmarshal(b, &m) != nil {
				return
			}
			mu.Lock()
			switch m.GetBody().(type) {
			case *pb.ClientMessage_Intent:
				order = append(order, "intent")
			case *pb.ClientMessage_Ping:
				order = append(order, "ping")
			}
			mu.Unlock()
			got <- struct{}{}
		}
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	c, err := Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	marked := make(chan struct{})
	slow := func(m *pb.Intent) {
		close(marked) // the caller's mark: from here the intent is "pending"
		time.Sleep(100 * time.Millisecond)
		stopBody(m)
	}
	pinged := make(chan struct{})
	go func() {
		defer close(pinged)
		<-marked
		pctx, pcancel := context.WithTimeout(ctx, 500*time.Millisecond)
		defer pcancel()
		_ = c.Ping(pctx, 7) // nothing answers; the write is what matters
	}()
	if _, err := c.Send(ctx, "t", slow); err != nil {
		t.Fatal(err)
	}
	<-pinged
	for range 2 {
		select {
		case <-got:
		case <-ctx.Done():
			t.Fatal("the server did not see both messages")
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if len(order) != 2 || order[0] != "intent" || order[1] != "ping" {
		t.Errorf("written in the order %v, want the intent and then the ping", order)
	}
}

// stopBody fills an intent with a stop, for a body that does nothing else.
func stopBody(m *pb.Intent) { m.Body = &pb.Intent_Stop{Stop: &pb.Stop{}} }
