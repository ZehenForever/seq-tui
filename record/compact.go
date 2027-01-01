// This file is part of the terminal version of SpielEngine Quest.
// SPDX-License-Identifier: GPL-3.0-only

package record

import (
	"bytes"
	"encoding/json"
)

func compact(dst *bytes.Buffer, src []byte) error { return json.Compact(dst, src) }
