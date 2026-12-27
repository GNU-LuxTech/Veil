// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

package protocol

import (
	"fmt"
	"path/filepath"
	"strings"
)

// FileOfferPayload is serialized inside MsgTypeFileOffer frames.
type FileOfferPayload struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
}

// SanitizeDownloadName validates an incoming file-offer name so it cannot escape ~/Downloads/.
func SanitizeDownloadName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", fmt.Errorf("empty filename")
	}
	if strings.ContainsRune(name, '\x00') {
		return "", fmt.Errorf("filename contains null byte")
	}
	if strings.ContainsAny(name, `/\:`) {
		return "", fmt.Errorf("filename must not contain path separators or drive letters")
	}
	if name == "." || name == ".." {
		return "", fmt.Errorf("invalid relative filename %q", name)
	}
	base := filepath.Base(name)
	if base != name || base == "." || base == ".." {
		return "", fmt.Errorf("unsafe filename %q", name)
	}
	return base, nil
}
