// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

package tor

import (
	"fmt"
	"sort"
	"strings"

	"github.com/GNU-LuxTech/Veil/internal/diag"
	"github.com/cretz/bine/control"
	binetor "github.com/cretz/bine/tor"
)

type controlInfoGetter interface {
	GetInfo(keys ...string) ([]*control.KeyVal, error)
}

type parsedCircuit struct {
	id        string
	purpose   string
	sig       string
	formatted string
}

// FormatCompactHop formats a single Tor relay spec ("$FP~Nick" or "$FP=Nick" or "$FP")
// into a compact readable label like "MyGuard (11112222)".
func FormatCompactHop(raw string) string {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "$")
	fp, nick := s, ""
	if idx := strings.IndexAny(s, "~="); idx >= 0 {
		fp = s[:idx]
		nick = s[idx+1:]
	}
	if len(fp) > 8 {
		fp = fp[:8]
	}
	if nick != "" && fp != "" {
		return fmt.Sprintf("%s (%s)", nick, fp)
	}
	if nick != "" {
		return nick
	}
	return fp
}

// ParseCircuitStatus parses Tor control protocol circuit-status text into compact 1-line
// entries. By default (showAll == false), it filters to session-relevant circuits
// (HS_SERVICE_REND / HS_CLIENT_REND, falling back to HS_SERVICE_INTRO or 1 GENERAL circuit
// during early bootstrap) and summarizes all background Tor housekeeping circuits in 1 line.
// When dedup is true, already-logged session circuits (tracked by diag.Default) are skipped.
func ParseCircuitStatus(raw string, dedup bool, showAll bool) []string {
	var built []parsedCircuit
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || !strings.Contains(line, "BUILT") {
			continue
		}
		parts := strings.Fields(line)
		if len(parts) < 3 || parts[1] != "BUILT" {
			continue
		}
		purpose := "OTHER"
		for _, field := range parts[3:] {
			if strings.HasPrefix(field, "PURPOSE=") {
				purpose = strings.TrimPrefix(field, "PURPOSE=")
				break
			}
		}
		rawHops := strings.Split(parts[2], ",")
		compactHops := make([]string, len(rawHops))
		for i, h := range rawHops {
			compactHops[i] = FormatCompactHop(h)
		}
		formatted := fmt.Sprintf("#%s [%s]  %s", parts[0], purpose, strings.Join(compactHops, " → "))
		built = append(built, parsedCircuit{
			id:        parts[0],
			purpose:   purpose,
			sig:       parts[0] + "|" + purpose + "|" + parts[2],
			formatted: formatted,
		})
	}

	if len(built) == 0 {
		return []string{"no BUILT Tor circuits yet — run /circuit once connected"}
	}

	if showAll {
		out := make([]string, 0, len(built)+1)
		for _, c := range built {
			out = append(out, c.formatted)
		}
		out = append(out, "(peer's circuit is not visible to you — by design)")
		return out
	}

	// Prioritize circuits relevant to Veil's onion session:
	// Tier 1: active peer rendezvous (HS_SERVICE_REND, HS_CLIENT_REND)
	// Tier 2: onion service introduction points (HS_SERVICE_INTRO, max 3)
	// Tier 3: single primary GENERAL circuit during initial Tor bootstrap
	var tier1, tier2, tier3 []parsedCircuit
	for _, c := range built {
		switch c.purpose {
		case "HS_SERVICE_REND", "HS_CLIENT_REND":
			tier1 = append(tier1, c)
		case "HS_SERVICE_INTRO":
			if len(tier2) < 3 {
				tier2 = append(tier2, c)
			}
		case "GENERAL":
			if len(tier3) < 1 {
				tier3 = append(tier3, c)
			}
		}
	}

	var selected []parsedCircuit
	switch {
	case len(tier1) > 0:
		selected = tier1
	case len(tier2) > 0:
		selected = tier2
	case len(tier3) > 0:
		selected = tier3
	default:
		selected = built[:1]
	}

	selectedIDs := make(map[string]bool, len(selected))
	for _, c := range selected {
		selectedIDs[c.sig] = true
	}

	var out []string
	emitted := 0
	for _, c := range selected {
		if dedup && !diag.Default.MarkCircuitSeen(c.sig) {
			continue
		}
		emitted++
		out = append(out, c.formatted)
	}
	if emitted == 0 {
		return nil
	}

	bgCounts := make(map[string]int)
	bgTotal := 0
	for _, c := range built {
		if selectedIDs[c.sig] {
			continue
		}
		bgCounts[c.purpose]++
		bgTotal++
	}
	if bgTotal > 0 {
		keys := make([]string, 0, len(bgCounts))
		for k := range bgCounts {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		parts := make([]string, len(keys))
		for i, k := range keys {
			parts[i] = fmt.Sprintf("%s: %d", k, bgCounts[k])
		}
		out = append(out, fmt.Sprintf("+ %d background Tor circuits (%s) — /circuit all for full list", bgTotal, strings.Join(parts, ", ")))
	}
	out = append(out, "(peer's circuit is not visible to you — by design)")
	return out
}

// QueryCircuitLines queries the local Tor control port for BUILT circuit hops only.
// It intentionally omits GetInfo("address") so /circuit and -v snapshots can never
// expose a user's public or LAN IP address in screenshots, recordings, or screen-shares.
// Tor's anonymity hides your path from outside observers, never from your own Tor client.
func QueryCircuitLines(t *binetor.Tor, dedup bool, showAll bool) (circuitLines []string, errLine string) {
	if t == nil || t.Control == nil {
		return nil, "Tor control port is not connected yet."
	}
	return queryCircuitLinesFrom(t.Control, dedup, showAll)
}

func queryCircuitLinesFrom(ctrl controlInfoGetter, dedup bool, showAll bool) (circuitLines []string, errLine string) {
	if ctrl == nil {
		return nil, "Tor control port is not connected yet."
	}

	// Circuit status: relay fingerprints for your built circuits.
	// Note: The Guard relay will appear identical across many sessions by Tor design
	// (sticky Guard defends against Guard-discovery attacks — NOT a bug).
	vals, err := ctrl.GetInfo("circuit-status")
	if err != nil {
		return nil, fmt.Sprintf("Tor circuit-status unavailable: %v", err)
	}
	if len(vals) == 0 {
		return []string{"no BUILT Tor circuits yet — run /circuit once connected"}, ""
	}
	return ParseCircuitStatus(vals[0].Val, dedup, showAll), ""
}

// LogCircuitInfo logs the current Tor circuit snapshot into diag.Default as [CIRCUIT] entries.
// When forceAll is false, already-logged session circuits are deduplicated to keep the drawer tidy.
func LogCircuitInfo(t *binetor.Tor, forceAll bool) {
	if !diag.IsEnabled() || t == nil || t.Control == nil {
		return
	}
	lines, errLine := QueryCircuitLines(t, !forceAll, false)
	if errLine != "" {
		diag.Warn("%s", errLine)
	}
	for _, line := range lines {
		diag.Circuit("%s", line)
	}
}
