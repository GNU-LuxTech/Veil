---
tags:
  - README
created: 2026-07-08
author: Mattia Vacca
---
Back to [[Project Summary]]. Related: [[Cryptography & Identity Architecture]], [[SAS Verification & TOFU Key Pinning]], [[Tor Integration & Verbose Diagnostics]], [[TUI Architecture & Engineering Decisions]], [[AGY - Instructions]].

> [!info] Vault Companion Note
> This note is the Obsidian vault companion to the repository root [README.md](../../README.md). Keep both synchronized on substantive architectural, CLI, cryptographic, or structural changes (see [[AGY - Instructions]] Rule 5).

# Veil

```
  ██╗   ██╗███████╗██╗██╗
  ██║   ██║██╔════╝██║██║
  ██║   ██║█████╗  ██║██║
  ╚██╗ ██╔╝██╔══╝  ██║██║
   ╚████╔╝ ███████╗██║███████╗
    ╚═══╝  ╚══════╝╚═╝╚══════╝

  ephemeral. encrypted. untraced.
```

[![License: GPLv3](https://img.shields.io/badge/License-GPLv3-blue.svg)](LICENSE.md)
![Go](https://img.shields.io/badge/Go-1.26.5-00ADD8?logo=go&logoColor=white)
![Platform](https://img.shields.io/badge/Platform-Windows-0078D6?logo=windows&logoColor=white)
![Status](https://img.shields.io/badge/Status-Experimental-orange.svg)

**Veil is a peer-to-peer, terminal-native messaging app with no accounts, no servers, and no message history.** Direct 1:1 sessions and ephemeral RAM-only group rooms (`2–8` participants) over Tor `.onion` addresses — and when a session ends, there's nothing left behind to find.

> ⚠️ **Experimental, unaudited, personal project.** Veil is built on well-regarded cryptographic primitives, but the implementation hasn't been independently reviewed. Read [Security Model](#security-model) before relying on it for anything that matters.

## Table of Contents

- [Why Veil](#why-veil)
- [Features](#features)
- [How It Works](#how-it-works)
- [Getting Started](#getting-started)
- [Usage](#usage)
- [What Gets Stored Where](#what-gets-stored-where)
- [Security Model](#security-model)
- [Tech Stack](#tech-stack)
- [Project Status & Roadmap](#project-status--roadmap)
- [Known Issues](#known-issues)
- [Contributing](#contributing)
- [License](#license)
- [Acknowledgments](#acknowledgments)

---

## Why Veil

Most messaging apps ask you to hand over a phone number, trust a company's servers with your history, and hope that infrastructure never gets subpoenaed, breached, or quietly modified. Veil is built around a different bet: **if there's no account and no server, there's nothing to hand over.**

Your identity is a keypair, not a phone number. Your address is a Tor `.onion` service, not a row in someone's database. Conversations happen live, directly between two peers, and exist only in memory — when the session ends, so does the record of it.

It's built for the terminal on purpose: no read receipts, no reactions, no algorithmic anything. Just two consenting peers and a slice of Tor's network in between.

In practice, a session looks something like this:

```text
INCOMING CONNECTION FROM: xergprunqc76vmfnbas7szjteqmyeg7mpkdqwi6rjg36ryrmn57a.onion

Accept? [y/n]: y

E2EE session established with PEER. Type /add <name> to save this contact.
PEER: hey, it's me
YOU: /sas
[NATO Code: TANGO - 7 - OSCAR - BRAVO | Fingerprint: 4A8F-9C12-1D3E-5F60]
YOU: (reads code aloud on a call, matches)
YOU: /add sam
✓ Verified contact saved: "sam" → xergprunqc76vmfnbas7szjteqmyeg7mpkdqwi6rjg36ryrmn57a.onion
```

---

## Features

- 🔑 **Keypair identity, not a phone number.** Your Ed25519 keypair *is* your account. Your public key deterministically becomes your Tor v3 `.onion` address — nothing to register, no central directory that knows who you are.
- 🧅 **No server, ever.** Veil routes exclusively over Tor onion services. No relay, no metadata broker, no company in the middle — and no NAT/CGNAT/port-forwarding headaches, since Tor handles all of that for you.
- 🔒 **Real end-to-end encryption on top of Tor.** Every session negotiates a fresh X25519 shared secret (authenticated by your long-term Ed25519 identity) and encrypts every message with XChaCha20-Poly1305. Tor hides *who's* talking; Veil's own layer makes sure only the two of you can read *what's* said.
- 🗣️ **Manual identity verification (SAS).** `/sas` gives both sides a matching 4-word NATO phonetic code and hex fingerprint — the same idea as Signal's safety numbers. Read it aloud on another channel; if it matches, you have a mathematical guarantee there's no one in the middle.
- 📌 **Trust-on-first-use key pinning.** Once you verify or save a contact, Veil pins their actual Ed25519 key, not just their address. Reconnect later and the key doesn't match what's pinned, and you get a hard security warning before you can proceed.
- 👋 **You have to answer the door.** Veil is session-based, not store-and-forward. An incoming connection shows you exactly who's calling — by address, or by nickname if you've saved them — and waits for `y` or `n`. Nothing is exchanged until you accept (or `--auto-accept` does it for known contacts only).
- 🏛️ **Ephemeral Group Rooms & Lobbies (`2–8` peers).** Host an invite-only, RAM-only lobby directly on your own `.onion` (`Host a Room (Lobby)` or `--room`) with optional AEAD knock passcodes, Host moderation (`/who`, `/admit`, `/deny`, `/kick`, `/lock`, `/unlock`), per-message Ed25519 author signatures (`VEIL-ROOM-MSG-v1`) so nobody—not even a compromised Host—can forge or replay messages, and guest-to-guest `/sas <peer>` + `/add <peer> <nick>` TOFU verification. When the Host leaves or triggers `/panic`/`/nuke`, the room evaporates immediately.
- 📁 **In-session file transfer.** `/send <path>` streams a file to your connected peer over the same encrypted channel, with a live progress bar, speed, and ETA.
- 🕵️ **Nothing survives the session.** Chat messages live in RAM for the duration of the chat and are never written to disk. Close the session, and the conversation is gone — nothing to seize, nothing to leak.
- 🗝️ **Your identity persists, protected by a passphrase.** Your private key survives across launches (so people can actually reach you twice), encrypted at rest with Argon2id + XChaCha20-Poly1305 behind a master passphrase you choose on first run.
- 🔥 **Or skip persistence entirely.** `--burner-mode` spins up a random, one-time identity that lives only in memory — no passphrase prompt, nothing touches disk.
- 📇 **Optional local contacts.** `/add <nickname>` and `/remove <nickname>` save people you trust to a local address book, so you don't have to memorize or re-paste 56-character onion addresses.
- 🛡️ **Built-in MITM detection.** Your `.onion` address is cryptographically derived from your identity key, and Veil verifies that binding automatically on every connection — before SAS or pinning even come into play.
- 🖥️ **A real terminal UI, not a wall of text.** A Bubble Tea–powered interface with a scrollable chat viewport, dedicated input box, and animated loading states — plus a hybrid CLI/TUI design: launch with no arguments for an interactive menu, or pass flags for one-shot, script-friendly usage.
- 📦 **One self-contained binary.** Tor itself is embedded directly into the compiled executable. No separate Tor install, no PATH configuration — download one file and run it.

---

## How It Works

### Identity

There's no sign-up. On first run, Veil generates an Ed25519 keypair and asks you to set a master passphrase. Your public key is deterministically converted into a Tor v3 `.onion` address — that address *is* your account, and it stays the same as long as you keep the same identity.

Your vault root key is encrypted at rest (see [Security Model](#security-model)) in `~/.veil/vault.key`, deriving independent subkeys for `~/.veil/identity.key` and `~/.veil/contacts.json`. Every future launch asks for your passphrase, unlocks the vault into memory, and puts you back online under the same address.

### Discovery & Connection

Veil doesn't use a DHT, a directory server, or IP broadcasting to help peers find each other — it doesn't need to. A Tor `.onion` address *is* the routing information. To reach someone, you just need the address they've shared with you out of band (or a saved nickname):

```powershell
.\veil.exe --connect <their-address>.onion
```

Tor handles the rest — routing, hole-punching, and hiding both parties' real IP addresses. Nothing to configure, no ports to forward, and CGNAT is a non-issue.

### The Handshake

The moment a connection reaches a listening peer, both sides perform an application-layer handshake before any chat happens:

```mermaid
sequenceDiagram
    participant A as Dialer (--connect)
    participant Tor as Tor Network
    participant B as Listener (--listen)

    Note over B: Onion service is live, waiting
    A->>Tor: Dial B's .onion address
    Tor-->>B: Route the connection
    A->>B: ephemeral X25519 pubkey + Ed25519 identity + signature
    B->>A: ephemeral X25519 pubkey + Ed25519 identity + signature
    Note over A,B: Each side verifies the signature,<br/>derives directional keys via ECDH → HKDF-SHA256,<br/>and confirms the peer's .onion address from their Ed25519 key
    B->>A: AEAD SessionHello (1:1 or Room, max_peers, knock_required)
    Note over B: 1:1: "Accept? (y/n)" · Room: verify optional knock passcode & /admit
    B-->>A: AEAD SessionDecision (accepted / reason)
    alt accepted
        Note over A,B: Padded XChaCha20-Poly1305 session begins.<br/>Messages live in RAM only.
    else rejected
        Note over A: Connection closed
    end
```

If the address that answers doesn't cryptographically match the address you dialed, Veil aborts the connection and flags it as a possible MITM rather than silently connecting you to the wrong peer.

### Identity Verification & Trust

Address matching happens automatically on every connection — but Veil also gives you a stronger, optional tier of trust:

- **SAS (Short Authentication String):** run `/sas` (or `/verify`) mid-session and both sides independently compute the same 4-word NATO phonetic code and hex fingerprint, derived from both parties' Ed25519 keys plus the session's shared secret. Read it aloud on a call, compare it in person, or send it through a channel you already trust — if it matches on both ends, there is no one in the middle, full stop.
- **Trust-on-first-use pinning:** confirming a SAS check (or simply saving a contact) pins that peer's actual public key locally, not just their address. If you ever reconnect to that nickname and the key that answers doesn't match what's pinned, Veil stops you with a explicit warning before you can enter the chat — that's either a sign they reinstalled Veil and lost their old identity, or someone else answering at that address.

### Encryption

Tor already encrypts traffic in transit, but Veil adds its own layer on top so that *only the two endpoints* — not any relay along the Tor circuit — can read a message:

- **Key agreement:** a fresh X25519 keypair is generated for every session and discarded when it ends. The resulting shared secret is unique per session, so compromising one conversation's key doesn't expose past or future ones.
- **Authentication:** each side signs its ephemeral key with its long-term Ed25519 identity, so you know you're actually talking to the person whose address you dialed — not just whoever happened to answer.
- **Message encryption:** every message (and every file chunk — file transfer reuses the same encrypted frame format) is sealed individually with XChaCha20-Poly1305 using a fresh random 24-byte nonce, framed with a length prefix. If a message is tampered with in transit, the authentication tag fails to verify and Veil flags it instead of displaying corrupted plaintext.

### Session Model

Veil is deliberately **synchronous-only**. There's no store-and-forward, no offline mailbox, no message queue sitting on a server somewhere. If the person you're trying to reach isn't running Veil and listening right now, you simply can't connect — the same way you can't have a phone call with someone who hasn't picked up.

That's a design choice, not a missing feature: it means there is never a server, cache, or intermediary holding your messages while you're offline. The trade-off is that both people have to be online at the same time.

---

## Getting Started

### Requirements

- **Windows** — the only supported platform right now (cross-platform builds are [on the roadmap](#project-status--roadmap))
- **Go 1.26.5** — the version this project currently builds with
- **A `tor.exe` binary** at `internal/tor/tor.exe` at build time, for `go:embed` to bundle into the final executable. This repo already tracks one; if it's ever missing, grab it from the [Tor Project's Expert Bundle](https://www.torproject.org/download/tor/) or a Tor Browser install.

### Build from source

```bash
git clone https://github.com/GNU-LuxTech/Veil.git
cd Veil
go build -o veil.exe ./cmd/veil
```

`go:embed` bakes `tor.exe` directly into the resulting binary at compile time, so the output is a single, fully self-contained, portable executable. Hand `veil.exe` to someone else and it just runs — no Go, no Tor, no setup on their end.

---

## Usage

### Launch modes

Run it with no arguments for the splash screen and interactive menu:

```powershell
.\veil.exe
```

Use the arrow keys to choose **Host a Chat (Listen)**, **Host a Room (Lobby)**, or **Join a Chat (Connect)**.

Or skip straight past the menu with flags — handy for muscle memory or scripting:

```powershell
.\veil.exe --listen                       # host a 1:1 chat
.\veil.exe --room                         # host an Ephemeral Group Room (2-8 peers)
.\veil.exe --room --max-peers 4           # host a room capped at 4 participants
.\veil.exe --connect <address>.onion      # join a 1:1 chat or group room
.\veil.exe --burner-mode                  # one-time identity, nothing saved to disk
.\veil.exe --auto-accept --listen         # auto-accept connections & files from saved contacts
.\veil.exe --auto-lock 5m                 # override idle auto-lock timeout (default 5m, 'off' to disable)
.\veil.exe --change-passphrase            # rotate master passphrase on vault.key (or use Main Menu)
.\veil.exe --canary-verify                # verify veil.exe & tor.exe against canary.sha256
.\veil.exe --canary-update                # re-pin canary.sha256 after verifying an upgrade
.\veil.exe --quiet                        # skip the splash screen
.\veil.exe -v --listen                    # open split diagnostics drawer on launch (RAM-only; Ctrl+L hides/shows)
.\veil.exe --license                      # show GNU GPLv3 license, redistribution terms & contact info
.\veil.exe --warranty                     # show GPLv3 disclaimer of warranty & limitation of liability
.\veil.exe --feedback                     # show bug report, feature idea & security disclosure channels
.\veil.exe --support                      # show voluntary support & donation channels (Sponsors, XMR, BTC, Lightning)
.\veil.exe --help                         # full flag & command reference
```

`--burner-mode` and `--auto-accept` can be combined with `--listen`, `--room`, or `--connect`.

### First run

The first time you launch Veil (outside of `--burner-mode`), it asks you to create a master passphrase. This generates your Ed25519 identity and encrypts it to disk — see [What Gets Stored Where](#what-gets-stored-where). Every launch after that asks you to unlock it with the same passphrase.

### Hosting a chat

1. `.\veil.exe --listen` (or select **Host a Chat** from the menu)
2. Veil boots an embedded Tor daemon (30–60 seconds on first launch) and prints your `.onion` address
3. Press `c` to copy your `.onion` address safely (on Windows, tagged to stay out of `Win+V` Clipboard History and Cloud Clipboard), then share it out of band
4. When they connect, you'll see `INCOMING CONNECTION FROM: <address or nickname>` — press `y` to accept, `n` to reject (unless `--auto-accept` and they're already a saved contact)

### Joining a chat or group room

1. `.\veil.exe --connect <address>.onion` (or select **Join a Chat** and paste, or pick a saved contact)
2. If you have saved contacts, `Tab` toggles focus between the contacts list and the address input box
3. Veil automatically detects whether the host is running a **1:1 session** or a **Group Room** via AEAD `SessionHello`. If the room requires a knock passcode, Veil prompts you inside a masked card before waiting for the Host to `/admit` you.

### Hosting an Ephemeral Group Room (Lobby)

1. Select **Host a Room (Lobby)** from the Main Menu (to configure `Max Participants` `2–8`, flags, and an optional masked knock passcode) or run `.\veil.exe --room --max-peers 6`
2. Once Tor boots, the room opens live right away — run `/copy` to share your `.onion` address safely
3. Guests dial your `.onion` with normal **Join a Chat** / `--connect`; admit or reject incoming requests with `/admit <peer|all>` or `/deny <peer>`, inspect members with `/who`, remove participants with `/kick <peer>`, or freeze entry with `/lock` / `/unlock`
4. Close the session (or press `F12` `/panic`) and the entire room evaporates from RAM immediately

### Verifying a peer's identity (SAS)

Address matching catches a mismatched `.onion` address automatically, but for a stronger, human-confirmed guarantee:

1. Mid-chat, run `/sas` or `/verify`
2. A modal shows a 4-word NATO code and hex fingerprint — the same one your peer sees on their end
3. Read it to them over a call, in person, or through a channel you already trust
4. If it matches, confirm with `Enter`/`Y` — Veil pins their key, and any future connection from that nickname with a different key will trigger a warning

### In a chat

| Command | Effect |
| --- | --- |
| *(type and hit Enter)* | Send an encrypted message |
| `/help` | Show the in-session command list |
| `/clear [diag \| all]` | Clear the chat box locally (`diag` clears the `-v` diagnostics drawer, `all` clears both; sends no peer notification) |
| `/license` | Display the GNU GPLv3 copyright, redistribution, contact, and NO WARRANTY notice locally |
| `/feedback` | Display bug report, feature idea & private security disclosure channels locally (use Main Menu → **Feedback** for the guided builder) |
| `/support` | Display voluntary support & donation channels (GitHub Sponsors, XMR, BTC, Lightning) locally |
| `/sas [peer]`, `/verify [peer]` | Show the NATO SAS code & fingerprint (`VEIL-SAS-v1` for 1:1 / Room Host; `VEIL-ID-FP-v1` identity fingerprint for fellow room guests) |
| `/who` | *(Group Rooms)* List active room members, short fingerprints, TOFU status & pending lobby requests |
| `/admit <peer \| all>` | *(Group Room Host)* Admit a waiting guest (by nickname or `.onion` prefix) or all pending guests |
| `/deny <peer>` | *(Group Room Host)* Reject a waiting guest from your room lobby |
| `/kick <peer>` | *(Group Room Host)* Remove an active participant and broadcast a Host-signed roster update |
| `/lock`, `/unlock` | *(Group Room Host)* Lock or unlock your room against new callers (`VEIL-FULL-v1`) |
| `/verbose on \| off` | Turn live verbose diagnostics on or off (`Ctrl+L` strictly hides/shows the drawer container while active; `Tab` focuses drawer to scroll) |
| `/circuit [all]` | Print a compact read-only snapshot of your active Tor session circuit hops (`all` lists every built Tor circuit) without changing verbose state |
| `/copy` | Copy your `.onion` address (or active room `.onion`) safely (excluded from Windows `Win+V` & Cloud Clipboard) |
| `/copy peer` | Copy the active 1:1 peer's `.onion` address safely (excluded from Windows `Win+V` & Cloud Clipboard) |
| `/add <nickname>` / `/add <peer> <nick>` | Save the current 1:1 peer (or targeted room member) to your encrypted local contacts |
| `/remove <nickname>` | Delete a saved contact by nickname |
| `/send <path>` | Send a file to the connected 1:1 peer *(in group rooms, text-only for now)* |
| `/accept` | Accept an incoming file offer |
| `/reject` | Reject an incoming file offer |
| `/autolock <dur \| off>` | Configure idle auto-lock (`default 5m`, minimum `30s`, `off` disables) for the `F10` Privacy Curtain |
| `/bell [on \| off]` | Toggle the taskbar-only ASCII terminal bell (`\a`, zero OS notification leaks; ON by default) |
| `/exit` | Close the active 1:1 chat or group room, shut down session Tor, scrub chat RAM, and return to the Main Menu (`Esc` also cancels back to the Main Menu while waiting/connecting) |
| `→` *(while typing `/...`)* | Inline slash-command completion (top border of the Input Box previews matching commands and argument syntax) |
| `F10` | **Privacy Curtain** — lock active session/room behind master passphrase verification without disconnecting Tor (`3` wrong attempts trigger silent `/panic`; `F10` instant toggle in `--burner-mode`; `F12` panic still works) |
| `/panic` (`F12`) | Silent emergency RAM wipe (best-effort), clear clipboard & unpinned `Win+V` history (Windows), kill Tor, clear scrollback & exit immediately (preserves encrypted `~/.veil/`) |
| `/nuke` | Immediate nuclear self-destruct (no confirmation): wipes RAM/clipboard & kills Tor, shreds vault/contacts/canary/Tor logs & deletes `~/.veil/` concurrently with the binary-matrix skull animation & live destruction status feed, auto-clears scrollback & closes the terminal (keep `veil.exe` outside `~/.veil/` so the folder itself can be removed on Windows) |
| `Tab` / `Shift+Tab` | Cycle focus across framed boxes (`Input → Chat → Diagnostics`; `Esc` returns to `Input`, `Up`/`Down`/`PgUp`/`PgDn`/`End` scroll focused box) |
| `Esc` / `Ctrl+C` | Return to `Input` when a scroll pane is focused; `Ctrl+C` cleanly closes the session and shuts down Tor |

Once you've saved someone with `/add` (or verified them with `/sas`), their nickname shows up automatically the next time they connect — no need to add them again.

---

## What Gets Stored Where

Everything Veil writes to disk lives under `~/.veil/`, aside from files you explicitly receive:

| Path | What it holds | Protected by |
| --- | --- | --- |
| `~/.veil/vault.key` | Random 32-byte root vault key (88 bytes) | Argon2id + XChaCha20-Poly1305, behind your master passphrase — never written in `--burner-mode` |
| `~/.veil/identity.key` | Your Ed25519 private key (104 bytes) | XChaCha20-Poly1305 (24B nonce) under `HKDF-SHA256(rootKey, "VEIL-IDENTITY-v1")` — delete to rotate `.onion` without losing contacts |
| `~/.veil/contacts.json` | Nickname → `.onion` address map, plus pinned public keys and verification status for contacts you've confirmed via SAS | XChaCha20-Poly1305 (24B nonce) under `HKDF-SHA256(rootKey, "VEIL-CONTACTS-v1")` — encrypted at rest, mode `0600` |
| `~/.veil/canary.sha256` | Local TOFU SHA-256 pins for `veil.exe` and embedded `tor.exe` | OS file permissions (`0600`) — halts loudly on mismatch until `--canary-update` |
| `~/.veil/tor-listen/` | Tor daemon data, logs, and the self-extracted `tor.exe` (host role) | OS file permissions |
| `~/.veil/tor-connect/` | Same, for the joining role | OS file permissions |
| `~/Downloads/<filename>` | Files you accept via `/send` | OS file permissions — written the moment you `/accept` a transfer |
| *(nothing)* | Chat messages | **Never written to disk** — they exist only in memory for the life of the session |

---

## Security Model

Veil is built on standard, well-regarded primitives — Ed25519, X25519 (ECDH), XChaCha20-Poly1305 (AEAD), Argon2id (KDF), and Tor v3 onion services for transport. It has **not** gone through an independent security audit. Treat it as an actively-developed personal project, not a hardened tool to bet your safety or liberty on.

**What Veil is designed to protect against:**

- **Message content exposure** — every message is end-to-end encrypted with a per-session key that isn't recoverable from your long-term identity key alone.
- **Metadata to a central party** — there is no server, so there's no company, database, or single point of failure to compel, breach, or subpoena.
- **IP address disclosure** — Tor onion services mean neither peer ever learns the other's real IP address.
- **Impersonation / MITM** — your `.onion` address is cryptographically bound to your Ed25519 key, and Veil verifies that binding automatically on every connection. For a stronger, human-confirmed guarantee, `/sas` gives you a NATO-phonetic Short Authentication String — the same concept as Signal's safety numbers — and once confirmed, that identity is pinned: any future mismatch triggers a hard warning before you can continue.
- **Data seizure after the fact** — chat messages are never written to disk, so there's nothing on your device to recover once a session ends.

**What it does *not* (yet) protect against:**

- **Group Room Host visibility & moderation (Star Hub topology).** In Ephemeral Group Rooms, the Host acts as an active Star Hub rather than a blind server: every message is signed by its author's Ed25519 key (`VEIL-ROOM-MSG-v1`) with monotonic `(joinEpoch, seq)` anti-replay checks so **even a compromised Host cannot forge or replay messages**, and roster updates are Host-signed (`VEIL-ROOM-ROSTER-v1`). However, the Host sees room plaintext (as a participant), sees every member's `.onion` identity, controls admission/delivery (can withhold messages or kick peers), and terminates the room on exit. Only join rooms hosted by someone you trust to moderate the lobby.
- **Traffic analysis resistance (improved, not absolute).** Veil pads chat/control frames to `512`-byte buckets, file chunks to fixed `32 KiB` frames, and injects randomized-jitter dummy cover frames (`3s`–`12s`). This obscures message sizes and casual burst timing, but does **not** guarantee full constant-rate anonymity against a global passive adversary watching both endpoints.
- **Windows Clipboard History & Cloud Clipboard.** `/panic` empties the active clipboard and calls WinRT `Clipboard.ClearHistory()`, and in-app copy (`c` / `/copy` / `/copy peer`) sets Windows privacy flags (`CanIncludeInClipboardHistory=0`, `CanUploadToCloudClipboard=0`, `ExcludeClipboardContentFromMonitorProcessing`). However, **pinned** `Win+V` entries are preserved by Windows, anything already synced to Cloud Clipboard before `/panic` cannot be recalled, and highlighting text manually inside Windows Terminal (`Ctrl+C`) bypasses Veil's privacy flags. Disabling Windows Clipboard History and Cloud Clipboard is recommended for sensitive sessions.
- **Endpoint compromise & screen capture.** If your device is compromised while a session is active, your messages are readable in memory, same as any application. On Windows, Veil runs a read-only process check on session entry to warn if known screen-capture, overlay, or remote-desktop apps (such as OBS, Discord, Xbox Game Bar, NVIDIA Overlay, ShareX, AnyDesk, etc.) are running, and offers `F10` **Privacy Curtain** to hide the screen quickly — however, OS-level capture blocking (`WDA_EXCLUDEFROMCAPTURE`) requires a Veil-owned native GUI window (planned for a future GUI build) and cannot stop renamed spyware, hardware capture cards, or physical cameras.
- **A weak or reused master passphrase.** Argon2id makes offline brute-forcing expensive, but it can't save a passphrase that's guessable to begin with.
- **Formal verification.** The handshake and protocol have been designed and reviewed by the author, not audited by a third party.

If your threat model involves a well-resourced, state-level adversary, treat Veil as one layer of caution among several — not a complete answer on its own.

---

## Tech Stack

| Layer | Technology |
| --- | --- |
| Language | Go 1.26.5 |
| Identity | Ed25519 keypairs |
| Transport | Tor v3 Onion Services, via [`cretz/bine`](https://github.com/cretz/bine) |
| Session handshake | X25519 (ECDH) + Ed25519 signatures |
| Message & file-transfer encryption | XChaCha20-Poly1305 (AEAD), framed per-message |
| Identity-at-rest encryption | Argon2id (KDF) + XChaCha20-Poly1305 (AEAD) |
| Manual identity verification | NATO-phonetic SAS + hex fingerprint (SHA-256, domain-separated) |
| Terminal UI | [Bubble Tea](https://github.com/charmbracelet/bubbletea), [Bubbles](https://github.com/charmbracelet/bubbles), [Lipgloss](https://github.com/charmbracelet/lipgloss) |
| Distribution | Go `embed` (Tor baked directly into the compiled binary) |

---

## Project Status & Roadmap

Veil is a work in progress, built as a hands-on way to learn Go alongside the project itself.

**Done:**

- [x] Ed25519 identity with deterministic `.onion` address derivation
- [x] Embedded Tor daemon — onion service hosting and dialing
- [x] X25519 handshake with Ed25519-signed authentication and automatic MITM detection
- [x] XChaCha20-Poly1305 end-to-end message encryption
- [x] Accept/reject prompt for incoming connections
- [x] Full Bubble Tea terminal UI with hybrid CLI/TUI (flags fast-track past the menu), splash screen
- [x] Persistent identity, encrypted at rest with Argon2id + XChaCha20-Poly1305
- [x] `--burner-mode` for one-time, disk-free identities
- [x] Local contact/nickname system (`/add`, `/remove`)
- [x] Single self-contained binary via `go:embed`
- [x] In-session file transfer (`/send`, `/accept`, `/reject`) with progress, speed, and ETA
- [x] `--auto-accept` whitelist for saved contacts (connections and file transfers)
- [x] Styled custom `--help` output
- [x] SAS (Short Authentication String) manual identity verification (`/sas`, `/verify`)
- [x] Trust-on-first-use key pinning with mismatch warning
- [x] `-v` Split Diagnostics Drawer (`/verbose on \| off` explicit live control, `/circuit` read-only Tor hop snapshot, `Ctrl+L` container hide/show, `Tab` focus & scrolling, RAM-only 500-line ring buffer wiped on `/panic`, sanitized TX/RX frame metadata & cover-traffic counters, Tor circuit hops via `bine` control port; mirrors to stderr only when non-TTY/redirected)
- [x] KEK-DEK envelope vault (`vault.key`) with HKDF-SHA256 subkeys encrypting both `identity.key` and `contacts.json` at rest
- [x] `--change-passphrase` CLI flag and Main Menu flow (re-wraps `vault.key` atomically without rewriting identity or contacts)
- [x] Automated Go unit tests and GitHub Actions CI/CD + Draft Release pipeline (`SHA256SUMS`)
- [x] Directional transcript-bound HKDF-SHA256 session keys (`VEIL-SESSION-C2S-v2` / `VEIL-SESSION-S2C-v2`)
- [x] Traffic padding (`512B` buckets for chat/control, fixed `32 KiB` file chunks) with randomized-jitter dummy cover frames (`MsgTypeDummy`)
- [x] `/panic` silent emergency RAM wipe (`F12` global hotkey, Windows clipboard + unpinned `Win+V` history wipe; best-effort under Go GC) and `/nuke` immediate `~/.veil/` + Tor artifact shredding with concurrent binary-matrix skull animation, live destruction feed, scrollback wipe & best-effort terminal close
- [x] Safe in-app `.onion` copy (`c` on host wait screen, `/copy`, `/copy peer` with Windows anti-history & anti-cloud clipboard flags)
- [x] Canary mode (`~/.veil/canary.sha256` TOFU pinning, `--canary-verify`, `--canary-update`, and extracted `tor.exe` SHA-256 verification)

**Active Refinements (Evolving):**

- [x] Split `-v` diagnostics drawer (in-TUI Bubble Tea log sink, `/verbose on | off`, `/circuit [all]`, `Ctrl+L` hide/show; apparent IP omitted)
- [x] Framed 3-box TUI session layout with 3-pane `Tab` focus cycle (`Input → Chat → Diagnostics`), pulsing standby splash, centered pre-session cards & Host/Join Session Options (`[Ctrl+B]` burner shortcut)
- [x] Immediate `/nuke` self-destruct (concurrent `~/.veil/` shredding with binary-matrix skull & live feed), local `/clear [diag | all]`, 1:1 `"Host is busy"` gate, GPLv3 legal/feedback/support viewers & modular `cmd/veil/` + `internal/` Go workspace
- [x] Ephemeral Group Rooms & Lobby (`2–8` peer Star Hub + Ed25519 author signatures, Host-signed rosters, optional AEAD knock passcode, guest-to-guest `/sas` & `/add`, `/who`, `/admit`, `/deny`, `/kick`, `/lock`, `/unlock`, Main Menu `Host a Room (Lobby)` & `--room` / `--max-peers` flags)
- [ ] Ongoing manual-testing UX/TUI polish & pre-`v1.0.0` refinements

**Horizon — Road to `v1.0.0` (Unscheduled, Subject to Change):**

- [ ] Independent third-party security audit
- [ ] Cross-platform builds — Linux, macOS, Android (Termux)
- [ ] `v1.0.0` public release & backwards-compatibility lock

*Phases 1–4 are complete as of `v1.0.0-Alpha.4`. Upcoming refinements and pre-1.0 gates are intentionally unnumbered and subject to change as Veil evolves.*

---

## Known Issues

- **Pre-`v1.0.0` format changes:** No backwards compatibility is guaranteed until `v1.0.0`. Upgrading from pre-envelope alpha builds (`v1.0.0-Alpha.3` or earlier) requires removing legacy standalone `identity.key` / plaintext `contacts.json` from `~/.veil/` before initializing `vault.key`.

---

## Contributing

Veil is young, and the areas that would benefit most from outside eyes are exactly the ones that matter most in a privacy tool: the handshake logic, the SAS/key-pinning implementation, and the identity-at-rest encryption. Bug reports, feature suggestions, and pull requests are welcome. If you find a security-relevant issue, please open an issue, or reach out to the maintainer directly first if it's sensitive enough to warrant private disclosure.

This is a solo project, so response times may vary — but every contribution gets read.

---

## Support Veil

Veil is free and open-source forever (GNU GPLv3) — no paywalls, no tracking, no tiers. If Veil is useful to you, voluntary donations help fund independent development, cross-platform builds, and a future third-party security audit:

- **GitHub Sponsors (0% fee on personal sponsorships):** https://github.com/sponsors/GNU-LuxTech
- **Monero (`XMR` — private by default):** `88dQfvKnyNBi8UdirPursdFAdT4FaK37bd3WF22yqms7dFcQLniYwGD5RBiuaFgjox9WwcG2yYBHWiKrTa1BGUWgVPh9MTW`
- **Bitcoin (`BTC` — Native SegWit):** `bc1qy05n8mhz4g6pfwxjslthuxf273a63mkdnl2qk6`
- **Bitcoin Lightning:** `gnuluxtech@cake.cash`

*(Also reachable inside the app via **Main Menu → Support Veil**, `/support`, or `veil --support`.)*

---

## License

Veil's source code is licensed under the **GNU General Public License v3.0 (or later)** (`SPDX-License-Identifier: GPL-3.0-or-later`). See [[LICENSE]] for the full text, or run `veil --license` / `veil --warranty`.

In short: you're free to use, study, modify, and redistribute Veil, including commercially — but if you distribute a modified version, it has to stay open under the same license. For a privacy tool, that's not a legal footnote: **anyone can audit exactly what Veil does**, and no one can quietly fork it into a closed-source, unverifiable product.

The **Veil name and logo** are governed separately by a [[TRADEMARK|Trademark Policy]]: fork and modify the code freely under the GPL, but a redistributed, modified version needs its own name and a clear "unofficial fork" label — it can't be marketed as, or confused with, official Veil.

**Contact:** `contact@gnuluxtech.com`

---

## Acknowledgments

- The [Tor Project](https://www.torproject.org/), for the network and onion service protocol this app is built on
- [`cretz/bine`](https://github.com/cretz/bine), the Go Tor controller that makes embedding and driving Tor from Go possible
- [Charm](https://charm.sh/)'s Bubble Tea ecosystem, for making a terminal UI this pleasant to build
- Signal, Briar, Cwtch, and Session — prior art in P2P and metadata-resistant messaging that shaped how Veil approaches identity and threat modeling

[[Project Summary]]
