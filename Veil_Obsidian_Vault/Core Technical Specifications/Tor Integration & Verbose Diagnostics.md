---
authors: [Mattia]
date: 2026-12-26
time: "01:45"
tags: [veil, tor, bine, verbose, networking, spec]
status: active
---

Back to [[Project Summary]]. Related: [[Cryptography & Identity Architecture]], [[TUI Architecture & Engineering Decisions]], [[Important Reminders & Follow-Ups]].

# Tor Integration & Verbose Diagnostics

> [!warning] Experimental & Unaudited
> Embedded Tor integration and `-v` diagnostics have **not** been independently audited. In particular, `-v` prints your own Tor circuit hops to stderr and currently displays a short prefix of the derived session key (see [Audit Observations](#6-audit-observations)).

---

## 1. Embedded Tor Architecture (`main.go`)

Veil bundles Tor directly inside the executable so users need no separate Tor installation or `PATH` setup:

- **Embedding:** `//go:embed tor.exe` bakes the Windows Tor binary (`10,215,424` bytes, tracked in Git since `8835eba`, `2026-07-18`) straight into `veil.exe`.
- **Self-extraction (`extractTor`):** On startup, Veil writes `tor.exe` (`0700`) if missing into a role-specific data directory:
  - Listener (`--listen` / Host): `~/.veil/tor-listen/`
  - Dialer (`--connect` / Join): `~/.veil/tor-connect/`
  - Fallback if `os.UserHomeDir()` fails: `.veil-tor-data-listen` / `.veil-tor-data-connect`
  - Role separation prevents lock-file collisions when testing Host and Join concurrently on the same machine.
- **Daemon launch (`startTorCmd`):** Uses `cretz/bine` `v0.2.0` (`tor.Start`) with:
  - `--quiet`
  - `--Log notice file <dataDir>/tor.log` — redirects Tor console notices away from stdout so Bubble Tea's terminal rendering stays clean (`b5525f8` pattern).
- **v3 Onion Service (`createOnionCmd`):**
  - `t.Listen` with `RemotePorts: []int{7777}`, `Key: privateKey` (the user's Ed25519 identity key), `Version3: true`.
  - Context timeout: `3 * time.Minute`.
- **Outbound dialing (`dialPeerCmd`):**
  - `t.Dialer` over Tor SOCKS5 targeting `<targetAddress>.onion:7777`.
  - Context timeout: `2 * time.Minute`.

---

## 2. Why `-v` Uses the Tor Control Protocol Instead of `tracert`

During the `2026-09-21` design discussion, the original idea was a `tracert`-style view showing network hops alongside cryptographic steps. Literal IP traceroute cannot work through Tor:

- `tracert` relies on TTL expiration causing intermediate IP routers to return ICMP errors.
- Once packets reach your **Guard** (first-hop relay), everything beyond is onion-encrypted inside an already-established TCP tunnel — your OS has no IP-level path or visibility past the Guard.

**The Tor Control Protocol solution:** Your own Tor client necessarily knows the full circuit it constructed (it performs the layered encryption). `bine` exposes `t.Control` (`*control.Conn`), whose `GetInfo(keys ...string)` method queries Tor directly:

- `GetInfo("address")` — your apparent IP address as seen by the Tor network.
- `GetInfo("circuit-status")` — multi-line circuit table; `startTorCmd` parses lines containing `BUILT` and extracts comma-separated hops (`$FINGERPRINT~nickname`), stripping leading `$` and labeling hops `Guard (entry)`, `Middle`, and `Exit/rend`.

### Privacy-by-Construction Guarantee

- **Your circuit only:** Your Tor daemon knows your hops; the peer's circuit is **never** visible to you by Tor's design. `vlog` prints `(peer's circuit is not visible to you — by design)` explicitly.
- **Sticky Guard relays (expected behavior):** Your Guard relay fingerprint/IP will typically stay identical across sessions for weeks or months. This is an intentional Tor defense against Guard-discovery attacks — **not a bug** (also documented inline in `startTorCmd`).

---

## 3. Terminal & Forensic Safety Design

| Constraint | Implementation |
| :--- | :--- |
| **Do not corrupt TUI (`AltScreen`)** | `vlog()` writes strictly to `os.Stderr`; Bubble Tea owns `os.Stdout`. |
| **No extra disk artifacts** | Zero log files, no `log.SetOutput`, no `--log-verbose-to-file` side effects — stderr stream only. |
| **Visual distinction** | `verboseStyle` = dim cyan (`lipgloss.Color("51")`, `Faint(true)`), prefixed with `[veil:v] `. |
| **No raw secret dumps** | `shortHex(b, 8)` truncates values to 8 hex-encoded bytes; raw ECDH shared secret is never printed. |
| **Opt-in only** | Disabled by default; `vlog()` returns immediately when `verboseMode == false`. |
| **Independent of `--quiet`** | `--quiet` suppresses only the ASCII splash screen; `-v` remains active whenever passed. |

---

## 4. Instrumented Stages (`main.go`, Uncommitted)

| Function | What `-v` Emits |
| :--- | :--- |
| `main()` | `verbose mode enabled — output to stderr only, nothing touches disk` |
| `startTorCmd()` | Daemon start/ready, `GetInfo("address")`, `BUILT` circuit hop labels (`Guard (entry)`, `Middle`, `Exit/rend`), peer-circuit privacy note |
| `createOnionCmd()` | v3 onion creation start, live `<id>.onion` confirmation, waiting on port `7777` |
| `dialPeerCmd()` | Dial target over Tor SOCKS, TCP stream established, waiting for peer accept signal, session active |
| `performHandshake()` | 8-step trace: X25519 keygen → Ed25519 sign → 128B exchange → sig verify (`VALID`) → ECDH derived (hidden) → SHA-256 session key prefix → XChaCha20-Poly1305 init (nonce `24` bytes) → SAS code, fingerprint, peer `.onion`, complete |

*(Per-chat-message framing logs in `sendFrame` were intentionally omitted to avoid flooding stderr during live chats.)*

---

## 5. Verification Status

- **Build:** `go build -o veil.exe .` exited `0` (`2026-09-21`).
- **Help text:** `.\veil.exe --help` lists `-v` under `FLAGS:`.
- **Git state:** Uncommitted working-tree change in `Veil_App/main.go`.
- **Pending:** Live runtime verification of `.\veil.exe -v --listen` and `.\veil.exe -v --connect <address>.onion` (confirm stderr formatting and circuit parsing against live Tor bootstrap).

---

## 6. Audit Observations

1. **Session key prefix in `-v` (`main.go:1998`):** `vlog("session key derived via SHA-256(ECDH secret): %s (showing 8 bytes only)", shortHex(hash[:], 8))` prints the first 8 bytes (64 bits) of the active symmetric session key. Even though it is truncated, best practice is to avoid emitting any bytes of a live session key — replace with a non-secret confirmation (e.g., `derived (raw key not shown)`) or a separate domain-separated public key-confirmation tag before an external audit.
2. **Unnecessary `GetInfo` calls when `-v` is off:** In `startTorCmd`, `t.Control.GetInfo("address")` and `t.Control.GetInfo("circuit-status")` execute whenever `t.Control != nil`, even if `verboseMode` is `false` (only printing is gated). Wrapping the block in `if verboseMode && t.Control != nil` avoids needless control-port queries during normal launches.
3. **Tor binary maintenance:** Track [Tor Project Expert Bundle](https://www.torproject.org/download/tor/) advisories and verify Tor Project GPG signatures before replacing `tor.exe` (see [[Important Reminders & Follow-Ups]]).
