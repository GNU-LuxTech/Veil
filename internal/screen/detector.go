// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

package screen

import (
	"path/filepath"
	"sort"
	"strings"
)

// knownCaptureTools maps lowercase process executable names to clean, deduplicated
// human-readable tool labels covering dedicated screen recorders, GPU/OS overlays,
// voice/video screen-sharing apps, and remote-desktop utilities.
var knownCaptureTools = map[string]string{
	// Dedicated screen recorders & screenshot tools
	"obs64.exe":              "OBS Studio",
	"obs32.exe":              "OBS Studio",
	"streamlabs obs.exe":     "Streamlabs",
	"streamlabs desktop.exe": "Streamlabs",
	"sharex.exe":             "ShareX",
	"screentogif.exe":        "ScreenToGif",
	"bandicam.exe":           "Bandicam",
	"bdcam.exe":              "Bandicam",
	"camtasiastudio.exe":     "Camtasia",
	"camrecorder.exe":        "Camtasia",
	"snagit32.exe":           "Snagit",
	"snagit64.exe":           "Snagit",
	"snagiteditor.exe":       "Snagit",
	"fraps.exe":              "Fraps",
	"action.exe":             "Mirillis Action!",
	"xsplit.core.exe":        "XSplit",
	"xsplit.broadcaster.exe": "XSplit",
	"medal.exe":              "Medal",
	"medalencoder.exe":       "Medal",
	"outplayed.exe":          "Overwolf/Outplayed",
	"overwolf.exe":           "Overwolf",
	"loom.exe":               "Loom",
	"snippingtool.exe":       "Snipping Tool",
	"screenclippinghost.exe": "Snipping Tool",

	// OS & GPU overlays / instant replay
	"gamebar.exe":         "Xbox Game Bar",
	"gamebarftserver.exe": "Xbox Game Bar",
	"nvcontainer.exe":     "NVIDIA Overlay",
	"nvidia share.exe":    "NVIDIA Overlay",
	"nvidia overlay.exe":  "NVIDIA Overlay",
	"nvsphelper64.exe":    "NVIDIA Overlay",
	"amddvr.exe":          "AMD ReLive",
	"radeonsoftware.exe":  "AMD Adrenalin",

	// Voice, video & screen-sharing suites
	"discord.exe":       "Discord",
	"discordptb.exe":    "Discord",
	"discordcanary.exe": "Discord",
	"zoom.exe":          "Zoom",
	"teams.exe":         "Microsoft Teams",
	"ms-teams.exe":      "Microsoft Teams",
	"slack.exe":         "Slack",
	"skype.exe":         "Skype",
	"webex.exe":         "Webex",

	// Remote desktop & remote control
	"anydesk.exe":       "AnyDesk",
	"teamviewer.exe":    "TeamViewer",
	"rustdesk.exe":      "RustDesk",
	"parsec.exe":        "Parsec",
	"parsecd.exe":       "Parsec",
	"mstsc.exe":         "Windows RDP",
	"vncviewer.exe":     "VNC",
	"tvnserver.exe":     "TightVNC",
	"remoting_host.exe": "Chrome Remote Desktop",
}

// MatchCaptureProcesses filters a list of running executable names against Veil's
// known screen-capture, overlay, screen-sharing, and remote-desktop catalog,
// returning sorted, deduplicated friendly application names. Unmatched process
// names are ignored and never retained.
func MatchCaptureProcesses(running []string) []string {
	seen := make(map[string]struct{})
	for _, raw := range running {
		base := strings.ToLower(strings.TrimSpace(filepath.Base(raw)))
		if base == "" {
			continue
		}
		if label, ok := knownCaptureTools[base]; ok {
			seen[label] = struct{}{}
		}
	}
	if len(seen) == 0 {
		return nil
	}
	out := make([]string, 0, len(seen))
	for label := range seen {
		out = append(out, label)
	}
	sort.Strings(out)
	return out
}

// DetectCaptureApps scans the local OS process list (read-only) and returns sorted,
// deduplicated names of running screen-capture, overlay, or remote-desktop apps.
func DetectCaptureApps() []string {
	procs, err := listRunningProcesses()
	if err != nil || len(procs) == 0 {
		return nil
	}
	return MatchCaptureProcesses(procs)
}
