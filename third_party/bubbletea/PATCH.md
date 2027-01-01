# This copy of bubbletea

This is charm.land/bubbletea/v2 v2.1.0, under its own licence (LICENSE, here),
unchanged but for one added file, tty_js.go, so that it builds for GOOS=js
GOARCH=wasm. The root go.mod points to it with a replace. Its tests are
upstream's and are not copied here.
