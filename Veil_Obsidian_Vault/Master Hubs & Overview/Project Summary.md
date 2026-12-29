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

- **Not asynchronous** — if the peer (or room host) is offline, the message doesn't exist.
- **Not a persistent or large-scale group chat** — supports 1-to-1 sessions and RAM-only ephemeral drop-in rooms (`2–8` participants) hosted in the Host's memory; rooms evaporate when the Host leaves.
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
│   ├── ci.yml                              # Push/PR CI: go vet, go test -race, Windows build (./cmd/veil) & Linux cross-check
│   └── release.yml                         # Tag-triggered Draft Release build (./cmd/veil) + SHA256SUMS
├── .gitignore                              # Ignores binaries (except internal/tor/tor.exe), Tor data, **/.obsidian/, **/.trash/, secrets
├── LICENSE.md                              # GNU GPLv3 license text
├── README.md                               # Public GitHub README
├── TRADEMARK.md                            # Veil name & logo trademark policy
├── go.mod / go.sum                         # Go 1.26.5 module & dependency checksums
├── veil.exe                                # Compiled self-contained binary (gitignored)
├── assets/
│   └── Veil_Logo.png                       # Project logo asset
├── cmd/veil/
│   ├── main.go                             # Thin CLI entrypoint: flags, --help, Canary CLI/startup gate, -v boot & tui.Run
│   ├── rsrc_windows_386.syso               # Windows 32-bit icon/manifest resource (linked into package main)
│   └── rsrc_windows_amd64.syso             # Windows 64-bit icon/manifest resource (linked into package main)
├── internal/
│   ├── canary/                             # Local TOFU canary.sha256 pinning, --canary-verify/--canary-update + tests
│   ├── clipboard/                          # Win32 EmptyClipboard, privacy copy formats, WinRT ClearHistory (STA) & stubs + tests
│   ├── crypto/                             # Argon2id KDF, directional HKDF-SHA256 session keys, NATO SAS (VEIL-SAS-v1), IdentityFingerprint (VEIL-ID-FP-v1), WipeBytes + tests
│   ├── diag/                               # Thread-safe RAM-only 500-line diagnostics hub, color-coded levels & stderr mirror + tests
│   ├── protocol/                           # Padded AEAD framing (512B / 32 KiB), jitter cover traffic, X25519+Ed25519 handshake, AEAD SessionHello/Decision, VEIL-BUSY/FULL sentinels, download sanitization + tests
│   ├── room/                               # Ephemeral Group Room Star Hub, Guest Client, Ed25519 author-signed envelopes (VEIL-ROOM-MSG-v1), Host-signed rosters (VEIL-ROOM-ROSTER-v1), AEAD knock tokens + tests
│   ├── screen/                             # Passive read-only Windows process-list capture/overlay/remote-desktop detector (CreateToolhelp32Snapshot) & stubs + tests
│   ├── skull/                              # Zero-dep TrueColor binary-matrix /nuke skull animation, live status feed & parent shell close + tests
│   ├── tor/                                # //go:embed tor.exe, extraction/SHA-256 verification, panic stop & compact circuit parser + tests
│   ├── tui/                                # Bubble Tea 16-state app (styles, model, update, chat, room, layout, view, commands, legal, support, feedback, panic) + full TUI tests
│   └── vault/                              # ~/.veil/ config dir, atomic writes, vault.key envelope, identity.key, contacts.json, ShredVeilDirWithProgress + tests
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
    │   ├── TUI Architecture & Engineering Decisions.md # 16-state Bubble Tea machine, splash, room lobby UI, file transfer & ADRs
    │   ├── Ephemeral Group Rooms & Lobby Architecture.md # Active Alpha.6 spec: Star Hub + Ed25519 author-signed Tor lobbies (`#40`)
    │   ├── Decentralized Tor Forum & Sibling Product Exploration.md # Draft post-v1.0.0 brainstorm: separate Tor Forum/BBS sibling product & monetization
    │   └── CI-CD & Release Pipeline.md     # GitHub Actions CI/release workflows, offline PGP & Veil_Website handoff
    ├── Active Development/
    │   ├── AGY - Active Development Memory.md # 5-tier Go/Tor/crypto/TUI work log (with Jul–Sep 2026 backfill)
    │   └── Releases/
    │       ├── v1.0.0-alpha.md
    │       ├── v1.0.0-alpha.2.md
    │       ├── v1.0.0-alpha.3.md
    │       ├── v1.0.0-alpha.4.md
    │       ├── v1.0.0-alpha.5.md
    │       └── v1.0.0-alpha.6.md
    └── AGY Governance & Engineering Log/
        ├── AGY - Instructions.md           # Rules 1–12 scoped strictly to GNU-LuxTech/Veil
        └── AGY - Memory.md                 # 5-tier vault & governance work log
```

---

## 3. Architecture & Current Implementation

### Component Breakdown

- **`cmd/veil`** — Thin CLI entrypoint (`main.go`) plus Windows icon resources (`rsrc_windows_*.syso`): parses flags (`--listen`, `--room`, `--max-peers`, `--connect`, `--burner-mode`, `--auto-accept`, `--quiet`, `--change-passphrase`, `--canary-verify`, `--canary-update`, `-v`, `--help`), runs the Canary verification gate, initializes `-v` diagnostics, and launches `tui.Run()`.
- **`internal/tui`** — Modular 16-state Bubble Tea TUI (`styles.go`, `model.go`, `update.go`, `chat.go`, `room.go`, `layout.go`, `view.go`, `commands.go`, `legal.go`, `support.go`, `feedback.go`, `panic.go`): interactive standby splash, centered pre-session cards (`Ctrl+B` burner mode, Host/Room/Join `StateSessionOptions` modal, `StateRoomKnock` passcode prompt, 3-step `StateFeedback` wizard), framed 3-box session layout, 3-pane `Tab` focus cycle, interactive SAS & guest-to-guest `VEIL-ID-FP-v1` modal, 1:1 & group room slash commands (`/help`, `/clear [diag|all]`, `/license`, `/feedback`, `/support`, `/sas`, `/verify`, `/who`, `/admit`, `/deny`, `/kick`, `/lock`, `/unlock`, `/verbose on|off`, `/circuit [all]`, `/copy`, `/copy peer`, `/add`, `/remove`, `/send`, `/accept`, `/reject`, `/panic`, `/nuke`), async Tor/room/file-transfer workers, and emergency RAM/clipboard wipe (`F12`). See [[TUI Architecture & Engineering Decisions]].
- **`internal/crypto`** — Pure cryptographic primitives: Argon2id (`t=3`, `m=64 MiB`, `p=4`, `32B`), directional HKDF-SHA256 session AEAD derivation (`VEIL-SESSION-SALT-v2`), domain-separated (`VEIL-SAS-v1`) 4-token NATO-phonetic SAS codes & 8-byte hex fingerprints, deterministic guest-to-guest Ed25519 identity fingerprints (`VEIL-ID-FP-v1`), and `WipeBytes()`.
- **`internal/protocol`** — Signed ephemeral X25519 + Ed25519 handshake (`PerformHandshake`), zero-CPU pre-handshake sentinels (`VEIL-BUSY-v1`, `VEIL-FULL-v1`), padded XChaCha20-Poly1305 framing (`512B` chat/control buckets / `32 KiB` file chunks), AEAD `SessionHello`/`SessionDecision` capability negotiation, randomized-jitter cover traffic (`SessionConn`), and `SanitizeDownloadName()`.
- **`internal/room`** — Acyclic Ephemeral Group Rooms Star Hub & Guest Client (`envelope.go`, `hub.go`, `client.go`): per-message Ed25519 author signatures (`VEIL-ROOM-MSG-v1` with `roomID` + monotonic `(joinEpoch, seq)` replay protection), Host-signed roster updates (`VEIL-ROOM-ROSTER-v1`), constant-time AEAD knock passcode verification (`VEIL-ROOM-KNOCK-v1`), non-blocking buffered per-peer fan-out, and silent `/panic` teardown. See [[Ephemeral Group Rooms & Lobby Architecture]].
- **`internal/vault`** — `~/.veil/` storage & atomic writes, KEK-DEK envelope `vault.key` (88B), HKDF-SHA256 subkeys (`VEIL-IDENTITY-v1`, `VEIL-CONTACTS-v1`), encrypted `identity.key` (104B) and `contacts.json` (disabled on disk in `--burner-mode`), 1-file passphrase rewrap, and `ShredVeilDirWithProgress()` for `/nuke`. See [[SAS Verification & TOFU Key Pinning]].
- **`internal/tor` & `internal/canary` & `internal/diag` & `internal/clipboard` & `internal/screen` & `internal/skull`** — Embedded `tor.exe` (`//go:embed`) + SHA-256 verification + compact circuit parser (`internal/tor`); local TOFU binary integrity pinning (`internal/canary`); RAM-only 500-line color-coded diagnostics hub (`internal/diag`); pure-Go Win32/WinRT clipboard privacy copy & `Win+V` history clearing (`internal/clipboard`); passive read-only Windows screen-capture/overlay/remote-desktop detector (`internal/screen`); zero-dep TrueColor binary-matrix `/nuke` skull animation, real-event status cascade & safe parent shell close (`internal/skull`). See [[Tor Integration & Verbose Diagnostics]].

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
- **Does NOT protect against (yet):** Compromised endpoint/keylogger/root access, physical shoulder-surfing, global passive traffic analysis (`512B`/`32 KiB` padding and `3s`–`12s` jitter cover traffic obscure sizes and casual bursts, not constant-rate anonymity), **group-room Host visibility/moderation** (in Star Hub group rooms, the Host participates in plaintext and controls admission/delivery, though Ed25519 author signatures prevent message spoofing or replay), pinned `Win+V` / pre-synced Cloud Clipboard entries or manual terminal `Ctrl+C`, weak/reused master passphrases, losing your private key/passphrase, or social engineering.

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
- [x] Split `-v` diagnostics drawer (in-TUI Bubble Tea log sink, `/verbose on | off`, `/circuit [all]`, `Ctrl+L` hide/show; apparent IP omitted) *(completed `2026-12-27`–`28`, GitHub `#26`, `#35`)*
- [x] Framed 3-box TUI session layout, 3-pane `Tab` focus cycle, pulsing standby splash, centered pre-session cards & Host/Join Session Options (`[Ctrl+B]` burner shortcut) *(completed `2026-12-27`–`28`, GitHub `#27`, `#31`, `#32`, `#36`)*
- [x] Modular Go workspace (`cmd/veil/` + 9 `internal/` packages), GPLv3 legal/support viewers, guided 3-step Feedback wizard, local `/clear [diag | all]`, `/nuke` self-destruct (`internal/skull`), and 1:1 `"Host is busy"` gate (`onionGate` + `VEIL-BUSY-v1`) *(completed `2026-12-27`–`28`, GitHub `#28`–`#30`, `#33`, `#34`, `#37`, `#38` — shipped in [[v1.0.0-alpha.5]])*
- [x] [[Ephemeral Group Rooms & Lobby Architecture]] (`2–8` peer Star Hub + Ed25519 author signatures `VEIL-ROOM-MSG-v1`, Host-signed rosters `VEIL-ROOM-ROSTER-v1`, optional AEAD knock passcode, `VEIL-ID-FP-v1` guest-to-guest verification, Main Menu `Host a Room (Lobby)` & `--room` / `--max-peers` flags, `/who`, `/admit`, `/deny`, `/kick`, `/lock`, `/unlock`) *(implemented `2026-12-28`, GitHub `#40`)*
- [x] `Alpha.6` UX & OPSEC Polish — Main Menu width-safe emojis + legacy fallback & divider, `/exit` return to Main Menu, centered chat welcome banner, framed purple transfer card (`1B`), live-resize rounded chat & system boxes (`2A`), passphrase-locked `F10` Privacy Curtain (`3`-try `/panic` + idle `--auto-lock` / `/autolock`), passive Windows capture-software notice (`internal/screen`), taskbar-only `/bell`, and inline `/` slash-command completion *(implemented `2026-12-28`, GitHub `#41`)*
- [ ] Live Tor Round-Trip Latency (`/ping`) & ongoing pre-`v1.0.0` refinements *(GitHub `#42`)*

### Horizon — Road to `v1.0.0` (Unscheduled)
- [ ] Independent third-party security audit *(GitHub `#23`, Milestone `#5`)*
- [ ] Multi-platform builds (Linux, macOS, Windows, Android via Termux) *(GitHub `#24`, Milestone `#5`)*
- [ ] Dedicated Desktop GUI track (`cmd/veil-gui/` + `internal/gui/` sharing `internal/` core) with native `HWND`-owned `WDA_EXCLUDEFROMCAPTURE` screen-capture protection *(future branch)*
- [ ] `v1.0.0` public release & backwards-compatibility lock *(GitHub `#25`, Milestone `#5`)*
- [ ] Post-`v1.0.0` sibling product exploration: [[Decentralized Tor Forum & Sibling Product Exploration]] *(separate repository after Veil `v1.0.0`)*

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
- [[TUI Architecture & Engineering Decisions]] — 16-state Bubble Tea machine, splash screen, centered cards, room lobby UI, feedback wizard, file transfer, slash commands, and ADRs.
- [[Ephemeral Group Rooms & Lobby Architecture]] — Active `Alpha.6` specification (`#40`) for invite-only Tor lobbies (Star Hub + Ed25519 author-signed messages, optional AEAD knock passcode, `/who`, `/admit`, `/deny`, `/kick`, `/lock`, `/unlock`, guest-to-guest `VEIL-ID-FP-v1`).
- [[Decentralized Tor Forum & Sibling Product Exploration]] — Draft post-`v1.0.0` exploration of a separate Tor Forum/BBS sibling product (Ed25519 authorship, open-client trust vs. infrastructure monetization, sequencing after Veil `v1.0.0`).
- [[CI-CD & Release Pipeline]] — GitHub Actions CI/release workflows, offline PGP signing, and `Veil_Website` `--stub` handoff runbook.

### `Active Development/`
- [[AGY - Active Development Memory]] — Reverse-chronological log of Go, TUI, crypto, Tor, and build work (including Jul–Sep 2026 backfill).

#### `Active Development/Releases/`
- [[v1.0.0-alpha]] — Initial alpha release changelog link.
- [[v1.0.0-alpha.2]] — Persistent encrypted `identity.key` & `--burner-mode` release notes.
- [[v1.0.0-alpha.3]] — Contacts menu, `/help`, and `--auto-accept` release notes.
- [[v1.0.0-alpha.4]] — Phase 4 hardening release notes (`vault.key`, SAS/TOFU, HKDF + padding, `/panic` + clipboard/`Win+V`, Canary Mode, `-v`, CI/CD).
- [[v1.0.0-alpha.5]] — TUI overhaul, Split `-v` Diagnostics Drawer, centered cards, Session Options, `/clear`, `/nuke`, guided Feedback wizard, 1:1 `"Host is busy"` gate, GPLv3 legal/support viewers, and modular `cmd/veil/` + `internal/` Go layout (`#26`–`#38`).
- [[v1.0.0-alpha.6]] — Ephemeral Group Rooms & Lobby Architecture (`#40`), AEAD `SessionHello`/`SessionDecision`, passphrase-locked `F10` Privacy Curtain (`5m` auto-lock + 3-try silent `/panic`), passive Windows capture-software notice (`internal/screen`), framed purple `/send` cards, live-resize chat & system boxes, Main Menu emojis/fallback, `/exit`, `/bell`, and inline `/` completion (`#41`).

### `AGY Governance & Engineering Log/`
- [[AGY - Instructions]] — Active Rules 1–12, note template, and dual-log routing specification.
- [[AGY - Memory]] — Reverse-chronological log of vault, governance, and documentation work.

---

*"Privacy is not about having something to hide. It's about having something to protect."*
