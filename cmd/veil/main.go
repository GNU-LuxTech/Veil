// SPDX-License-Identifier: GPL-3.0-or-later
// Veil is the official P2P messaging application.
// Official source: https://github.com/GNU-LuxTech/Veil
// Contact: contact@gnuluxtech.com

/*
Veil is an E2EE P2P messaging application built for privacy-conscious users who value security and simplicity.

Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>. All rights reserved.

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU General Public License as published by
the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU General Public License for more details.

You should have received a copy of the GNU General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.
*/

package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/GNU-LuxTech/Veil/internal/canary"
	"github.com/GNU-LuxTech/Veil/internal/diag"
	"github.com/GNU-LuxTech/Veil/internal/tui"
)

func main() {
	listenFlag := flag.Bool("listen", false, "Listen for incoming 1:1 connections")
	roomFlag := flag.Bool("room", false, "Host an Ephemeral Group Room (Lobby) for 2-8 participants")
	maxPeersFlag := flag.Int("max-peers", 8, "Maximum participants (2-8) when hosting a room with --room")
	connectFlag := flag.String("connect", "", "Connect to a peer or room host's .onion address")
	burnerMode := flag.Bool("burner-mode", false, "Run in burner mode (random temporary identity)")
	autoAccept := flag.Bool("auto-accept", false, "Auto-accept connections and file transfers from saved contacts")
	autoLockFlag := flag.String("auto-lock", "5m", "Auto-engage F10 Privacy Curtain after idle duration (default 5m, 'off' to disable)")
	changePass := flag.Bool("change-passphrase", false, "Change the master passphrase protecting your vault.key")
	quietFlag := flag.Bool("quiet", false, "Suppress ASCII splash screen on launch")
	verboseFlag := flag.Bool("v", false, "Enable verbose diagnostic output (crypto steps, Tor circuit info)")
	canaryVerify := flag.Bool("canary-verify", false, "Verify veil.exe and embedded tor.exe SHA-256 against ~/.veil/canary.sha256")
	canaryUpdate := flag.Bool("canary-update", false, "Update ~/.veil/canary.sha256 pin after verifying an upgraded release")
	licenseFlag := flag.Bool("license", false, "Display GNU GPLv3 license, redistribution conditions, and contact info")
	warrantyFlag := flag.Bool("warranty", false, "Display GPLv3 Section 15-16 disclaimer of warranty and limitation of liability")
	feedbackFlag := flag.Bool("feedback", false, "Display bug report, feature idea, and private security disclosure channels")
	supportFlag := flag.Bool("support", false, "Display voluntary donation channels to support Veil development")

	flag.Usage = func() {
		banner := tui.TitleStyle.Render(" Veil — Ephemeral Encrypted P2P Messenger ")
		fmt.Printf("\n%s\n\n", banner)
		fmt.Println(tui.PromptStyle.Render("USAGE:"))
		fmt.Println("  veil [FLAGS]")
		fmt.Println()
		fmt.Println(tui.PromptStyle.Render("FLAGS:"))
		fmt.Println("  --listen               Start Veil in 1:1 host/listener mode")
		fmt.Println("  --room                 Host an Ephemeral Group Room (Lobby) for 2-8 participants")
		fmt.Println("  --max-peers <2-8>      Set max participants when using --room (default 8)")
		fmt.Println("  --connect <address>    Connect directly to a peer or room host's .onion address")
		fmt.Println("  --burner-mode          Run with a throwaway keypair (no disk persistence)")
		fmt.Println("  --auto-accept          Auto-accept connections & files from contacts")
		fmt.Println("  --auto-lock <dur>      Auto-engage F10 Privacy Curtain after idle time (default 5m, 'off' to disable)")
		fmt.Println("  --change-passphrase    Change the master passphrase on your vault.key")
		fmt.Println("  --canary-verify        Verify veil.exe & embedded tor.exe against canary.sha256")
		fmt.Println("  --canary-update        Update ~/.veil/canary.sha256 pin after upgrading Veil")
		fmt.Println("  --quiet                Suppress ASCII splash screen on launch")
		fmt.Println("  -v                     Open split diagnostics drawer on launch (RAM-only; Ctrl+L hides/shows)")
		fmt.Println("  --license              Show GNU GPLv3 license, redistribution terms & contact info")
		fmt.Println("  --warranty             Show GPLv3 disclaimer of warranty & limitation of liability")
		fmt.Println("  --feedback             Show bug report, feature idea & private security disclosure channels")
		fmt.Println("  --support              Show voluntary donation options (GitHub Sponsors, XMR, BTC, Lightning)")
		fmt.Println("  --help, -h             Show this help menu")
		fmt.Println()
		fmt.Println(tui.InfoStyle.Render("IN-CHAT COMMANDS:"))
		fmt.Println("  /help                  Show in-session help menu")
		fmt.Println("  /clear [diag | all]    Clear chat box locally ('diag' clears -v drawer, 'all' clears both)")
		fmt.Println("  /license               Display GPLv3 copyright, redistribution & NO WARRANTY notice")
		fmt.Println("  /feedback              Display bug report, feature idea & private security disclosure channels")
		fmt.Println("  /support               Display voluntary support & donation channels locally")
		fmt.Println("  /sas, /verify          Display NATO SAS verification code & fingerprint")
		fmt.Println("  /verbose on | off      Turn live diagnostics drawer on or off (Ctrl+L hides/shows; Tab scrolls)")
		fmt.Println("  /circuit [all]         Print active Tor circuit hops (use 'all' for every built circuit)")
		fmt.Println("  /copy                  Copy your .onion safely (excluded from Win+V & Cloud Clipboard)")
		fmt.Println("  /copy peer             Copy peer's .onion safely (excluded from Win+V & Cloud Clipboard)")
		fmt.Println("  /add <name>            Save current peer to contacts")
		fmt.Println("  /remove <name>         Remove a contact by nickname")
		fmt.Println("  /send <path>           Transfer a file to the active peer")
		fmt.Println("  /accept                Accept an incoming file transfer")
		fmt.Println("  /reject                Reject an incoming file transfer")
		fmt.Println("  /autolock <dur | off>  Auto-engage F10 Privacy Curtain after idle time (default 5m, min 30s)")
		fmt.Println("  /bell [on | off]       Toggle taskbar-only terminal bell (zero OS notification leaks)")
		fmt.Println("  /exit                  Close chat or room and return to Main Menu")
		fmt.Println("  [F10]                  Lock/hide session behind Privacy Curtain (passphrase unlock; F10 in burner mode)")
		fmt.Println("  /panic                 Silent emergency RAM + clipboard/Win+V wipe, kill Tor, clear scrollback & exit (F12)")
		fmt.Println("  /nuke                  Immediate vault self-destruct: wipe RAM/clipboard, shred ~/.veil/, play skull & close terminal")
		fmt.Println()
		fmt.Println(tui.InfoStyle.Render("GROUP ROOM COMMANDS:"))
		fmt.Println("  /who                   List active room members, fingerprints, TOFU status & pending lobby requests")
		fmt.Println("  /admit <peer | all>    Admit a waiting guest (or all pending guests) into your hosted room")
		fmt.Println("  /deny <peer>           Reject a waiting guest from your room lobby")
		fmt.Println("  /kick <peer>           Remove an active participant and broadcast a signed roster update")
		fmt.Println("  /lock, /unlock         Lock or unlock your hosted room against new incoming callers")
		fmt.Println("  /sas <peer>, /add <peer> <nick>  Verify or pin a room participant's Ed25519 key")
		fmt.Println()
	}

	flag.Parse()

	if *licenseFlag {
		fmt.Println(tui.LicenseFullNotice())
		os.Exit(0)
	}
	if *warrantyFlag {
		fmt.Println(tui.WarrantyNotice())
		os.Exit(0)
	}
	if *feedbackFlag {
		fmt.Println(tui.FeedbackFullNotice())
		os.Exit(0)
	}
	if *supportFlag {
		fmt.Println(tui.SupportFullNotice())
		os.Exit(0)
	}

	// Canary CLI commands run before initializing the TUI or unlocking the vault.
	if *canaryVerify {
		report, err := canary.CheckStatus()
		fmt.Printf("Executable: %s\n", report.ExecPath)
		fmt.Printf("veil.exe SHA-256: %s\n", report.VeilSHA256)
		fmt.Printf("tor.exe  SHA-256: %s\n", report.TorSHA256)
		fmt.Printf("Canary Status:    %s\n", report.Status)
		if err != nil {
			fmt.Printf("ERROR: %v\n", err)
			fmt.Println("Verify release artifacts against PGP-signed SHA256SUMS.asc before running --canary-update.")
			os.Exit(1)
		}
		os.Exit(0)
	}
	if *canaryUpdate {
		report, err := canary.VerifyOrPin(true, false)
		if err != nil {
			fmt.Printf("ERROR: failed to update canary pin: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("Updated canary pin at %s\n", canary.PinPath())
		fmt.Printf("veil.exe SHA-256: %s\n", report.VeilSHA256)
		fmt.Printf("tor.exe  SHA-256: %s\n", report.TorSHA256)
		os.Exit(0)
	}

	autoLockDur, err := tui.ParseAutoLockDuration(*autoLockFlag)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: invalid --auto-lock value: %v\n", err)
		os.Exit(1)
	}

	// Startup canary check (skipped in --burner-mode so zero disk files are touched).
	if !*burnerMode {
		if report, err := canary.VerifyOrPin(false, false); err != nil {
			fmt.Println(tui.ErrorStyle.Render("⚠  ⚠  ⚠   CANARY ALERT: Veil executable or embedded tor.exe changed unexpectedly!   ⚠  ⚠  ⚠"))
			fmt.Printf("  Executable:     %s\n", report.ExecPath)
			fmt.Printf("  Pinned veil:    %s\n", report.PinnedVeil)
			fmt.Printf("  Current veil:   %s\n", report.VeilSHA256)
			fmt.Printf("  Pinned tor.exe: %s\n", report.PinnedTor)
			fmt.Printf("  Current tor:    %s\n", report.TorSHA256)
			fmt.Println("  If you just upgraded Veil, verify SHA256SUMS against PGP-signed SHA256SUMS.asc,")
			fmt.Println("  then run: veil --canary-update")
			os.Exit(1)
		}
	}

	// Apply verbose mode before anything else runs so all subsequent diag calls are captured in RAM.
	if *verboseFlag {
		diag.SetEnabled(true)
		diag.Info("verbose mode enabled — RAM-only split diagnostics drawer (Ctrl+L hides/shows, Tab scrolls)")
	}

	cfg := tui.Config{
		Listen:     *listenFlag,
		RoomMode:   *roomFlag,
		MaxPeers:   *maxPeersFlag,
		Connect:    *connectFlag,
		BurnerMode: *burnerMode,
		AutoAccept: *autoAccept,
		AutoLock:   autoLockDur,
		ChangePass: *changePass,
		Quiet:      *quietFlag,
		Verbose:    *verboseFlag,
	}
	if err := tui.Run(cfg); err != nil {
		fmt.Printf("Error: %v\n", err)
		os.Exit(1)
	}
}
