---
authors: [Mattia]
date: 2026-12-28
time: "00:32"
tags: [veil, release, alpha, draft, changelog]
status: draft
---

Back to [[Project Summary]]. Related: [[v1.0.0-alpha.4]], [[CI-CD & Release Pipeline]], [[AGY - Active Development Memory]], [[TUI Architecture & Engineering Decisions]], [[Tor Integration & Verbose Diagnostics]].

# Draft `v1.0.0-Alpha.5` — TUI Overhaul, Live `-v` Drawer, `/nuke` & Modular Architecture

> [!info] Release Staging Note
> Working release draft covering everything built since **`v1.0.0-Alpha.4`** (`#26`–`#38`). Replace `<RELEASE_DATE>`, `<ASSET_SIZE_MB>`, and `<PASTE_SHA256_FROM_SHA256SUMS>` once `release.yml` finishes building the tagged Draft Release, then follow [[CI-CD & Release Pipeline]] Steps A–D (offline PGP sign → `Veil_Website` build/deploy → `--stub` → publish).

---

## 1. `Veil_Website` Changelog Copy (`content/changelog/v1.0.0-alpha.5.md`)

Ready to drop straight into `Veil_Website/content/changelog/v1.0.0-alpha.5.md` (matches `scripts/build-changelog.mjs` schema):

````markdown
---
version: v1.0.0-Alpha.5
slug: v1.0.0-alpha.5
title: TUI Overhaul — Split -v Diagnostics Drawer, Centered Cards, /clear, /nuke & Modular Go Layout
date: <RELEASE_DATE>
channel: Pre-release
summary: Major UX, diagnostics, and architecture release featuring a RAM-only split -v diagnostics drawer, framed 3-box session layout, interactive pulsing splash and centered pre-session cards, local /clear [diag | all], /nuke self-destruct with concurrent binary-matrix skull shredding, GPLv3 legal/support viewers, apparent-IP privacy hardening, and a modular cmd/veil + internal/ Go workspace.
tags: [tui, diagnostics, tor, security, nuke, architecture, gplv3, polish]
github_tag: v1.0.0-Alpha.5
compare_from: v1.0.0-Alpha.4
asset_name: veil.exe
asset_size: <ASSET_SIZE_MB>
sha256: "<PASTE_SHA256_FROM_SHA256SUMS>"
pgp_signed: true
tldr:
  - Added RAM-only Split -v Diagnostics Drawer (500-line ring buffer, color-coded [INFO]/[CIRCUIT]/[DEBUG]/[WARN] levels, /verbose on | off, /circuit [all], Ctrl+L hide/show, Tab scroll)
  - Upgraded the entire TUI with a framed 3-box session layout (Input -> Chat -> Diagnostics Tab cycle), interactive pulsing standby splash screen, centered Veil Purple pre-session cards (Passphrase with Ctrl+B burner shortcut, Main Menu, Join & Contacts), and a pre-launch Host/Join Session Options modal (-v, Auto-Accept, Burner)
  - Replaced /panic --shred with immediate /nuke self-destruct featuring concurrent ~/.veil/ shredding beneath a zero-dependency binary-matrix skull animation, live destruction feed, ~/.veil/-scoped Tor teardown, scrollback wipe, and best-effort terminal close (keeping F12 and /panic instant and silent)
  - Added local-only /clear [diag | all] chat command with active file-transfer progress preservation
  - Removed Tor GetInfo("address") apparent IP output from /circuit and -v snapshots to prevent accidental IP leaks in screenshots or demos
  - Fixed second callers hanging silently against a busy 1:1 host by adding an onion accept gate and lightweight VEIL-BUSY-v1 sentinel so extra peers fail fast with "Host is busy"
  - Added GPLv3 SPDX headers, --license/--warranty, /license, Main Menu License viewer, guided 3-step Feedback wizard (--feedback, /feedback, Main Menu with explicit outside-Tor confirmation & safe copy), and voluntary Support Veil channels (--support, /support, Main Menu with Win+V-excluded safe copy hotkeys)
  - Reorganized the repository into a standard Go cmd/veil/ + 9 acyclic internal/ package layout
---

> [!WARNING]
> **Experimental & Unaudited:** Veil remains under active pre-1.0 development and has **not** had an independent security audit. Treat `v1.0.0-Alpha.5` as an experimental alpha release under **GNU GPL-3.0-or-later**.

## Overview

`v1.0.0-Alpha.5` transforms Veil's terminal experience from top-to-bottom on top of [v1.0.0-Alpha.4](/changelog/v1.0.0-alpha.4/). Every screen — from the pulsing standby splash through centered vault unlock, Main Menu, Join/Contacts, and the framed 3-box active session layout — now shares one cohesive Veil Purple (`#6124DF`) design language, paired with a live RAM-only `-v` diagnostics drawer, `/clear [diag | all]`, instant `/nuke` vault self-destruct, apparent-IP leak hardening, full GPLv3 legal/support tooling, and a clean modular Go workspace.

## Added

### Split `-v` Diagnostics Drawer, `/verbose on | off` & `/circuit [all]`

- Replaced `AltScreen`-overwritten stderr traces with a thread-safe, bounded **500-line RAM-only diagnostics hub** (`internal/diag`) feeding a bottom horizontal rounded drawer (`~30%` height, clamped `5`–`12` rows) across all 5 session screens (`StateLoading`, `StatePrompt`, `StateKeyMismatchWarning`, `StateChat`, `StateFatalError`).
- Added color-coded, column-aligned log levels with automatic 1-line category padding: **`[INFO]`** (white), **`[CIRCUIT]`** (yellow — compact 1-line hops with session-relevant filtering, background circuit summary, and per-session deduplication), **`[DEBUG]`** (dim cyan), and **`[WARN]`** (bold red), plus live cover-traffic header counters (`cover TX:N RX:M`).
- Separated explicit **`/verbose on | off`** live capture control, **`Ctrl+L`** drawer hide/show toggle (without altering capture), and read-only **`/circuit [all]`** Tor hop snapshots.
- Mirrors to `os.Stderr` only outside the TUI or when stderr is redirected/piped; wiped cleanly on `/panic`, `/nuke`, and `Ctrl+C`.

### Framed 3-Box Session Layout & 3-Pane `Tab` Focus Cycle

- Unified `StateLoading`, `StatePrompt`, `StateKeyMismatchWarning` (red border), `StateFatalError` (red border), and `StateChat` into edge-to-edge rounded Lipgloss containers with exact terminal row budgeting.
- Upgraded `StateChat` to a framed **Chat Box** (`Veil` pill + abbreviated peer `.onion` / verification badge, `───` divider, right-aligned `[/help] [F12] panic` hints, soft-wrapped scrolling with `chatAutoTail` & `[PAUSED — End]`) above a compact 3-row **Input Box** (`> ` prompt) and optional **Diagnostics Box**.
- Added **`Tab` / `Shift+Tab`** 3-pane focus cycling (`Input → Chat → Diagnostics → Input`, or `Input ↔ Chat` when Diagnostics is hidden) with `Esc` returning immediately to `Input`.

### `/nuke` Self-Destruct & Zero-Dependency Binary-Matrix Skull (`internal/skull`)

- Separated stealth emergency teardown from deliberate nuclear vault destruction: **`F12` and `/panic`** stay **instant and silent** (RAM + clipboard/`Win+V` + kill Tor + clear scrollback & exit while preserving encrypted `~/.veil/`), while **`/nuke`** replaces `/panic --shred` and triggers immediately with zero confirmation.
- Wipes RAM keys/messages/diagnostics, clears clipboard/`Win+V`, and kills Tor synchronously inside Bubble Tea, exits AltScreen cleanly, and shreds `~/.veil/` in a background goroutine while playing a centered TrueColor `52×21` binary-matrix skull (`internal/skull`) streaming real completed destruction steps underneath (`WIPED RAM & SESSION KEYS`, `CLEARED CLIPBOARD & WIN+V`, `SHREDDED VAULT.KEY`, `SHREDDED IDENTITY.KEY`, `SHREDDED CONTACTS.JSON`, `SHREDDED CANARY.SHA256`, `REMOVED TOR ARTIFACTS`, `DELETED ~/.veil/ DIRECTORY`).
- Enforces a strict **`WaitDone` barrier** so the skull never laughs or exits (even on `Ctrl+C`) until background disk shredding completes 100%, auto-clears screen & scrollback (`\033[2J\033[3J\033[H`), and performs a best-effort allowlisted parent interactive shell close (exiting with code `0` so Windows Terminal closes the tab cleanly without touching `explorer.exe` or IDEs).
- Terminates any lingering `tor.exe` / `tor` executing strictly inside `~/.veil/` before shredding and reports honest `[!] ... LOCKED ...` warnings if an external process still holds a lock.

### Local `/clear [diag | all]` Chat Command

- Added **`/clear`** (scrubs local chat messages in RAM, resets `chatAutoTail` & scroll position to a blank Chat Box with zero network traffic), **`/clear diag`** (scrubs buffered `-v` diagnostic entries and circuit dedup state via `Hub.ClearLogs()` while preserving active verbose capture and cover-traffic counters), and **`/clear all`** (clears both panes).
- Re-anchors any in-flight file transfer progress bar at index `0` on `/clear` and guards upload/download completion bounds so clearing mid-transfer can never panic.

### GPLv3 Legal Viewers, Guided Feedback Wizard & Voluntary Support Veil Channels

- Added `SPDX-License-Identifier: GPL-3.0-or-later` headers across all Go packages and maintainer contact (`contact@gnuluxtech.com`).
- Added **`--license`**, **`--warranty`**, local **`/license`**, Main Menu **`License`** → framed scrollable `StateLicense`, and subtle bottom-pinned `LicenseFooterLine` notices.
- Added a zero-backend guided 3-step **`Feedback`** wizard (`StateFeedback` via Main Menu, plus local **`/feedback`** & **`--feedback`**): pick `Bug Report` / `Feature / Idea` / `Security Notice`, draft Title + Details + optional sanitized env (`OS/arch/Go` only), then copy offline safely (Win+V excluded) or open an allowlisted pre-filled GitHub Issue / `mailto:contact@gnuluxtech.com` link behind an explicit outside-Tor `[y/N]` confirmation gate (`Security Notice` restricts delivery strictly to private email).
- Added tasteful, zero-nag **Support Veil** channels (GitHub Sponsors, Monero `XMR`, Bitcoin `BTC`, Lightning `gnuluxtech@cake.cash`) via `.github/FUNDING.yml`, **`--support`**, local **`/support`**, and Main Menu **`Support Veil`** → `StateSupport` with `[1]`–`[4]` Win+V-excluded safe copy hotkeys.

## Changed

### Interactive Pulsing Standby Splash, Centered Pre-Session Cards & Session Options Modal

- Replaced the brief `750ms` auto-dismissing splash timer with a clean, frameless **standby title screen** (`700ms` pulsing `"Press any key to start"`, conditional `BURNER MODE · RAM-ONLY` badge, bottom-pinned GPLv3 footer, and clean key consumption so dismiss keys never leak into passphrase or menu inputs). `--change-passphrase` now bypasses `StateSplash` alongside `--quiet`, `--listen`, and `--connect`.
- Centered all pre-session screens — **`Unlock Vault`**, **`Create Vault`** (`Step 1/2`–`2/2`), **`Change Passphrase`** (`Step 1/3`–`3/3`), **`Main Menu`** (compact single-line Veil Purple selector + `BURNER` badge), and **`Join a Chat`** (`Saved Contacts` with `shortOnion()` descriptions + `.onion` input + centered `Save Contact` overlay) — in compact `#6124DF` rounded cards anchored above the shared bottom-pinned GPLv3 footer.
- Added **`[Ctrl+B]` Burner Mode** on `Unlock Vault` and `Create Vault` so double-click users can jump straight into a RAM-only throwaway session without creating or unlocking a vault on disk.
- Added a centered **Session Options modal** (`StateSessionOptions`) on **Host** (right after selecting Host) and **Join** (right after picking a target contact/`.onion`), allowing interactive toggling of **`[ ] Verbose (-v)`**, **`[ ] Auto-Accept`**, and **`[ ] Burner`** (per-session throwaway `.onion` identity preserving the unlocked vault identity) with `←/→`, `Space`, `Enter`, and `Esc`.

### Standard Modular Go Workspace (`cmd/veil/` + `internal/`)

- Reorganized the monolithic root `main.go` into a thin CLI entrypoint under **`cmd/veil/`** (with linked Windows `.syso` icons) and **9 acyclic `internal/` packages**: `canary`, `clipboard`, `crypto`, `diag`, `protocol`, `skull`, `tor`, `tui`, and `vault`, moving `Veil_Logo.png` to `assets/` and colocating all unit test suites alongside their packages.

## Fixed

### Immediate `"Host is busy"` Rejection for Busy 1:1 Hosts (`#38`)

- Replaced single-call `onion.Accept()` with a lightweight **`onionGate`** accept loop (`internal/tui`) and a 12-byte **`VEIL-BUSY-v1`** sentinel (`internal/protocol`): when a second peer dials a host that is already handling an incoming prompt, key-mismatch warning, or active 1:1 session, the host immediately replies with `VEIL-BUSY-v1` (zero ECDH/Ed25519 CPU cost, TCP write half-close + bounded drain to avoid RST races) and closes the extra stream.
- Dialing peers now fail fast with a clear **`Host is busy`** screen (`the peer is currently busy in another active 1:1 session — try again later`) instead of hanging silently in the OS TCP backlog until timeout, while rejecting a prompt cleanly releases the gate for subsequent callers.

## Security & Hardening

- **Omitted Tor `GetInfo("address")` Apparent IP from `/circuit` & `-v`:** `QueryCircuitLines()` now queries strictly `GetInfo("circuit-status")`, eliminating the risk of accidentally exposing a public or LAN IP address when sharing screenshots, recordings, or live demos of `/circuit` output.
- **`~/.veil/`-Scoped Tor Process Termination:** `/nuke` terminates any Tor binary running strictly out of `~/.veil/` before shredding (never touching Tor Browser or external Tor installations) so orphaned or parallel Veil Tor daemons cannot keep `tor-connect/` or `tor-listen/` locked.

## Upgrading From `v1.0.0-Alpha.4`

> [!IMPORTANT]
> **Pre-`v1.0.0` Command & Build Changes:**
> - `/panic --shred` has been replaced by **`/nuke`** (triggers immediately with no confirmation; `F12` and `/panic` remain instant RAM-only wipes that preserve `~/.veil/`).
> - If building from source, run **`go build -o veil.exe ./cmd/veil`** instead of `go build -o veil.exe .`.
> - Your existing `~/.veil/vault.key`, `identity.key`, and encrypted `contacts.json` from `v1.0.0-Alpha.4` remain compatible — just run `.\veil.exe --canary-update` after verifying the PGP-signed `SHA256SUMS` for the upgraded binary.

```powershell
# Verify downloaded release checksum & offline PGP signature
gpg --verify SHA256SUMS.asc SHA256SUMS
sha256sum -c SHA256SUMS

# Update local Canary pin after verifying the upgrade
.\veil.exe --canary-update
```

## Release Snapshot

| Property | Value |
| :--- | :--- |
| **Tag** | `v1.0.0-Alpha.5` |
| **Published** | `<RELEASE_DATE>` |
| **Binary Asset** | `veil.exe` (`<ASSET_SIZE_MB>`, embedded Tor) |
| **Compare Diff** | `v1.0.0-Alpha.4...v1.0.0-Alpha.5` |
| **Verification** | `SHA256SUMS` + offline PGP signature (`SHA256SUMS.asc`) |
| **License** | GNU GPL-3.0-or-later |
````

---

## 2. GitHub Release Notes Copy (`GNU-LuxTech/Veil` — `--stub` Preview)

Matches the exact structure generated by `node scripts/build-changelog.mjs --stub v1.0.0-alpha.5`:

```markdown
> **Full release notes & interactive walkthrough:** https://veil.gnuluxtech.com/changelog/v1.0.0-alpha.5/

### TL;DR
- Added RAM-only Split `-v` Diagnostics Drawer (500-line ring buffer, color-coded `[INFO]`/`[CIRCUIT]`/`[DEBUG]`/`[WARN]` levels, `/verbose on | off`, `/circuit [all]`, `Ctrl+L` hide/show, `Tab` scroll)
- Upgraded the entire TUI with a framed 3-box session layout (`Input → Chat → Diagnostics` `Tab` cycle), interactive pulsing standby splash screen, centered Veil Purple pre-session cards (Passphrase with `Ctrl+B` burner mode, Main Menu, Join & Contacts), and a pre-launch Host/Join Session Options modal (`-v`, `Auto-Accept`, `Burner`)
- Replaced `/panic --shred` with immediate `/nuke` self-destruct featuring concurrent `~/.veil/` shredding beneath a zero-dependency binary-matrix skull animation, live destruction feed, `~/.veil/`-scoped Tor teardown, scrollback wipe, and best-effort terminal close (keeping `F12` and `/panic` instant and silent)
- Added local-only `/clear [diag | all]` chat command with active file-transfer progress preservation
- Removed Tor `GetInfo("address")` apparent IP output from `/circuit` and `-v` snapshots to prevent accidental IP leaks in screenshots or demos
- Fixed second callers hanging silently against a busy 1:1 host via an onion accept gate and lightweight `VEIL-BUSY-v1` sentinel that fails fast with `"Host is busy"`
- Added GPLv3 SPDX headers, `--license`/`--warranty`, `/license`, Main Menu `License` viewer, guided 3-step `Feedback` wizard (`--feedback`, `/feedback`, explicit outside-Tor confirm & safe copy), and voluntary Support Veil channels (`--support`, `/support`, Main Menu with Win+V-excluded safe copy hotkeys)
- Reorganized the repository into a standard Go `cmd/veil/` + 9 acyclic `internal/` package layout

### Upgrade Notes
- `/panic --shred` is now **`/nuke`** (triggers immediately; `F12` & `/panic` stay instant RAM-only wipes).
- Building from source now uses `go build -o veil.exe ./cmd/veil`.
- Existing `v1.0.0-Alpha.4` vaults (`vault.key`, `identity.key`, `contacts.json`) work as-is — run `.\veil.exe --canary-update` after verifying the release signature below.

### Verify Release (`SHA256SUMS` + Offline PGP)
```bash
gpg --verify SHA256SUMS.asc SHA256SUMS
sha256sum -c SHA256SUMS
```

**Full Diff:** https://github.com/GNU-LuxTech/Veil/compare/v1.0.0-Alpha.4...v1.0.0-Alpha.5
```

---

## 3. Included Issues & Commits Inventory (`#26`–`#38`)

| Issue | Scope | Commit | Status |
| :--- | :--- | :--- | :--- |
| `#26` | Split `-v` Diagnostics Drawer, `/verbose on \| off`, `/circuit [all]`, `Ctrl+L` | `ac77453` | Pushed (`Done`) |
| `#27` | Framed 3-box TUI session layout & 3-pane `Tab` focus cycle | `044a95c` | Pushed (`Done`) |
| `#28` | Standard Go workspace layout (`cmd/veil/` + `internal/`) | `91315e8` | Pushed (`Done`) |
| `#29` | GPLv3 SPDX headers, `--license`/`--warranty`, `/license`, `StateLicense` | `c900dea` | Pushed (`Done`) |
| `#30` | Voluntary Support Veil (`FUNDING.yml`, `--support`, `/support`, `StateSupport`) | `a9bf0ac` | Pushed (`Done`) |
| `#31` | Interactive pulsing standby splash screen, bottom footer & burner badge | `cb04287` | Pushed (`Done`) |
| `#32` | Centered Veil Purple pre-session cards (Passphrase, Main Menu, Join) | `88de8d8` | Local commit (`In Progress`) |
| `#33` | Local `/clear [diag \| all]` chat command & active transfer bounds safety | `2e1d08f` | Local commit (`In Progress`) |
| `#34` | `/nuke` self-destruct (replacing `/panic --shred`) + `internal/skull` + terminal close | `21d8787` | Local commit (`In Progress`) |
| `#35` | Omit Tor `GetInfo("address")` apparent IP from `/circuit` & `-v` snapshots | `9161c53` | Local commit (`In Progress`) |
| `#36` | Host/Join Session Options modal (`-v`, `Auto-Accept`, `Burner`) & Passphrase `Ctrl+B` Burner shortcut | `3394409`, `d845047` | Local commits (`In Progress`) |
| `#37` | Guided 3-step Feedback wizard (`StateFeedback`), `/feedback`, `--feedback` & outside-Tor OPSEC gate | `3bae93b` | Local commit (`In Progress`) |
| `#38` | Immediate `"Host is busy"` rejection gate (`onionGate` + `VEIL-BUSY-v1`) for busy 1:1 hosts | `3f31aba` | Local commit (`In Progress`) |

[[Project Summary]] [[v1.0.0-alpha.4]] [[CI-CD & Release Pipeline]] [[AGY - Active Development Memory]]
