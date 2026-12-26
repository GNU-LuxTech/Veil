---
authors: [Mattia]
date: 2026-12-26
time: "01:45"
tags: [veil, release, alpha, unreleased, changelog]
status: archived
---

> [!info] Shipped in [[v1.0.0-alpha.4]]
> Everything drafted below was released in **`v1.0.0-Alpha.4`** (`2026-12-26`). Kept for historical reference.

Back to [[Project Summary]]. Related: [[v1.0.0-alpha.3]], [[v1.0.0-alpha.4]], [[AGY - Active Development Memory]].

# Unreleased (Post `v1.0.0-alpha.3`)

Draft changelog accumulating all changes since `v1.0.0-alpha.3` (`2026-08-14`). Do not publish as final release notes until uncommitted work (`-v`) is live-tested and `--change-passphrase` / audit items are triaged.

---

## Added

- **SAS Identity Verification (`c73bbec`, `2026-08-23`):**
  - Domain-separated (`VEIL-SAS-v1`) 4-token NATO phonetic SAS code and 8-byte hex fingerprint computed from sorted Ed25519 public keys and the X25519 ECDH shared secret (`crypto.go:generateSAS`).
  - Interactive centered Lipgloss verification modal triggered by both `/sas` and `/verify` inside `StateChat`.
  - Post-verification **Save Verified Contact** nickname prompt when confirming an unsaved peer.
- **TOFU Key Pinning & Mismatch Detection (`c73bbec`, `2026-08-23`):**
  - Upgraded `contacts.json` schema to store base64 Ed25519 `PubKey` and `Verified` flag (with automatic migration from legacy `map[string]string` files).
  - Silent verified reconnect (`✓ Peer identity: VERIFIED` / `[✓ VERIFIED]` header badge) and inline verification badges in the Saved Contacts list.
  - Loud `StateKeyMismatchWarning` security screen when a known contact's Ed25519 key differs from the pinned key (`[y/N]`, defaulting to abort).
- **ASCII Splash Screen & `--quiet` Flag (`a80602f`, `2026-09-10`):**
  - Rendered as Bubble Tea `StateSplash` (`750ms` transition) with Lipgloss-styled purple ASCII `"VEIL"` logo and subtitle.
  - Automatically skipped for CLI fast-track modes (`--listen` / `--connect`) and suppressible outright via `--quiet`.
- **Verbose Diagnostic Mode (`-v`, uncommitted, `2026-09-21`):**
  - Dim-cyan stderr-only (`[veil:v]`) diagnostic stream tracing Tor daemon startup, apparent IP & `BUILT` circuit relay fingerprints via `bine`'s control protocol (`GetInfo`), v3 onion creation, dial flow, and 8-step handshake execution.
  - Zero disk log writes; explicitly notes peer circuits are invisible by design and Guard relays are sticky by design.
  - *Status:* Compiled cleanly into `veil.exe`; live runtime test pending.
- **Windows Clipboard Wipe & Safe `.onion` Copy (post-M4 manual-test polish, `2026-12-26`):**
  - `/panic` (`F12`) now empties the active Windows clipboard via Win32 `EmptyClipboard()` and clears unpinned `Win+V` Clipboard History via STA WinRT `IClipboardStatics2::ClearHistory()` (non-Windows builds use a clean stub).
  - Added host-wait `c` hotkey plus `/copy` and `/copy peer` slash commands stamping `CanIncludeInClipboardHistory=0`, `CanUploadToCloudClipboard=0`, and `ExcludeClipboardContentFromMonitorProcessing`.
- **Standardized Obsidian Vault Structure (`2026-12-24`–`2026-12-26`):**
  - Reorganized `Veil_Obsidian_Vault/` into the 4-folder governance structure (`AGY - Instructions.md` Rules 1–9), consolidated `Project Summary.md` as the single canonical hub, created 4 Core Technical Specification notes, and backfilled `AGY - Active Development Memory.md`.

## Fixed

- **`/panic --shred` Left Behind Tor Artifacts & `~/.veil/` (`2026-12-26`):** Force-terminates and waits for `tor.exe` before shredding, recursively shreds `tor-connect/` & `tor-listen/` session artifacts (`state`, `tor.log`, `lock`, etc.), moves CWD out of `~/.veil/`, skips self-deletion when `veil.exe` itself resides inside `~/.veil/`, and retries `os.RemoveAll` until the folder is removed.
- **Direct `.exe` Launch / Splash-to-Tor Black Screen (`2026-09`):** Resolved an issue where launching `veil.exe` directly by double-click caused Host startup to turn black after `"Starting Tor daemon (may take 30-60s)..."`.

## Partially Implemented / Known Issues

- **`--change-passphrase` (`ff749d7`, `2026-08-23`):** CLI flag and `StateChangePassphrase` model fields are scaffolded, but `Update()` / `View()` UI handlers are not yet wired up.
- **Plaintext `contacts.json`:** Saved contacts, pinned public keys, and verification flags are stored unencrypted (`0600` OS permissions only).
- **Pre-audit follow-ups:** See [[Important Reminders & Follow-Ups]] for `-v` session-key prefix sanitization, server-side `0x01` acceptance-byte edge cases (`autoAccept` / `StateKeyMismatchWarning`), and receiver filename sanitization (`filepath.Base`).
