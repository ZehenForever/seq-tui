// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

//go:build js

package agentkit

import (
	"context"
	"crypto/tls"

	"github.com/coder/websocket"
)

// dialWebSocket opens the connection with the browser's own WebSocket. The
// browser decides what to trust, so cfg is ignored here (and so is -insecure,
// which only builds a cfg); there is no net/http client to give it to.
func dialWebSocket(ctx context.Context, url string, _ *tls.Config) (*websocket.Conn, error) {
	conn, _, err := websocket.Dial(ctx, url, nil)
	return conn, err
}
