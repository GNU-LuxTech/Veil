package tor

import _ "embed"

// Binary holds the compile-time embedded tor.exe executable.
//
//go:embed tor.exe
var Binary []byte
