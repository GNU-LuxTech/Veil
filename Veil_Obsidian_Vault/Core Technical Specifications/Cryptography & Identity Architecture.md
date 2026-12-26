---
authors: [Mattia]
date: 2026-12-26
time: "01:45"
tags: [veil, cryptography, identity, security, spec]
status: active
---

Back to [[Project Summary]]. Related: [[SAS Verification & TOFU Key Pinning]], [[Tor Integration & Verbose Diagnostics]], [[TUI Architecture & Engineering Decisions]], [[Important Reminders & Follow-Ups]].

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

## 2. Identity-at-Rest Encryption (`crypto.go`)

- **Key Derivation Function (KDF):** `argon2.IDKey([]byte(passphrase), salt, 3, 64*1024, 4, 32)`
  - Time cost: `3` iterations
  - Memory cost: `64 MiB` (`64 * 1024` KiB)
  - Parallelism: `4` threads
  - Output key length: `32` bytes (256 bits)
- **AEAD Cipher:** `chacha20poly1305.NewX(key)` — **XChaCha20-Poly1305** with a random `24`-byte nonce (`nonceSize = 24`) and `16`-byte Poly1305 authentication tag (`chacha20poly1305.Overhead`).
- **On-Disk Binary Layout (`~/.veil/identity.key`, fallback `.veil-identity.key`):**

```text
[ 16-byte random salt ] | [ 24-byte random nonce ] | [ 64-byte encrypted Ed25519 privkey + 16-byte Poly1305 tag ]
```

Minimum valid file size enforced by `decryptIdentity`: `16 + 24 + 64 + 16 = 120 bytes`. Any bit flip in salt, nonce, ciphertext, or tag fails Poly1305 authentication and rejects decryption.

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
    Note over C,S: Verify Ed25519 sig, compute X25519 ECDH,<br/>derive key = SHA-256(secret), init XChaCha20-Poly1305,<br/>derive peer .onion ID & compute SAS
    Note over C: Abort if derived peerAddress != targetAddress (MITM check)
    Note over S: Wait for operator accept/reject (unless auto-accept)
    S-->>C: 0x01 (accept) or 0x00 (reject)
```

1. **Ephemeral keygen:** Generate a fresh RAM-only X25519 keypair (`ecdh.X25519().GenerateKey(rand.Reader)`).
2. **Identity binding:** Sign the 32-byte ephemeral X25519 public key using the long-term Ed25519 identity key (`ed25519.Sign`).
3. **128-byte payload exchange:** Concatenation `[32B X25519 pub][32B Ed25519 pub][64B Ed25519 sig]`. Client writes first and reads second; server reads first and writes second.
4. **Signature verification:** Verify peer's Ed25519 signature over their ephemeral X25519 public key (`ed25519.Verify`). Abort on failure.
5. **Key agreement:** Perform X25519 ECDH (`priv.ECDH(peerKey)`) to derive the shared secret.
6. **Session key derivation:** Compute `hash := sha256.Sum256(secret)` to produce the 32-byte symmetric session key.
7. **AEAD initialization:** Construct `chacha20poly1305.NewX(hash[:])` (24-byte nonce).
8. **Onion binding & SAS:** Derive the peer's v3 `.onion` ID via `torutil.OnionServiceIDFromV3PublicKey(torutil_ed25519.PublicKey(peerEdPub))`, compute the NATO SAS code & hex fingerprint (`generateSAS`), and base64-encode `peerEdPub` for TOFU pinning.
   - **Dialer MITM check (`dialPeerCmd`):** If `peerAddress != targetAddress`, abort immediately with `MITM DETECTED!`.
   - **Listener acceptance byte:** After handshake, `dialPeerCmd` blocks reading 1 byte (`0x01` accept / `0x00` reject). On manual acceptance in `StatePrompt`, the listener writes `0x01` (or `0x00` on reject).

---

## 4. Encrypted Wire Framing (`sendFrame` / `startReader`)

All post-handshake traffic — chat messages and file transfers alike — shares one length-prefixed AEAD framing format:

```text
[ 2-byte BigEndian uint16 frameLen ] [ 24-byte random nonce ] [ XChaCha20-Poly1305(msgType || payload) + 16-byte tag ]
```

| `msgType` | Constant | Payload |
| :---: | :--- | :--- |
| `0x00` | `MsgTypeChat` | Raw UTF-8 chat message bytes (textarea capped at `4096` chars) |
| `0x01` | `MsgTypeFileOffer` | JSON `{"name": "<filename>", "size": <int64>}` |
| `0x02` | `MsgTypeFileResponse` | Single byte: `0x01` (accept) or `0x00` (reject) |
| `0x03` | `MsgTypeFileChunk` | Raw file bytes in `32768`-byte (`32 KiB`) chunks |

- Maximum encrypted frame size is bounded by `uint16` (`65535` bytes), comfortably accommodating `32768` + `1` (type) + `24` (nonce) + `16` (tag) = `32809` bytes per file chunk.
- On any `aead.Open` failure, `startReader` discards the frame and appends `[Decryption failed — tampering detected?]` to the chat viewport.

---

## 5. Audit Observations & Hardening Gaps

- **Key derivation:** `performHandshake` hashes the ECDH secret directly with `sha256.Sum256(secret)`. Consider migrating to domain-separated **HKDF-SHA256** (binding protocol version and role/transcript) prior to an external audit.
- **Plaintext contacts store:** `~/.veil/contacts.json` (including pinned Ed25519 public keys) is currently unencrypted (see [[SAS Verification & TOFU Key Pinning]]).
- **No RAM zeroing yet:** Ephemeral private keys, shared secrets, passphrases, and chat buffers are not explicitly scrubbed from memory (tracked under Phase 4 `/panic` cold-boot defense).
- **Verbose session-key prefix leak:** `-v` currently logs 8 bytes of the derived `SHA-256(ECDH)` session key (tracked in [[Tor Integration & Verbose Diagnostics]] and [[Important Reminders & Follow-Ups]]).
- **Server-side acceptance byte edge case:** See [[SAS Verification & TOFU Key Pinning#5. Audit Findings]] regarding `autoAccept` and `StateKeyMismatchWarning` flows.
