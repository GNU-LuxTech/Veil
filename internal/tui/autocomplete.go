// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

package tui

import (
	"strings"
)

type slashCmdSpec struct {
	cmd      string
	usage    string
	desc     string
	takesArg bool
	roomOnly bool
	hostOnly bool
}

// slashCommandCatalog lists all supported in-session slash commands in ergonomic discovery order.
var slashCommandCatalog = []slashCmdSpec{
	{cmd: "/who", usage: "/who", desc: "List room members, fingerprints & pending lobby", roomOnly: true},
	{cmd: "/admit", usage: "/admit <peer|all>", desc: "Admit waiting lobby guest(s)", takesArg: true, roomOnly: true, hostOnly: true},
	{cmd: "/deny", usage: "/deny <peer>", desc: "Deny a waiting lobby guest", takesArg: true, roomOnly: true, hostOnly: true},
	{cmd: "/kick", usage: "/kick <peer>", desc: "Remove a room participant", takesArg: true, roomOnly: true, hostOnly: true},
	{cmd: "/lock", usage: "/lock", desc: "Lock room against new callers", roomOnly: true, hostOnly: true},
	{cmd: "/unlock", usage: "/unlock", desc: "Unlock room for new callers", roomOnly: true, hostOnly: true},

	{cmd: "/help", usage: "/help", desc: "Show all in-session commands"},
	{cmd: "/sas", usage: "/sas [member]", desc: "Open NATO SAS / Ed25519 verification modal"},
	{cmd: "/verify", usage: "/verify [member]", desc: "Alias for /sas"},
	{cmd: "/add", usage: "/add <name>", desc: "Save peer to encrypted contacts", takesArg: true},
	{cmd: "/remove", usage: "/remove <name>", desc: "Remove a saved contact", takesArg: true},
	{cmd: "/copy", usage: "/copy [peer]", desc: "Copy .onion safely (Win+V excluded)"},
	{cmd: "/send", usage: "/send <path>", desc: "Send an encrypted file (1:1 mode)", takesArg: true},
	{cmd: "/accept", usage: "/accept", desc: "Accept incoming file offer (1:1 mode)"},
	{cmd: "/reject", usage: "/reject", desc: "Reject incoming file offer (1:1 mode)"},
	{cmd: "/clear", usage: "/clear [diag|all]", desc: "Clear chat box or diagnostics locally"},
	{cmd: "/verbose", usage: "/verbose on|off", desc: "Toggle live RAM-only diagnostics drawer", takesArg: true},
	{cmd: "/circuit", usage: "/circuit [all]", desc: "Show active Tor circuit hops"},
	{cmd: "/autolock", usage: "/autolock <5m|off>", desc: "Auto-engage F10 Privacy Curtain when idle", takesArg: true},
	{cmd: "/bell", usage: "/bell on|off", desc: "Toggle taskbar-only alert bell", takesArg: true},
	{cmd: "/license", usage: "/license", desc: "Show GNU GPLv3 copyright & NO WARRANTY"},
	{cmd: "/feedback", usage: "/feedback", desc: "Show bug/feature/security disclosure channels"},
	{cmd: "/support", usage: "/support", desc: "Show voluntary support & donation channels"},
	{cmd: "/exit", usage: "/exit", desc: "Close chat/room and return to Main Menu"},
	{cmd: "/panic", usage: "/panic", desc: "Emergency RAM/clipboard wipe & exit (F12)"},
	{cmd: "/nuke", usage: "/nuke", desc: "Immediate vault shred & self-destruct"},
}

// matchSlashCommands returns context-filtered slash commands matching the user's current input.
func matchSlashCommands(input string, roomMode, isHost bool) []slashCmdSpec {
	if !strings.HasPrefix(input, "/") {
		return nil
	}
	hasSpace := strings.Contains(input, " ")
	token := strings.ToLower(input)
	if hasSpace {
		fields := strings.Fields(input)
		if len(fields) == 0 {
			return nil
		}
		token = strings.ToLower(fields[0])
	}

	var out []slashCmdSpec
	for _, spec := range slashCommandCatalog {
		if spec.roomOnly && !roomMode {
			continue
		}
		if spec.hostOnly && !isHost {
			continue
		}
		// Adapt /add usage text in room mode so guests/hosts immediately see 2-arg form.
		if roomMode && spec.cmd == "/add" {
			spec.usage = "/add <member> <nick>"
		}
		if hasSpace {
			if spec.cmd == token {
				return []slashCmdSpec{spec}
			}
			continue
		}
		if strings.HasPrefix(spec.cmd, token) {
			out = append(out, spec)
		}
	}
	return out
}

// slashHintLine formats a single-line live command suggestion or argument syntax hint
// for the Input Box top border while typing a slash command (0 extra vertical rows).
func slashHintLine(input string, roomMode, isHost bool, maxCols int) string {
	if !strings.HasPrefix(input, "/") || maxCols < 16 {
		return ""
	}
	matches := matchSlashCommands(input, roomMode, isHost)
	if len(matches) == 0 {
		return ""
	}

	// Exact command + space (or unique exact match): show full usage & description.
	if strings.Contains(input, " ") || (len(matches) == 1 && strings.EqualFold(input, matches[0].cmd)) {
		s := matches[0]
		return truncateVisual("▸ "+s.usage+" — "+s.desc, maxCols)
	}

	// Prefix completion candidates: show top matches with (→ complete) cue.
	const suffix = "  (→ complete)"
	limit := 4
	if len(matches) < limit {
		limit = len(matches)
	}
	var names []string
	for i := 0; i < limit; i++ {
		if len(matches) == 1 {
			names = append(names, matches[i].usage)
		} else {
			names = append(names, matches[i].cmd)
		}
	}
	hint := "▸ " + strings.Join(names, " · ")
	if len(matches) > limit {
		hint += " · …"
	}
	if len(hint)+len(suffix) <= maxCols {
		hint += suffix
	}
	return truncateVisual(hint, maxCols)
}

// completeSlashCommand completes a typed slash-command prefix (without spaces) to its
// top context-aware match, appending a trailing space for commands that take arguments.
func completeSlashCommand(input string, roomMode, isHost bool) (string, bool) {
	if !strings.HasPrefix(input, "/") || strings.Contains(input, " ") {
		return "", false
	}
	matches := matchSlashCommands(input, roomMode, isHost)
	if len(matches) == 0 {
		return "", false
	}
	best := matches[0]
	completed := best.cmd
	if best.takesArg {
		completed += " "
	}
	if completed == input {
		return "", false
	}
	return completed, true
}
