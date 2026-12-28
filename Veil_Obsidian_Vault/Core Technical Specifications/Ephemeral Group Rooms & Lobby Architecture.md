---
authors: [Mattia]
date: 2026-12-28
time: "01:52"
tags: [veil, spec, architecture, lobby, group-chat, tor, crypto]
status: draft
---

Back to [[Project Summary]]. Related: [[Cryptography & Identity Architecture]], [[SAS Verification & TOFU Key Pinning]], [[Tor Integration & Verbose Diagnostics]], [[TUI Architecture & Engineering Decisions]], [[Draft v1.0.0-alpha.5]].

# Ephemeral Group Rooms & Lobby Architecture (Draft — Candidate for `v1.0.0-Alpha.6`)

> [!info] Design Brainstorm Record
> Captured on `2026-12-28` while investigating 2nd-caller behavior in 1:1 mode (fixed independently in `#38` via `VEIL-BUSY-v1`). Kept deliberately scoped out of `v1.0.0-Alpha.5` so multi-peer wire framing, author signatures, and room moderation can ship cleanly in a dedicated release (`v1.0.0-Alpha.6` or later).

---

## 1. Product Vision — Ephemeral Tor War Rooms

An invite-only, **RAM-only drop-in lobby (`2–8` participants)** hosted directly on one user's machine over a Tor v3 Onion Service:

- **Zero external servers:** The Host's RAM *is* the room. When the Host closes the session or triggers `/panic` / `/nuke`, the entire lobby evaporates immediately.
- **Burner-mode compatible:** Launching a room with `--burner-mode` (or per-session `Burner` in `StateSessionOptions`) spins up a single-use throwaway `.onion` room address that dies forever on exit.
- **Low-friction guest join:** Guests only need the Host's `.onion` address and a single outbound Tor dial — **guests never need to host their own `.onion` service**.

---

## 2. Topology Comparison & Chosen Direction

| Topology | Tor Circuits (`N` peers) | Anti-Spoofing | Host Leaves | Verdict |
| :--- | :--- | :--- | :--- | :--- |
| **1. Star Hub + Ed25519 Author Signatures** *(Recommended for Alpha.6)* | `N - 1` (1 dial per guest) | **Yes** — every message signed by author's Ed25519 key | Room closes cleanly | **Best fit for Veil:** fast over Tor, minimal auditable state, reuses existing `SessionConn` padded framing & handshake, zero split-brain. |
| **2. Star Transport + Layered E2EE (Sender Keys / MLS-lite)** | `N - 1` (1 dial per guest) | **Yes** + Host can be blind relay | Room closes | High protocol complexity (rekey races on simultaneous join/leave/kick); candidate upgrade only if untrusted non-participant relays are ever desired. |
| **3. Full P2P Mesh** | `N(N-1)/2` (every peer hosts `.onion`) | Direct pairwise | Room survives | **Poor fit over Tor:** 15–30s onion boot per peer, circuit explosion (`6` peers = `15` circuits), and split-brain chat desync on Tor drops. |

### Why Option 1 (Star Hub + Ed25519 Author Signatures) Wins for Veil
- Because the Host is an **active participant** in the room (not a third-party cloud server), the Host naturally reads room messages anyway.
- Layering **per-message Ed25519 author signatures** eliminates the main Star-topology trust weakness: even a compromised Host **cannot forge** a message claiming to be from Alice without Alice's private Ed25519 key.
- Reuses 100% of Veil's proven transport security: Tor v3 `.onion` binding, signed ephemeral X25519 + Ed25519 handshake, directional HKDF-SHA256 `XChaCha20-Poly1305`, `512B` CSPRNG padding, and randomized-jitter `MsgTypeDummy` cover traffic.

---

## 3. Draft Wire & Cryptographic Sketch

### 3.1 Handshake Capability Negotiation
- Add a clean versioned capability/mode byte (e.g., `Mode1to1 = 0x01`, `ModeRoom = 0x02`) right after the 128-byte handshake or during acceptance signaling so `1:1` and `Room` modes negotiate explicitly.
- Host generates a fresh random 32-byte `roomID` at room startup and sends it inside the authenticated room-join welcome frame alongside the signed member roster (`[]Member{OnionID, Ed25519Pub}`).

### 3.2 Author-Signed Group Chat Envelope
Every room message sent by author `A` contains:
- `roomID` (32 bytes — prevents cross-room replay)
- `authorPub` (32 bytes Ed25519 public key — maps deterministically to `.onion` ID and local TOFU contact nickname!)
- `seq` (monotonic `uint64` per author — prevents replay/reordering by a malicious Host)
- `body` (UTF-8 message bytes)
- `sig` (`ed25519.Sign(A_priv, "VEIL-ROOM-MSG-v1" || roomID || uint64(seq) || body)`)

Every recipient verifies `sig` against `authorPub` (and checks `seq > lastSeenSeq[authorPub]`) before rendering `[Alice]: ...` in the Chat Box — displaying a loud tamper warning if any signature or sequence check fails!

### 3.3 Security / Threat-Model Honesty
- **Protected against:** External network observers (Tor + directional padded AEAD), Host message forgery/spoofing (Ed25519 author signatures), message replay/reordering (`roomID` + monotonic `seq`), and disk persistence (100% RAM-only).
- **Explicitly NOT hidden from Host:** The Host participates in the room (so sees plaintext) and controls membership/delivery (can drop or withhold a message from a specific guest, or end the room by disconnecting). Document this clearly in `README.md` & Threat Model.

---

## 4. Planned UX & Moderation Flows

- **Starting a Room:** Add a `Room Mode` toggle (or `Host a Room (Lobby)` option + max participants cap e.g. `2–8`) in `StateSessionOptions` / Main Menu, plus `--room` CLI flag.
- **Admission Control:** Host receives non-blocking join requests in chat (`Incoming join request from Bob (w2zj...csid.onion) — /admit bob or /deny bob`, or auto-admit saved contacts under `--auto-accept`).
- **Room Commands:**
  - `/who` — list active room members with `.onion` IDs, saved contact nicknames, and TOFU verification status (`✓ VERIFIED` / `unverified`).
  - `/kick <name|id>` — Host terminates a participant's connection and broadcasts a signed `MemberLeft` update.
  - `/sas <name|id>` — display peer fingerprint / TOFU status against pinned `contacts.json`.
  - **File transfers:** Decide during implementation whether `/send` in rooms supports targeted `/send <peer> <path>` or broadcast offers (keeping `sanitizeDownloadName()` and fixed `32 KiB` chunks).
- **Teardown:** Host `/panic` (`F12`) or `/nuke` immediately disconnects all `SessionConn` peers, wipes RAM/keys/clipboard, and closes the onion service — guests receive clean `"Host closed the room"` system notice.

---

## 5. Open Design Questions for `Alpha.6`

1. Should room admission use an optional shared **Room Passcode / Knock Token** so random `.onion` scanners can't even trigger Host join prompts?
2. Should guests be able to verify each other's Ed25519 fingerprints via `/who` + TOFU pinning in their own encrypted `contacts.json` automatically?
3. Should `/send` in rooms target a specific member (`/send @alice file.zip`) to avoid multiplying `32 KiB` Tor bandwidth across all peers?
