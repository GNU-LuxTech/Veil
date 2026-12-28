---
authors: [Mattia]
date: 2026-12-28
time: "01:52"
tags: [veil, spec, architecture, lobby, group-chat, tor, crypto]
status: active
---

Back to [[Project Summary]]. Related: [[Cryptography & Identity Architecture]], [[SAS Verification & TOFU Key Pinning]], [[Tor Integration & Verbose Diagnostics]], [[TUI Architecture & Engineering Decisions]], [[v1.0.0-alpha.5]].

# Ephemeral Group Rooms & Lobby Architecture (`v1.0.0-Alpha.6`, `#40`)

> [!info] Implementation Status
> Promoted from draft to **active** on `2026-12-28` (`GNU-LuxTech/Veil#40`). Implemented across `internal/crypto`, `internal/protocol`, `internal/room`, `cmd/veil`, and `internal/tui` with full unit & integration test coverage.

---

## 1. Product Vision — Ephemeral Tor War Rooms

An invite-only, **RAM-only drop-in lobby (`2–8` participants)** hosted directly on one user's machine over a Tor v3 Onion Service:

- **Zero external servers:** The Host's RAM *is* the room. When the Host closes the session or triggers `/panic` (`F12`) / `/nuke`, the entire lobby evaporates immediately and all connected guests disconnect cleanly.
- **Burner-mode compatible:** Launching a room with `--burner-mode` (or per-session `Burner` in `StateSessionOptions`) spins up a single-use throwaway `.onion` room address that dies forever on exit.
- **Low-friction guest join:** Guests only need the Host's `.onion` address (plus the optional knock passcode if enabled) and a single outbound Tor dial — **guests never need to host their own `.onion` service**.

---

## 2. Topology Comparison & Chosen Architecture

| Topology | Tor Circuits (`N` peers) | Anti-Spoofing | Host Leaves | Verdict |
| :--- | :--- | :--- | :--- | :--- |
| **1. Star Hub + Ed25519 Author Signatures** *(Implemented)* | `N - 1` (1 dial per guest) | **Yes** — every message signed by author's Ed25519 key | Room closes cleanly | **Best fit for Veil:** fast over Tor, minimal auditable state, reuses `SessionConn` padded framing & handshake, zero split-brain. |
| **2. Star Transport + Layered E2EE (Sender Keys / MLS-lite)** | `N - 1` (1 dial per guest) | **Yes** + blind relay option | Room closes | High protocol complexity (rekey races on simultaneous join/leave/kick); deferred unless untrusted non-participant relays are ever desired. |
| **3. Full P2P Mesh** | `N(N-1)/2` (every peer hosts `.onion`) | Direct pairwise | Room survives | **Poor fit over Tor:** 15–30s onion boot per peer, circuit explosion (`6` peers = `15` circuits), and split-brain desync on Tor drops. |

### Why Star Hub + Ed25519 Author Signatures Fits Veil
- Because the Host is an **active participant** in the room (not a third-party cloud server), the Host reads room messages as a member anyway.
- Layering **per-message Ed25519 author signatures** eliminates the main Star-topology spoofing risk: even a compromised Host **cannot forge** a message claiming to be from Alice without Alice's private Ed25519 key, nor replay/reorder past messages.
- Reuses 100% of Veil's transport security on every peer link: Tor v3 `.onion` binding, signed ephemeral X25519 + Ed25519 handshake, directional HKDF-SHA256 `XChaCha20-Poly1305`, `512B` CSPRNG padding, and randomized-jitter `MsgTypeDummy` cover traffic.

---

## 3. Wire Protocol & Cryptographic Design

### 3.1 Fast Pre-Handshake Sentinels & AEAD Capability Negotiation
- **Pre-handshake busy/full rejection (zero crypto CPU cost):**
  - 1:1 busy hosts write `protocol.BusySentinel` (`"VEIL-BUSY-v1"`) via TCP `CloseWrite` + bounded drain (`ErrHostBusy`).
  - Full or `/lock`ed room hosts write `protocol.FullSentinel` (`"VEIL-FULL-v1"`) via `protocol.WriteRoomFull` (`ErrRoomFull`).
- **AEAD `SessionHello` & `SessionDecision` (`internal/protocol/session.go`):**
  - Immediately after the 128-byte X25519 + Ed25519 handshake (`PerformHandshake`), both 1:1 and Room hosts send an authenticated, padded AEAD **`MsgTypeSessionHello` (`0x10`)** frame (`{mode, max_peers, knock_required}` with `Mode1to1 = 0x01` or `ModeRoom = 0x02`).
  - For `Mode1to1`, the raw 1-byte `0x01`/`0x00` accept signal is replaced by an authenticated AEAD **`MsgTypeSessionDecision` (`0x11`)** frame (`{accepted, reason}`).
  - For `ModeRoom`, the guest branches automatically into the Room join flow (`StateRoomKnock` if `knock_required`, otherwise waiting for Host admission).

### 3.2 Room Wire Frame Types (`internal/protocol/framing.go`)
All room control and chat frames run inside `SessionConn`'s padded `512B`-bucket XChaCha20-Poly1305 AEAD framing:

| `msgType` | Constant | Direction | Payload |
| :---: | :--- | :--- | :--- |
| `0x10` | `MsgTypeSessionHello` | Host → Dialer | Mode (`1:1` vs `Room`), `max_peers`, `knock_required` |
| `0x11` | `MsgTypeSessionDecision` | Host → Dialer | `{accepted, reason}` (used by both 1:1 & Room admission/rejection) |
| `0x12` | `MsgTypeRoomKnock` | Guest → Host | `{token}` — optional knock token (or empty when open lobby) |
| `0x13` | `MsgTypeRoomWelcome` | Host → Guest | `roomID` (32B), `max_peers`, `join_epoch`, and Host-signed initial `RosterUpdate` |
| `0x14` | `MsgTypeRoomChat` | Bidirectional | Author-signed `ChatEnvelope` |
| `0x15` | `MsgTypeRoomRoster` | Host → Guests | Host-signed `RosterUpdate` (`joined` / `left` / `kicked`) |
| `0x16` | `MsgTypeRoomClosed` | Host → Guests | Clean close notice (`{reason}`) on normal Host exit (omitted on silent `/panic`) |

### 3.3 Optional Room Passcode / Knock Token (`internal/room/envelope.go`)
- Opt-in when hosting a room via the masked Host Room Options input (blank = open lobby with manual `/admit`). Never passed via plaintext CLI argv.
- Host pre-hashes the passcode into `knockDigest = SHA-256("VEIL-ROOM-KNOCK-v1" || passcode)` and immediately wipes raw passcode bytes (`crypto.WipeBytes`).
- On join, Guests submit `token = SHA-256("VEIL-ROOM-KNOCK-v1" || passcode)` inside `MsgTypeRoomKnock` (encrypted over the pairwise XChaCha20-Poly1305 link).
- The Host compares digests in constant time (`subtle.ConstantTimeCompare`). Wrong passcodes are rejected silently inside AEAD before nagging the Host's chat view with a pending request.

### 3.4 Author-Signed Chat Envelopes (`VEIL-ROOM-MSG-v1`)
Every room message sent by author `A` (Host or Guest) is signed as:
```text
msg = "VEIL-ROOM-MSG-v1" || roomID (32B) || authorPub (32B) || uint64BE(joinEpoch) || uint64BE(seq) || uint32BE(len(body)) || body
sig = ed25519.Sign(A_priv, msg)
```
- **`roomID` (32 random bytes):** Prevents cross-room replay across sessions.
- **`authorPub` (32 bytes Ed25519):** Maps deterministically to the author's `.onion` ID and local encrypted `contacts.json` entry.
- **`joinEpoch` (`uint64`) + `seq` (`uint64`):** `joinEpoch` equals the Host's `rosterSeq` when the author joined the room (`0` for Host). Tracking monotonic `(joinEpoch, seq)` per `authorPub` (`seqTracker`) prevents both replay/reordering **and** false replay rejections if a dropped/kicked guest later rejoins the same `roomID` starting at `seq = 1`.
- **Recipient verification:** Both the Hub (before fan-out) and every Guest (`internal/room/client.go`) verify:
  1. `roomID` matches the session's `roomID`.
  2. `authorPub` is present in the active Host-signed roster.
  3. `ed25519.Verify(authorPub, canonicalMsg, sig)` succeeds.
  4. `(joinEpoch, seq)` strictly advances beyond the last seen tuple for `authorPub`.
  5. Any failure triggers a loud `ClientEventTamper` warning in chat instead of rendering unverified text.

### 3.5 Host-Signed Roster Updates (`VEIL-ROOM-ROSTER-v1`)
Every `RosterUpdate` (`initial`, `joined`, `left`, `kicked`) is signed by the Host's Ed25519 identity key:
```text
msg = "VEIL-ROOM-ROSTER-v1" || roomID (32B) || uint64BE(rosterSeq) || uint8(event) || actorPub (32B) || uint16BE(len(members)) || [memberPub_i (32B) || uint64BE(joinEpoch_i)]...
sig = ed25519.Sign(hostPriv, msg)
```
Guests verify the Host's signature and strictly monotonic `rosterSeq` before adopting any roster change.

### 3.6 Non-Blocking Star Hub Fan-Out (`internal/room/hub.go`)
- Each admitted guest has an independent writer goroutine fed by a buffered channel (`sendCh`, capacity `64` frames).
- Broadcasts perform non-blocking sends (`select { case p.sendCh <- frame: default: ... }`). If a slow or stalled Tor peer fills its buffer, **only that stalled peer is disconnected** and broadcast as `left` — the rest of the room never stalls (`TestStalledPeerDoesNotFreezeRoomBroadcast`).

---

## 4. Guest-to-Guest Verification & TOFU (`VEIL-ID-FP-v1`)

- Every roster member's `Ed25519Pub` is automatically matched against each participant's local encrypted `contacts.json`:
  - Matches a saved verified contact → displays nickname + `[✓ VERIFIED]`.
  - Matches a saved nickname with a **different** pinned `PubKey` → displays an inline **`[⚠ KEY MISMATCH]`** badge on roster join, `/who`, and messages (and blocks `--auto-accept` on the Host).
- **`/sas [member]`:**
  - Against the **Host** (or Host → Guest): displays the live pairwise ECDH `VEIL-SAS-v1` NATO phonetic code + hex fingerprint.
  - Between **two fellow Guests** (who do not share a direct X25519 ECDH secret): computes a deterministic **`VEIL-ID-FP-v1`** Ed25519 identity fingerprint (`internal/crypto.IdentityFingerprint`: 4-token NATO phonetic code + 8-byte hex fingerprint over `SHA-256("VEIL-ID-FP-v1" || ed25519Pub)`), clearly labeled `Identity Fingerprint (VEIL-ID-FP-v1)` in the SAS modal, and allows pinning `Verified = true` in encrypted `contacts.json`.
- **`/add <member|host> <nickname>`:** Pins any active room member's `.onion` ID and Ed25519 public key into local encrypted `contacts.json` (RAM-only in burner mode).

---

## 5. UX, CLI & Moderation Flows (`cmd/veil/` & `internal/tui/room.go`)

- **Starting a Room:**
  - **Main Menu:** Dedicated **`Host a Room (Lobby)`** entry opens the Host Room Options modal (`StateSessionOptions` with 3 focus rows: `[ ] Verbose (-v)` / `[ ] Auto-Accept` / `[ ] Burner`, `Max Participants: < 2–8 >`, and optional masked `Room Passcode`).
  - **CLI Flags:** `veil --room [--max-peers <2-8>] [--burner-mode] [--auto-accept] [-v]`.
  - **Joining:** Guests use normal **Join a Chat (Connect)** or `--connect <host>.onion` — Veil detects `ModeRoom` automatically from `SessionHello`.
- **Guest Passcode Prompt (`StateRoomKnock`):** 16th Bubble Tea state; centered masked input card displayed automatically when the dialed room reports `knock_required: true`.
- **Room Header & Moderation Commands:**
  - Chat Box header shows `ROOM (N/M)`, Host label (on guests), `[LOCKED]`, `[N PENDING — /who]` (on host), and right-aligned `[/who] [/help] [F12] panic`.
  - `/who` — Lists active members (nickname, short `.onion`, `VEIL-ID-FP-v1` short fingerprint, TOFU status) plus pending lobby requests (for Host).
  - `/admit <peer | all>` — Host admits a waiting guest (by nickname, `.onion` prefix, or `all`).
  - `/deny <peer>` — Host rejects a waiting guest with an AEAD `SessionDecision(false)`.
  - `/kick <peer>` — Host disconnects an active member and broadcasts a Host-signed `kicked` roster update.
  - `/lock` / `/unlock` — Host toggles immediate `VEIL-FULL-v1` rejection for new callers without affecting active members.
  - `/copy` — Safely copies the room's `.onion` address (excluded from Windows `Win+V` & Cloud Clipboard).
  - `/send`, `/accept`, `/reject` — Text-focused in `Alpha.6`: displays `"File transfers in group rooms coming soon — use 1:1 mode for /send."`
- **Teardown & Panic:** Normal Host exit sends `MsgTypeRoomClosed` and closes all peers; Host `/panic` (`F12`) or `/nuke` silently closes the Hub and all `SessionConn` sockets without sending close frames, scrubs `roomPassBuf`/`roomHostPub`/roster in RAM, kills Tor, and clears clipboard/scrollback.

---

## 6. Security & Threat-Model Honesty

- **Protected against:**
  - External network observers (Tor v3 onion transport + directional HKDF-SHA256 `XChaCha20-Poly1305` + `512B` padding + randomized-jitter cover frames on every Host↔Guest link).
  - Message forgery / impersonation by a compromised Host or rogue peer (`VEIL-ROOM-MSG-v1` Ed25519 author signatures verified end-to-end by every participant).
  - Cross-room replay, intra-room replay, and message reordering (`roomID` + monotonic `(joinEpoch, seq)` per author).
  - Spoofed membership lists (`VEIL-ROOM-ROSTER-v1` Host-signed monotonic `rosterSeq`).
  - Drive-by `.onion` scanner spam (optional constant-time AEAD knock passcode + `/lock` `VEIL-FULL-v1` zero-CPU gate).
  - Disk persistence (100% RAM-only messages and room state).
- **Explicitly NOT hidden from the Host:**
  - Because the Host acts as the active Star Hub, the Host **sees room plaintext** (as a participant), **sees all peer `.onion` identities**, **controls membership and delivery** (can drop/withhold messages from specific guests or kick members), and **ends the room** when disconnecting. Only join rooms hosted by someone you trust to moderate the lobby.
