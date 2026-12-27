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
  - **Integrity check (M4, `canary.go`):** Before every `tor.Start`, `extractTor()` runs `verifyExtractedTor()` comparing the extracted `tor.exe` SHA-256 on disk against the embedded `torBinary` hash — halting with `ErrTorTampered` if modified.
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

- `GetInfo("circuit-status")` — multi-line circuit table; `internal/tor/circuits.go` parses lines containing `BUILT` and extracts comma-separated hops (`$FINGERPRINT~nickname`), formatting compact `Nickname (8-char FP)` labels alongside `PURPOSE` tags.
- **No `GetInfo("address")` (`#35`, `2026-12-28`):** Veil intentionally omits `GetInfo("address")` (`apparent IP`) so `/circuit`, `/circuit all`, and `-v` snapshots can never accidentally expose a user's public or LAN IP address in screenshots, recordings, or screen-shares.

### Privacy-by-Construction Guarantee

- **Your circuit only:** Your Tor daemon knows your hops; the peer's circuit is **never** visible to you by Tor's design. `vlog` prints `(peer's circuit is not visible to you — by design)` explicitly.
- **Sticky Guard relays (expected behavior):** Your Guard relay fingerprint/IP will typically stay identical across sessions for weeks or months. This is an intentional Tor defense against Guard-discovery attacks — **not a bug** (also documented inline in `startTorCmd`).

---

## 3. Terminal & Forensic Safety Design (Upgraded `2026-12-27`, `#26`)

| Constraint | Implementation |
| :--- | :--- |
| **Do not corrupt TUI (`AltScreen`)** | `verboseHub` (`verbose.go`) routes `vlog()` into a thread-safe **500-line RAM ring buffer** and dispatches coalesced `verboseUpdateMsg` notifications via `p.Send(...)` into a bottom **Split Diagnostics Drawer** (`~30%` height, clamped `5`–`12` rows) across session screens (`StateLoading`, `StatePrompt`, `StateKeyMismatchWarning`, `StateChat`, `StateFatalError`). Mirrors to `os.Stderr` **only** outside `p.Run()` or when `os.Stderr` is redirected/piped (`!isatty`). |
| **No extra disk artifacts** | Zero log files, no `--log-verbose-to-file` side effects — strictly RAM-only (`vHub.Wipe()` clears lines and cover counters on `/panic` / `F12` and `Ctrl+C`). |
| **Visual distinction & focus** | Color-coded, column-aligned log levels inside a rounded Lipgloss drawer with automatic **1-line blank padding** between category transitions: `HH:MM:SS [INFO]` (white — lifecycle milestones), `[CIRCUIT]` (yellow — compact 1-line session-filtered Tor hops + 1-line background circuit summary, deduplicated per session), `[DEBUG]` (dim cyan — crypto/handshake/framing steps), and `[WARN]` (bold red — key mismatch & tamper alerts). Header displays `cover TX:N RX:M` without spamming log lines for `MsgTypeDummy`. `/verbose on` turns live diagnostics ON and opens the drawer (never closes it); `/verbose off` disables and closes; `/circuit` prints the compact filtered Tor snapshot in chat without altering verbose state (`/circuit all` lists every built circuit); `Ctrl+L` strictly hides/shows the drawer container while verbose is active (no-op when off); `Tab` switches focus in chat (purple border); `Up`/`Down`/`PgUp`/`PgDn` scroll; `End` resumes auto-tail. |
| **No raw secret dumps** | `shortHex(b, 8)` truncates public keys only; raw ECDH secrets, HKDF session keys, passphrases, and chat message plaintext are never logged. |
| **Live control & Tor snapshot** | Launching with `-v` opens the drawer immediately and queries Tor circuit hops on boot, onion creation, and session connect (with `PURPOSE` tags and explicit empty/error reporting); `/verbose on` enables capture & refreshes Tor hops; `/circuit` queries Tor read-only anytime. |
| **Independent of `--quiet`** | `--quiet` suppresses only the ASCII splash screen; `-v` remains active whenever passed. |

---

## 4. Instrumented Stages (`verbose.go`, `main.go`, `framing.go`)

| Function | What `-v` Emits |
| :--- | :--- |
| `main()` | `verbose mode enabled — RAM-only split diagnostics drawer (Ctrl+L hides, Tab scrolls)` |
| `LogCircuitInfo()` / `startTorCmd()` | Daemon start/ready, extracted `tor.exe` SHA-256 verification, compact `BUILT` circuit hops (`#ID [PURPOSE] Guard → Middle → Rend`, no `apparent IP`), peer-circuit privacy note (also triggered asynchronously on `/verbose on` and `/circuit [all]`) |
| `createOnionCmd()` | v3 onion creation start, live `<id>.onion` confirmation, waiting on port `7777` |
| `dialPeerCmd()` | Dial target over Tor SOCKS, TCP stream established, waiting for peer accept signal, session active |
| `performHandshake()` | 8-step trace: X25519 keygen → Ed25519 sign → 128B exchange → sig verify (`VALID`) → ECDH derived (hidden) → directional HKDF-SHA256 ciphers (hidden) → XChaCha20-Poly1305 init (nonce `24` bytes, padded framing) → SAS code, fingerprint, peer `.onion`, complete |
| `framing.go` (`SendFrame` / `ReadFrame`) | Sanitized `TX`/`RX` chat & file-control payload/padded/wire sizes (`512B` → `554B` wire) and `Poly1305 MAC valid` / rejected checks; `MsgTypeDummy` increments `cover TX:N RX:M` counters in the drawer header (zero line spam, zero plaintext) |
| Session lifecycle (`main.go`) | Vault create/unlock, identity rotation, safe `.onion` copy, SAS verification, key mismatch warning, accept/reject, and file transfer completion summaries |

---

## 5. Verification Status

- **Automated tests (`2026-12-27`, `#26`):** `go vet ./...`, `go test -v ./...` (`verbose_test.go` + `TestVerboseModeDoesNotLeakSessionKey`), Windows `go build -o veil.exe .`, and Linux cross-compile all pass.
- **Help text:** `.\veil.exe --help` documents `-v`, `Ctrl+L`, and `/verbose`.
- **Manual verification:** Ready for live two-terminal `.\veil.exe -v --listen` and mid-session `Ctrl+L` toggle testing.

---

## 6. Audit Observations (Status)

1. **Resolved (`2026-12-26`, M1) — Session key prefix removed from `-v` (`main.go:performHandshake`):** `-v` now emits `session key derived via SHA-256(ECDH secret) (key material not shown)` instead of printing 8 bytes of the live session key. Verified by `TestVerboseModeDoesNotLeakSessionKey`.
2. **Resolved (`2026-12-26`, M1; hardened `2026-12-28`, `#35`) — `GetInfo` scoped strictly to `circuit-status`:** `QueryCircuitLines` queries only `GetInfo("circuit-status")` (removing `GetInfo("address")` completely so `/circuit` / `-v` can never leak an apparent IP during screenshots or demos; verified by `TestQueryCircuitLinesOmitsApparentIP`).
3. **Tor binary maintenance:** Track [Tor Project Expert Bundle](https://www.torproject.org/download/tor/) advisories and verify Tor Project GPG signatures before replacing `tor.exe` (see [[Important Reminders & Follow-Ups]]).
