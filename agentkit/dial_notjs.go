// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

//go:build !js

package agentkit

import (
	"context"
	"crypto/tls"
	"net/http"

	"github.com/coder/websocket"
)

// dialWebSocket opens the connection with an HTTP client that carries cfg as its
// TLS configuration (nil: the system roots).
func dialWebSocket(ctx context.Context, url string, cfg *tls.Config) (*websocket.Conn, error) {
	hc := &http.Client{Transport: &http.Transport{TLSClientConfig: cfg}}
	conn, _, err := websocket.Dial(ctx, url, &websocket.DialOptions{HTTPClient: hc})
	return conn, err
}
