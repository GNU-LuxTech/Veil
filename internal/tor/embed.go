// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

package tor

import _ "embed"

// Binary holds the compile-time embedded tor.exe executable.
//
//go:embed tor.exe
var Binary []byte
