// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package app_test

import (
	"os"
	"testing"

	"github.com/ZehenForever/seq-tui/model"
)

// The panels stamp each line with the time it came; the tests need it fixed.
func TestMain(m *testing.M) {
	model.FixClock()
	os.Exit(m.Run())
}
