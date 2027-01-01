// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package model_test

import (
	"os"
	"testing"

	"github.com/ZehenForever/seq-tui/model"
)

// Lines carry the time they came; tests that compare models need it fixed.
func TestMain(m *testing.M) {
	model.FixClock()
	os.Exit(m.Run())
}
