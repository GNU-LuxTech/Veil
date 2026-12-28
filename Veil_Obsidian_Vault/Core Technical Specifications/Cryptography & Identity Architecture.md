---
authors: [Mattia]
date: 2026-12-26
time: "01:45"
tags: [veil, cryptography, identity, security, spec]
status: active
---

Back to [[Project Summary]]. Related: [[SAS Verification & TOFU Key Pinning]], [[Tor Integration & Verbose Diagnostics]], [[TUI Architecture & Engineering Decisions]], [[Ephemeral Group Rooms & Lobby Architecture]], [[Important Reminders & Follow-Ups]].

# Cryptography & Identity Architecture

> [!warning] Experimental & Unaudited
> Veil is built on well-regarded cryptographic primitives (`Ed25519`, `X25519`, `XChaCha20-Poly1305`, `Argon2id`), but the implementation has **not** undergone an independent security audit. Do not rely on it for high-stakes threat models without external review.

---

## 1. Identity Model & August 6 Design Decision (Ephemerality vs. Persistence)

In the initial prototype (`v1.0.0-alpha`, `e1362ad`–`8835eba`), Veil called `ed25519.GenerateKey(rand.Reader)` on every startup. Because Tor v3 `.onion` addresses derive directly from the Ed25519 public key, every restart produced a brand-new address — breaking the local contact alias system introduced in `fe82fcd` (`2026-07-31`), because saved addresses became unreachable as soon as either peer closed the terminal.

### Trade-Off Analysis (`2026-08-06` Design Review)

| Aspect | Pure Ephemeral Model (Original) | Persistent Identity Model (Current) |
| :--- | :--- | :--- |
| **Identity** | New random Ed25519 keypair & `.onion` every launch | Static `.onion` derived from `~/.veil/identity.key` |
| **Cross-Session Linkability** | Maximum unlinkability between sessions | Known contacts can recognize when the same identity returns online |
| **IP Anonymity** | Unchanged (hidden by Tor v3) | Unchanged (hidden by Tor v3) |
| **Forward Secrecy (PFS)** | Ephemeral X25519 per session | **Unchanged** — identity key authenticates handshakes; session keys remain ephemeral in RAM |
| **Usability** | Contacts break on every restart | Contacts work reliably across restarts |
| **Disk Footprint** | Zero keys on disk | Encrypted `~/.veil/identity.key` (`0600`) |

### Adopted Mitigations (`1952cce`, `v1.0.0-alpha.2`, `2026-08-07`)

To preserve Veil's privacy posture while enabling persistent contacts, three rules were adopted together:

1. **Passphrase-encrypted key at rest:** `~/.veil/identity.key` is never stored in plaintext; it is encrypted with **Argon2id + XChaCha20-Poly1305** and written with mode `0600` inside `~/.veil/` (`0700`).
2. **Strict RAM-only chat history:** Conversations remain exclusively in memory and are destroyed when the session exits (opt-in local transcripts were later explicitly dropped from the roadmap in `1c4e782`).
3. **Throwaway `--burner-mode` flag:** Users who want pure single-session unlinkability pass `--burner-mode` to skip `identity.key` completely, generate a random Ed25519 keypair in RAM, and leave no key on disk.

---

## 2. KEK-DEK Envelope Vault (`vault.go`, M2 — `2026-12-26`)

Starting in Milestone 2 (`[P4.4]`, replacing the standalone `identity.key` + plaintext `contacts.json` alpha layout), all persistent secrets under `~/.veil/` are protected by a two-layer **KEK-DEK envelope**:

1. **Master Passphrase → KEK:** `argon2.IDKey(passphrase, salt, 3, 64*1024, 4, 32)` (`t=3`, `m=64 MiB`, `p=4`, `16`-byte random salt, `32`-byte output). Passphrase and KEK slices are wiped via `wipeBytes()` (`clear()` + `runtime.KeepAlive`) immediately after use.
2. **Root Vault Key (`~/.veil/vault.key`, `0600`, exact `88` bytes):**
   ```text
   [ 16B random salt ] | [ 24B random nonce ] | [ 32B encrypted random rootKey + 16B Poly1305 tag ]
   ```
   Encrypted with **XChaCha20-Poly1305** (`chacha20poly1305.NewX`). Changing the master passphrase (`rewrapVault`) re-wraps **only** `vault.key` atomically with a fresh salt and nonce — `identity.key` and `contacts.json` are never touched.
3. **Domain-Separated Subkeys (`crypto/hkdf` SHA-256):**
   - `identityKey = HKDF-SHA256(rootKey, nil, "VEIL-IDENTITY-v1", 32)` → seals **`~/.veil/identity.key`** (`[24B nonce][64B Ed25519 privkey + 16B tag]` = exact **`104` bytes**, `0600`). Deleting `identity.key` rotates `.onion` identity without losing saved contacts.
   - `contactsKey = HKDF-SHA256(rootKey, nil, "VEIL-CONTACTS-v1", 32)` → seals **`~/.veil/contacts.json`** (`[24B nonce][JSON ciphertext + 16B tag]`, `0600`).
4. **Burner mode (`--burner-mode`):** `rootKey` is `nil`; `vault.key`, `identity.key`, and `contacts.json` are never read or written.
5. **Pre-`v1.0.0` guard (`ErrLegacyVaultDetected`):** If standalone `identity.key` or plaintext `contacts.json` exist without `vault.key`, Veil refuses to overwrite them and instructs the user to reset `~/.veil/`.

> [!note] Reconciliation Note vs. `v1.0.0-alpha.2` Release Notes
> The historical [[v1.0.0-alpha.2]] release notes diagrammed standard ChaCha20-Poly1305 with a `12-byte` nonce. The actual implementation in `crypto.go` uses **XChaCha20-Poly1305** (`chacha20poly1305.NewX`) with a **`24-byte` nonce** (`nonceSize = 24`), which provides a much larger nonce space against accidental reuse.

### Post-Quantum Considerations (Discussed in `v1.0.0-alpha.2`)

- **At-rest layer (symmetric/hash):** Argon2id (memory-hard) + 256-bit XChaCha20-Poly1305 retain ~128-bit theoretical resistance against Grover's algorithm (memory-hard KDFs further resist practical quantum speedups).
- **Transport / handshake layer (asymmetric):** Ed25519 and X25519 are classical elliptic-curve primitives and are vulnerable to a sufficiently large quantum computer running Shor's algorithm. Hybrid / post-quantum handshake review is tracked as a future hardening item in [[Important Reminders & Follow-Ups]].

---

## 3. Session Handshake Protocol (`main.go:performHandshake`)

Every incoming and outgoing session executes the following 8-step application-layer handshake inside the Tor v3 stream before any chat or file frame is exchanged:

```mermaid
sequenceDiagram
    participant C as Client (Dialer)
    participant S as Server (Listener)
    Note over C,S: Fresh ephemeral X25519 keypair + Ed25519 signature over X25519 pubkey
    C->>S: 128B [32B X25519 pub | 32B Ed25519 pub | 64B Ed25519 sig]
    S->>C: 128B [32B X25519 pub | 32B Ed25519 pub | 64B Ed25519 sig]
    Note over C,S: Verify Ed25519 sig, compute X25519 ECDH,<br/>derive directional keys via HKDF-SHA256, init XChaCha20-Poly1305,<br/>derive peer .onion ID & compute SAS
    Note over C: Abort if derived peerAddress != targetAddress (MITM check)
    S->>C: AEAD MsgTypeSessionHello (Mode1to1 or ModeRoom, max_peers, knock_required)
    Note over S: 1:1: wait for accept/reject (unless auto-accept)<br/>Room: verify optional knock token & /admit
    S-->>C: AEAD MsgTypeSessionDecision (accepted / reason)
```

1. **Ephemeral keygen:** Generate a fresh RAM-only X25519 keypair (`ecdh.X25519().GenerateKey(rand.Reader)`).
2. **Identity binding:** Sign the 32-byte ephemeral X25519 public key using the long-term Ed25519 identity key (`ed25519.Sign`).
3. **128-byte payload exchange:** Concatenation `[32B X25519 pub][32B Ed25519 pub][64B Ed25519 sig]`. Client writes first and reads second; server reads first and writes second.
4. **Signature verification:** Verify peer's Ed25519 signature over their ephemeral X25519 public key (`ed25519.Verify`). Abort on failure.
5. **Key agreement:** Perform X25519 ECDH (`priv.ECDH(peerKey)`) to derive the shared secret.
6. **Session key derivation (`crypto.go:deriveSessionKeys`, M3 — `2026-12-26`):** Computes a transcript salt `SHA-256("VEIL-SESSION-SALT-v2" || sorted(ephemeralPubs) || sorted(edPubs))`, then derives two distinct directional 32-byte keys via stdlib `crypto/hkdf` (SHA-256): `VEIL-SESSION-C2S-v2` (client→server) and `VEIL-SESSION-S2C-v2` (server→client). Separate directional keys prevent intra-session reflection attacks. Raw ECDH `secret` and derived key slices are wiped via `wipeBytes()`.
7. **AEAD initialization:** Constructs independent `chacha20poly1305.NewX` send/receive ciphers wrapped inside `sessionConn` (`framing.go`, 24-byte nonce).
8. **Onion binding, SAS & AEAD capability negotiation:** Derive the peer's v3 `.onion` ID via `torutil.OnionServiceIDFromV3PublicKey(torutil_ed25519.PublicKey(peerEdPub))`, compute the pairwise NATO SAS code & hex fingerprint (`crypto.GenerateSAS`, `VEIL-SAS-v1`), and base64-encode `peerEdPub` for TOFU pinning. For guest-to-guest verification inside Group Rooms (where peers lack a direct pairwise ECDH secret), `crypto.IdentityFingerprint(pubKey)` derives a deterministic 4-token NATO + 8-byte hex fingerprint over `SHA-256("VEIL-ID-FP-v1" || ed25519Pub)`.
   - **Pre-handshake busy/full sentinels:** Busy 1:1 hosts immediately send `VEIL-BUSY-v1` (`ErrHostBusy`, `#38`); full or `/lock`ed room hosts immediately send `VEIL-FULL-v1` (`ErrRoomFull`, `#40`) before performing any ECDH/Ed25519 work.
   - **Dialer MITM check (`dialPeerCmd`):** If `peerAddress != targetAddress`, abort immediately with `MITM DETECTED!`.
   - **AEAD `SessionHello` & `SessionDecision` (`internal/protocol/session.go`, `#40`):** After handshake, hosts send an authenticated padded `MsgTypeSessionHello` (`0x10`, `Mode1to1` vs `ModeRoom`). For 1:1 sessions, manual acceptance, server-side `autoAccept`, and `StateKeyMismatchWarning` all reply via `protocol.SendSessionDecision` (`0x11`, replacing the legacy raw 1-byte `0x01`/`0x00` signal). For `ModeRoom`, see [[Ephemeral Group Rooms & Lobby Architecture]].

---

## 4. Padded Encrypted Wire Framing & Cover Traffic (`framing.go`, M3)

All post-handshake traffic shares one serialized, padded AEAD framing format:

```text
Wire:      [ 2B BigEndian frameLen ] [ 24B random nonce ] [ XChaCha20-Poly1305(paddedPlaintext) + 16B tag ]
Plaintext: [ 1B msgType ] [ 2B BigEndian realLen ] [ payload (realLen bytes) ] [ CSPRNG random padding ]
```

| `msgType` | Constant | Plaintext Padding Rule | Wire Size |
| :---: | :--- | :--- | :--- |
| `0x00` | `MsgTypeChat` | Next multiple of `512` bytes | `554B` (≤509B), `1066B`, … |
| `0x01` | `MsgTypeFileOffer` | Next multiple of `512` bytes | `554B`, … |
| `0x02` | `MsgTypeFileResponse` | `512` bytes | `554B` |
| `0x03` | `MsgTypeFileChunk` | Fixed `3 + 32768 = 32771` bytes | **`32813B`** (even partial tail chunk) |
| `0x04` | `MsgTypeDummy` | `512` bytes (silently discarded on read) | `554B` |
| `0x10` | `MsgTypeSessionHello` | `512` bytes (AEAD capability negotiation: `Mode1to1` / `ModeRoom`) | `554B` |
| `0x11` | `MsgTypeSessionDecision` | `512` bytes (AEAD accept/reject + optional reason) | `554B` |
| `0x12` | `MsgTypeRoomKnock` | `512` bytes (optional `VEIL-ROOM-KNOCK-v1` passcode token) | `554B` |
| `0x13` | `MsgTypeRoomWelcome` | Next multiple of `512` bytes (`roomID`, `joinEpoch`, signed initial roster) | `554B`, … |
| `0x14` | `MsgTypeRoomChat` | Next multiple of `512` bytes (Ed25519 author-signed `VEIL-ROOM-MSG-v1` envelope) | `554B`, … |
| `0x15` | `MsgTypeRoomRoster` | Next multiple of `512` bytes (Host-signed `VEIL-ROOM-ROSTER-v1` roster update) | `554B`, … |
| `0x16` | `MsgTypeRoomClosed` | `512` bytes (clean room shutdown notice) | `554B` |

- **Cover traffic:** `StartCoverTraffic(3s, 12s)` emits `MsgTypeDummy` frames at cryptographically uniform random intervals (`crypto/rand.Int`) while a session is active, serialized via `writeMu` and cleanly stopped on disconnect.
- **Tamper handling:** Any AEAD or padding-bounds failure returns `ErrFrameTampered`, flagging `[Decryption failed — tampering detected?]` without dropping the session.

---

## 5. Audit Observations & Hardening Gaps

- **Resolved (`2026-12-26`, M3):** Raw `SHA-256(secret)` replaced with transcript-bound directional HKDF-SHA256 (`C2S` / `S2C`).
- **Resolved (`2026-12-26`, M2):** Plaintext `contacts.json` replaced by KEK-DEK envelope encryption (`vault.key` → `VEIL-CONTACTS-v1`).
- **Resolved (`2026-12-26`, M1):** `-v` session-key prefix removed and server-side `0x01`/`0x00` acceptance bytes fixed.
- **Resolved (`2026-12-26`, M4):** Implemented `/panic` (`F12` + opt-in `--shred`) best-effort RAM wipe and Canary Mode (`~/.veil/canary.sha256` + extracted `tor.exe` SHA-256 verification).
- **Go GC caveat:** Go's runtime and immutable strings prevent guaranteeing 100% physical DRAM erasure on `/panic`; mutable key/passphrase slices are explicitly zeroed via `wipeBytes()` followed by `runtime.GC()` and `debug.FreeOSMemory()`.
- **Honest traffic-analysis caveat:** `512B`/`32 KiB` padding + `3s`–`12s` jitter cover frames mitigate packet-size and casual burst analysis, not a global passive adversary measuring long-term session correlation.
