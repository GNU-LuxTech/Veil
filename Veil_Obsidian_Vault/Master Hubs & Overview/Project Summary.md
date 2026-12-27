---
authors: [Mattia]
date: 2026-12-24
time: "02:28"
tags: [veil, summary, hub]
status: active
---

Related: [[README]], [[Important Reminders & Follow-Ups]], [[Cryptography & Identity Architecture]], [[SAS Verification & TOFU Key Pinning]], [[Tor Integration & Verbose Diagnostics]], [[TUI Architecture & Engineering Decisions]], [[CI-CD & Release Pipeline]], [[AGY - Instructions]], [[AGY - Memory]], [[AGY - Active Development Memory]].

# Veil — Project Summary

### *Ephemeral. Encrypted. Untraced.*

> A session-based, P2P terminal messaging application built on Tor v3 onion services.
> No servers. No logs. No persistence. If you're not there to receive it, it doesn't exist.

> [!warning] Experimental & Unaudited
> Veil is an experimental, unaudited personal project built on well-regarded cryptographic primitives. Do not rely on it for high-stakes threat models without an independent security audit.

> [!info] Canonical Source of Truth
> On `2026-12-26`, the former `VEIL_PROJECT.md` (root and vault copies) and `App Overview.md` were merged into this note. `Project Summary.md` is now the single canonical overview, architecture, threat-model, and roadmap hub inside `Veil_Obsidian_Vault/`; the repository root [README.md](../../README.md) remains the public GitHub-facing documentation.

---

## 1. Project Overview & Core Principles

| Attribute | Details |
| :--- | :--- |
| **Repository** | `GNU-LuxTech/Veil` (public, GPLv3) |
| **License & Trademark** | [[LICENSE]] (GPLv3) · [[TRADEMARK]] |
| **Purpose** | Terminal-based, session-only P2P encrypted messaging app with no accounts, no servers, and no message history |
| **Language & Toolchain** | Go `1.26.5` (`go.mod`) |
| **Terminal UI** | `charmbracelet/bubbletea` `v1.3.10`, `charmbracelet/bubbles` `v1.0.0`, `charmbracelet/lipgloss` `v1.1.0` |
| **Transport / Anonymity** | Tor v3 Onion Services via `cretz/bine` `v0.2.0` + embedded `tor.exe` (`go:embed`) |
| **Cryptography** | `golang.org/x/crypto` `v0.54.0` — Ed25519 identity, X25519 ECDH session handshake, XChaCha20-Poly1305 AEAD, Argon2id (`t=3`, `m=64 MiB`, `p=4`), NATO-phonetic SAS + TOFU key pinning |
| **Target Platform** | Windows (single self-contained `veil.exe` with embedded `tor.exe`; cross-platform planned) |
| **Documentation Vault** | `Veil_Obsidian_Vault/` (4-folder standardized layout) |

### Core Philosophy

| Principle | What It Means in Practice |
| :--- | :--- |
| **Zero persistence** | Messages exist only in RAM. No chat logs, no database, no message history on disk. |
| **Zero identity** | No phone number, no email, no username registry. Your Ed25519 keypair *is* your identity (`.onion` address). |
| **Zero servers** | No central infrastructure. Tor handles routing and NAT traversal. |
| **Zero trust** | You explicitly accept every incoming connection (unless `--auto-accept` is enabled for saved contacts only). |
| **Synchronous only** | Both parties must be online simultaneously. No offline delivery or store-and-forward, by design. |

### What Veil Is NOT

- **Not asynchronous** — if the peer is offline, the message doesn't exist.
- **Not a group chat** — sessions are strictly 1-to-1.
- **Not a phone number replacement** — 56-character Tor v3 `.onion` addresses are your identity.
- **Not cloud-synced** — there is no cloud or backup.
- **Not recoverable** — lose your private key or passphrase, lose your identity.

### Why Tor Onion Services?

| Problem | Standard P2P | Veil (Tor v3 Onion) |
| :--- | :--- | :--- |
| **NAT traversal** | STUN/TURN servers required | Handled natively by Tor |
| **IP anonymity** | IP exposed to peer | Neither peer sees the other's IP |
| **Address stability** | IP changes constantly | `.onion` address stays static for a given keypair |
| **Discovery** | DHT broadcasts presence | No broadcasting; invite-only out-of-band |
| **Infrastructure** | Relay servers cost money | Tor network is free and distributed |

---

## 2. Repository Layout

```text
Veil_App/
├── .github/workflows/
│   ├── ci.yml                              # Push/PR CI: go vet, go test -race, Windows build & Linux cross-check
│   └── release.yml                         # Tag-triggered Draft Release build + SHA256SUMS
├── .gitignore                              # Ignores binaries (except tor.exe), Tor data, **/.obsidian/, **/.trash/, secrets
├── README.md                               # Public GitHub README
├── LICENSE.md                              # GNU GPLv3 license text
├── TRADEMARK.md                            # Veil name & logo trademark policy
├── Veil_Logo.png                           # Project logo asset
├── go.mod / go.sum                         # Go 1.26.5 module & dependency checksums
├── main.go                                 # Entrypoint, Bubble Tea TUI, split diagnostics drawer, Tor daemon, handshake & P2P session engine
├── verbose.go                              # Thread-safe RAM-only 500-line verbose hub, cover counters & TTY-aware stderr mirror
├── vault.go                                # KEK-DEK envelope vault (vault.key), HKDF subkeys, encrypted identity.key & wipeBytes
├── framing.go                              # Padded AEAD framing (512B / 32 KiB), directional sessionConn & jitter cover traffic
├── panic.go                                # /panic & F12 RAM/clipboard/Win+V wipe, Tor kill, scrollback clear & full --shred
├── clipboard_windows.go                    # Win32 EmptyClipboard, privacy copy formats & WinRT Clipboard.ClearHistory (STA)
├── clipboard_other.go                      # Non-Windows clipboard stubs for cross-platform builds
├── canary.go                               # Local TOFU canary.sha256 pinning, --canary-verify/--canary-update & tor.exe check
├── crypto.go                               # Argon2id KDF, directional HKDF-SHA256 session keys & NATO SAS generation (VEIL-SAS-v1)
├── contacts.go                             # Encrypted local contact book, atomic writes & Ed25519 key pinning (~/.veil/contacts.json)
├── verbose_test.go                         # Unit tests for 500-line ring buffer, Ctrl+L/Tab drawer layout, framing hygiene & panic wipe
├── tui_layout_test.go                      # Unit tests for framed 3-box layout, exact row budget & 3-pane Tab focus cycle
├── vault_test.go                           # Unit tests for vault.key, rewrap, identity rotation, legacy guard & passphrase UI flow
├── panic_test.go                           # Unit tests for RAM/clipboard wipe, Tor artifact + CWD shred & safe /copy commands
├── clipboard_windows_test.go               # Non-destructive Win32 format registration & WinRT IClipboardStatics2 activation tests
├── canary_test.go                          # Unit tests for TOFU canary pinning, mismatch, update, burner mode & tor.exe check
├── crypto_test.go                          # Unit tests for Argon2id derivation & SAS generation
├── contacts_test.go                        # Unit tests for encrypted contacts CRUD, tamper rejection & burner mode
├── protocol_test.go                        # Unit tests for filename sanitization, handshake, framing, accept-byte & -v hygiene
├── rsrc_windows_386.syso                   # Windows 32-bit icon/manifest resource
├── rsrc_windows_amd64.syso                 # Windows 64-bit icon/manifest resource
├── tor.exe                                 # Embedded Windows Tor binary (tracked for go:embed)
├── veil.exe                                # Compiled self-contained binary (gitignored)
└── Veil_Obsidian_Vault/
    ├── Master Hubs & Overview/
    │   ├── Project Summary.md              # This canonical hub, roadmap & Rule 6 registry
    │   ├── README.md                       # Vault companion to root README.md
    │   ├── Important Reminders & Follow-Ups.md # Operational, signing, audit & repo hygiene checklist
    │   ├── LICENSE.md                      # Verbatim GPLv3 license copy
    │   └── TRADEMARK.md                    # Trademark policy copy
    ├── Core Technical Specifications/
    │   ├── Cryptography & Identity Architecture.md # Identity persistence, Argon2id/XChaCha20, handshake & framing
    │   ├── SAS Verification & TOFU Key Pinning.md  # VEIL-SAS-v1, interactive modal, mismatch warning & contacts.json
    │   ├── Tor Integration & Verbose Diagnostics.md # Embedded tor.exe, bine control port & -v mode
    │   ├── TUI Architecture & Engineering Decisions.md # 11-state Bubble Tea machine, splash, file transfer & ADRs
    │   └── CI-CD & Release Pipeline.md     # GitHub Actions CI/release workflows, offline PGP & Veil_Website handoff
    ├── Active Development/
    │   ├── AGY - Active Development Memory.md # 5-tier Go/Tor/crypto/TUI work log (with Jul–Sep 2026 backfill)
    │   └── Releases/
    │       ├── v1.0.0-alpha.md
    │       ├── v1.0.0-alpha.2.md
    │       ├── v1.0.0-alpha.3.md
    │       ├── v1.0.0-alpha.4.md
    │       └── Unreleased (Post v1.0.0-alpha.3).md
    └── AGY Governance & Engineering Log/
        ├── AGY - Instructions.md           # Rules 1–10 scoped strictly to GNU-LuxTech/Veil
        └── AGY - Memory.md                 # 5-tier vault & governance work log
```

---

## 3. Architecture & Current Implementation

### Component Breakdown

- **`main.go`** — Bubble Tea TUI state machine (11 states), hybrid CLI/TUI flag dispatch (`--listen`, `--connect`, `--burner-mode`, `--auto-accept`, `--quiet`, `--change-passphrase`, `-v`, `--help`/`-h`), embedded Tor daemon lifecycle via `cretz/bine`, stderr-only `-v` diagnostic logger (`vlog()`), Ed25519-authenticated X25519 handshake (`performHandshake`), automatic `.onion` binding check (MITM detection), padded XChaCha20-Poly1305 framing via `framing.go`, safe `.onion` copy (`c` hotkey on host wait screen, `/copy`, `/copy peer`), and slash commands (`/help`, `/sas`, `/verify`, `/copy`, `/add`, `/remove`, `/send`, `/accept`, `/reject`, `/panic`). See [[TUI Architecture & Engineering Decisions]] and [[Tor Integration & Verbose Diagnostics]].
- **`vault.go`** — KEK-DEK envelope vault managing `~/.veil/vault.key` (88B, Argon2id + XChaCha20-Poly1305), deriving independent HKDF-SHA256 subkeys (`VEIL-IDENTITY-v1`, `VEIL-CONTACTS-v1`), encrypting `identity.key` (104B) and supporting 1-file atomic `rewrapVault()`, identity rotation without losing contacts, and `wipeBytes()`.
- **`crypto.go`** — Provides Argon2id (`Time=3`, `Memory=64 MiB`, `Threads=4`, `KeyLen=32`) key derivation (`deriveKeyBytes`) and domain-separated (`VEIL-SAS-v1`) 4-token NATO-phonetic SAS codes & 8-byte hex fingerprints.
- **`contacts.go`** — Manages encrypted `~/.veil/contacts.json` (XChaCha20-Poly1305, 24B nonce, mode `0600`, atomic writes) storing nickname, `.onion` address, pinned Ed25519 `PubKey`, and `Verified` flag (disabled on disk in `--burner-mode`). See [[SAS Verification & TOFU Key Pinning]].

### Connection Workflow

```text
[Peer A]                                                     [Peer B]
  │                                                            │
  ├────── Tor v3 Onion Service Connection (bine) ──────────────┤
  │                                                            │
  ├────── X25519 ECDH + Ed25519-Signed Handshake (128B) ───────┤
  │                                                            │
  ├────── .onion Binding Check + Optional SAS / TOFU Pin ──────┤
  │                                                            │
  └────── XChaCha20-Poly1305 Frames (RAM-Only Messages) ───────┘
```

### Storage & Ephemerality

- **RAM only:** Chat messages, ephemeral X25519 keys, ECDH shared secrets, and active session keys.
- **Disk (`~/.veil/`):** `vault.key` (88B Argon2id + XChaCha20-Poly1305), `identity.key` (104B encrypted), `contacts.json` (encrypted, `0600`) — all skipped in `--burner-mode` — plus `tor-listen/` & `tor-connect/` (extracted `tor.exe`, data, `tor.log`).
- **Disk (user-accepted transfers):** `~/Downloads/<filename>`.

### Threat Model Summary

- **Designed to protect against:** Mass surveillance/metadata collection by central servers (none exist), IP address exposure to peers, impersonation/MITM (automatic `.onion` binding + optional SAS & TOFU pinning), and post-session message recovery (no message persistence).
- **Does NOT protect against (yet):** Compromised endpoint/keylogger/root access, physical shoulder-surfing, traffic analysis (no traffic padding/cover traffic yet), weak/reused master passphrases, plaintext `contacts.json`, losing your private key/passphrase, or social engineering.

### Licensing & Trademark Philosophy

Veil is **open-source / publicly auditable under GNU GPLv3** ([[LICENSE]]) so anyone can inspect and verify its cryptography while derivative works remain open under the same license. The **Veil name and logo** are protected separately by [[TRADEMARK]], preventing modified forks from being marketed as official Veil.

### Known Issues

- **Pre-`v1.0.0` compatibility policy:** No backwards compatibility is guaranteed until `v1.0.0` is officially released (see [[Important Reminders & Follow-Ups]]). Upgrading from pre-envelope alpha builds (`v1.0.0-Alpha.3` or earlier) requires removing legacy standalone `identity.key` / plaintext `contacts.json` from `~/.veil/` before initializing `vault.key`.

---

## 4. Phased Roadmap (Canonical)

### Phase 1 — Core
- [x] Keypair generation on first launch (`e1362ad`)
- [x] Embedded Tor daemon via `bine` (`2f0b0b2`, `84e8dba`, `8835eba`)
- [x] Onion service creation and display (`2f0b0b2`)
- [x] Outbound connection to a peer's onion address (`44dd5c0`)
- [x] Inbound connection listener with accept/reject prompt (`84e8dba`)
- [x] X25519 session key exchange (`ea2995b`)
- [x] XChaCha20-Poly1305 encrypted message stream (`ea2995b`)
- [x] Basic TUI (send/receive messages) (`9fb7a0d`)

### Phase 2 — Master UI
- [x] Interactive TUI Main Menu (Host vs Join) (`2ee7ac3`, `9fb7a0d`)
- [x] Graceful CLI flag bypass (hybrid CLI/TUI mode) (`9fb7a0d`)
- [x] Loading screens (Tor daemon startup, onion service creation) (`9fb7a0d`)
- [x] Address input form (`9fb7a0d`)

### Phase 3 — Features
- [x] `/send` file transfer over active session (`c6e539c`)
- [x] Contact alias system (local nickname → onion address mapping, `Ctrl+S`/`Ctrl+D` UI) (`fe82fcd`, `1533b75`)
- [x] `--auto-accept` whitelist for trusted addresses (`4fa152e`)
- [x] `--help` flag with styled usage output (`c6e539c`)
- [x] `--change-passphrase` flag & Main Menu flow to re-wrap `vault.key` without rewriting identity or contacts *(completed `2026-12-26`, M2, `[P3.5]`)*
- [x] `-v` verbose diagnostic mode (crypto step tracing, Tor circuit relay fingerprints via `bine` control protocol; *live runtime test pending*)

### Phase 4 — Hardening
- [x] Peer identity verification (SAS / Short Authentication String fingerprinting with NATO alphabet & digits) (`c73bbec`)
- [x] Trust-on-First-Use (TOFU) key pinning & key mismatch detection warning (`c73bbec`)
- [x] KEK-DEK envelope vault (`vault.key`) & encrypted `contacts.json` at rest *(completed `2026-12-26`, M2, `[P4.4]`)*
- [x] Anti cold boot attack `/panic` command RAM wipe (`F12` global hotkey, Windows clipboard + unpinned `Win+V` history wipe, safe `.onion` copy flags, full `~/.veil/` + Tor artifact `/panic --shred`; best-effort under Go GC) *(completed `2026-12-26`, M4 + manual-test polish, `[P4.6]`)*
- [x] Directional HKDF-SHA256 session keys & traffic padding (`512B` / `32 KiB` + jitter `MsgTypeDummy` cover frames) *(completed `2026-12-26`, M3, `[P4.5]`)*
- [x] Canary mode (detect if binary or extracted `tor.exe` has been tampered) *(completed `2026-12-26`, M4, `[P4.6]`)*

> [!note] Unnumbered Future Tracks
> Phases 1–4 are complete as of `v1.0.0-Alpha.4`. Upcoming refinements and pre-`v1.0.0` release gates have no fixed phase number or schedule — they are subject to change as manual testing and development evolve.

### Active — Refinements & Polish (Evolving)
- [x] Split `-v` diagnostics drawer (in-TUI Bubble Tea log sink, `/verbose on | off`, `/circuit [all]`, `Ctrl+L` hide/show) *(completed `2026-12-27`, GitHub `#26`, Milestone `#6`)*
- [x] Framed 3-box TUI session layout & 3-pane `Tab` focus cycle (`Input → Chat → Diagnostics`) *(completed `2026-12-27`, GitHub `#27`, Milestone `#6`)*
- [ ] Manual-testing UX/TUI polish & incremental hardening

### Horizon — Road to `v1.0.0` (Unscheduled)
- [ ] Independent third-party security audit *(GitHub `#23`, Milestone `#5`)*
- [ ] Multi-platform builds (Linux, macOS, Windows, Android via Termux) *(GitHub `#24`, Milestone `#5`)*
- [ ] `v1.0.0` public release & backwards-compatibility lock *(GitHub `#25`, Milestone `#5`)*

*(Opt-in local session transcripts were deliberately dropped from the roadmap in `1c4e782` to preserve strict zero-persistence for messages.)*

---

## 5. Vault Notes Map (Rule 6 Registry)

### `Master Hubs & Overview/`
- [[Project Summary]] — Canonical hub, architecture summary, phased roadmap, and complete vault registry.
- [[README]] — Vault companion note to the repository root [README.md](../../README.md).
- [[Important Reminders & Follow-Ups]] — Release signing, embedded Tor updates, audit checklist, and repo hygiene items.
- [[LICENSE]] — Verbatim GNU General Public License v3.0 text.
- [[TRADEMARK]] — Veil name and logo trademark policy.

### `Core Technical Specifications/`
- [[Cryptography & Identity Architecture]] — Identity persistence trade-off, Argon2id + XChaCha20-Poly1305 at rest, 8-step handshake, and wire framing.
- [[SAS Verification & TOFU Key Pinning]] — `VEIL-SAS-v1` NATO code, `/sas` & `/verify` modal, TOFU mismatch warnings, and `contacts.json`.
- [[Tor Integration & Verbose Diagnostics]] — Embedded `tor.exe`, `bine` control protocol, `-v` stderr diagnostics, and privacy-by-construction.
- [[TUI Architecture & Engineering Decisions]] — 11-state Bubble Tea machine, splash screen, file transfer protocol, slash commands, and ADRs.
- [[CI-CD & Release Pipeline]] — GitHub Actions CI/release workflows, offline PGP signing, and `Veil_Website` `--stub` handoff runbook.

### `Active Development/`
- [[AGY - Active Development Memory]] — Reverse-chronological log of Go, TUI, crypto, Tor, and build work (including Jul–Sep 2026 backfill).

#### `Active Development/Releases/`
- [[v1.0.0-alpha]] — Initial alpha release changelog link.
- [[v1.0.0-alpha.2]] — Persistent encrypted `identity.key` & `--burner-mode` release notes.
- [[v1.0.0-alpha.3]] — Contacts menu, `/help`, and `--auto-accept` release notes.
- [[v1.0.0-alpha.4]] — Phase 4 hardening release notes (`vault.key`, SAS/TOFU, HKDF + padding, `/panic` + clipboard/`Win+V`, Canary Mode, `-v`, CI/CD).
- [[Unreleased (Post v1.0.0-alpha.3)]] — Archived draft changelog (shipped in [[v1.0.0-alpha.4]]).

### `AGY Governance & Engineering Log/`
- [[AGY - Instructions]] — Active Rules 1–10, note template, and dual-log routing specification.
- [[AGY - Memory]] — Reverse-chronological log of vault, governance, and documentation work.

---

*"Privacy is not about having something to hide. It's about having something to protect."*
