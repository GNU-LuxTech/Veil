---
authors: [Mattia]
date: 2026-12-26
time: "01:45"
tags: [veil, tui, bubbletea, architecture, decisions, spec]
status: active
---

Back to [[Project Summary]]. Related: [[Cryptography & Identity Architecture]], [[SAS Verification & TOFU Key Pinning]], [[Tor Integration & Verbose Diagnostics]], [[Ephemeral Group Rooms & Lobby Architecture]], [[Important Reminders & Follow-Ups]].

# TUI Architecture & Engineering Decisions

Veil uses a **hybrid CLI/TUI** built on Charm's Bubble Tea (`v1.3.10`), Bubbles (`v1.0.0`), and Lipgloss (`v1.1.0`) running in `tea.WithAltScreen()`. Launching with no arguments presents the splash screen and interactive menu; passing CLI flags fast-tracks straight into the target mode.

---

## 1. Bubble Tea State Machine (`internal/tui/model.go:AppState`)

All 16 states defined in `internal/tui/` (split cleanly across `styles.go`, `model.go`, `update.go`, `chat.go`, `room.go`, `message_ui.go`, `autocomplete.go`, `layout.go`, `view.go`, `commands.go`, `legal.go`, `support.go`, `feedback.go`, and `panic.go` in `#28`–`#41`):

| State | Purpose |
| :--- | :--- |
| `StateSplash` | Frameless 6-line ASCII `"VEIL"` banner (`#6124DF` bold + italic subtitle `"Ephemeral • Encrypted • Untraced"`), optional `--burner-mode` pill (`BURNER MODE · RAM-ONLY`), subtly pulsing (`700ms` `splashPulseTickMsg`) `"Press any key to start"` standby prompt, and a quiet bottom-pinned GPLv3 footer (`LicenseFooterLine`). Any non-global key consumes the press cleanly and transitions to `m.nextState`. |
| `StateCreatePassphrase` | Centered Veil Purple (`#6124DF`) `Create Vault` card (`Step 1/2` → `Step 2/2`) with nested masked input box, `[Ctrl+B]` Burner Mode bypass (`#36`), and bottom-pinned GPLv3 footer; generates Ed25519 keypair, encrypts with Argon2id + XChaCha20-Poly1305 (`vault.key` + `identity.key`). |
| `StateEnterPassphrase` | Centered Veil Purple `Unlock Vault` card with nested masked input box, `[Ctrl+B]` Burner Mode bypass (`#36`), inline error feedback, and bottom-pinned GPLv3 footer; unlocks existing `~/.veil/vault.key` + `identity.key` into RAM (`m.myIdentity` + `m.vaultIdentity`). |
| `StateChangePassphrase` | Implemented in M2 (`783da26`), centered in `#32`: 3-step `Change Passphrase` card (`Step 1/3`–`3/3`) via `--change-passphrase` or Main Menu (hidden in `--burner-mode`). Atomically re-wraps `vault.key` without rewriting identity or contacts. |
| `StateMainMenu` | Centered Veil Purple `Main Menu` card (`BURNER` badge in `--burner-mode`, bottom-pinned GPLv3 footer) with left-side width-safe single-codepoint emojis (`💬`, `👥`, `🔗`, `🔑`, `📜`, `💡`, `💜`) on modern terminals — auto-falling back to 1-cell tinted Unicode glyphs (`●`, `◆`, `→`, `■`, `§`, `▲`, `♥`) on legacy Windows `conhost.exe` / `TERM=dumb|linux` / `VEIL_NO_EMOJI=1` — and a subtle group divider separating Session actions (**Host a Chat (Listen)**, **Host a Room (Lobby)** `#40`, **Join a Chat (Connect)**) from Vault & Info (**Change Master Passphrase**, **License**, **Feedback**, **Support Veil**). |
| `StateInputAddress` | Centered Veil Purple `Join a Chat` card (`~68` cols) containing nested `Saved Contacts` list (bounded height, `shortOnion()` descriptions) and `.onion` address input box toggled via `Tab` (`#6124DF` active vs `241` dim), plus a centered `Save Contact` overlay on `Ctrl+S`. |
| `StateSessionOptions` | Centered Veil Purple pre-launch modal (`#36`, extended in `#40`) shown on **Host** (`Main Menu → Session Options → Host`), **Host a Room (Lobby)** (`Main Menu → Host Room Options`), and after picking a target on **Join** (`Main Menu → Join → Session Options → Connect`). Lets interactive users toggle `[ ] Verbose (-v)`, `[ ] Auto-Accept`, and `[ ] Burner` (locked ON if already in global burner mode) with `←/→`, `Space`, `Enter`, `Esc`. In **Host Room Options** mode, adds two additional `Tab`-focusable rows: `Max Participants` (`< 2–8 >`) and an optional masked `Room Passcode` (verified inside AEAD via `VEIL-ROOM-KNOCK-v1`). |
| `StateLoading` | Spinner + status text while bootstrapping Tor, creating the onion service (backed by a single-goroutine `onionGate` accept loop in `#38` that answers extra 1:1 callers with `protocol.BusySentinel` `"VEIL-BUSY-v1"`, or a multi-peer `room.Hub` in `#40` that answers full/locked callers with `protocol.FullSentinel` `"VEIL-FULL-v1"`), or dialing/handshaking a peer. On host wait (`m.isServer && m.onion != nil`), pressing `c` safely copies the `.onion` address with Windows anti-history & anti-cloud clipboard flags. Pressing `Esc` cancels cleanly back to `StateMainMenu` (closing any late async startup handles). |
| `StatePrompt` | 1:1 Listener acceptance gate (`INCOMING CONNECTION FROM: <peer> — Accept? [y/n]`). Sends AEAD `protocol.SendSessionDecision` (`accepted: true/false`, upgraded from raw 1-byte `0x01`/`0x00` in `#40`) and releases `m.gate` on rejection while keeping extra concurrent callers rejected with `"Host is busy"` (`#38`). |
| `StateRoomKnock` | Centered Veil Purple masked passcode card (`#40`, `LOCKED LOBBY` badge) automatically shown to Guests when a dialed host advertises `ModeRoom` with `knock_required: true` inside AEAD `SessionHello`. Hashes the entered passcode client-side (`VEIL-ROOM-KNOCK-v1`), submits it inside AEAD `MsgTypeRoomKnock`, and cancels cleanly to `StateMainMenu` on `Esc`. |
| `StateKeyMismatchWarning` | Hard security warning when a peer's (or room host's) Ed25519 public key differs from the pinned `PubKey` in `contacts.json`. Defaults to abort (`[y/N]`). |
| `StateChat` | Framed 3-box Lipgloss layout (`#27`, extended in `#40`): top Chat Box (`#4A3A7A` passive / `#6124DF` focused) with internal `Veil` + peer header (or `ROOM (N/M)`, Host label, `[LOCKED]`, `[N PENDING — /who]` in group rooms), subtle `───` divider, right-aligned `[/exit] [/help] [F12] panic` (or `[/who] [/exit] [/help] [F12] panic`) hint, centered responsive session welcome banner (Veil ASCII logo + quiet `/support` notice, dynamically re-centered on resize, compact fallback on cramped `80×24` + `-v` terminals, suppressed by `--quiet`, cleared by `/clear`), and soft-wrapped scrollable `viewport` (`chatAutoTail`); compact 3-row middle Input Box (`> ` prompt, `1` inner line); optional bottom Diagnostics Box. `Tab`/`Shift+Tab` cycles `Input → Chat → Diagnostics` (`Esc` returns to `Input`). Interactive SAS modal overlays centered on top (displaying pairwise `VEIL-SAS-v1` for 1:1/Host or deterministic `VEIL-ID-FP-v1` for fellow room guests). |
| `StateFatalError` | Red-bordered (`196`) framed session box displaying fatal error details above the optional Diagnostics drawer; `Esc` closes Tor and returns to `StateMainMenu`. |
| `StateLicense` | Framed, scrollable GPLv3 license, redistribution summary, §15–16 warranty disclaimer, and `contact@gnuluxtech.com` viewer reachable from Main Menu's `License` item (`Esc`/`q`/`Enter` returns to menu). |
| `StateSupport` | Framed, scrollable voluntary support viewer reachable from Main Menu's `Support Veil` item showing GitHub Sponsors, Monero (`XMR`), Bitcoin (`BTC`), and Lightning (`gnuluxtech@cake.cash`) with `[1]`–`[4]` safe Win+V-excluded copy hotkeys (`Esc`/`q`/`Enter` returns to menu). |
| `StateFeedback` | Centered 3-step guided Feedback wizard (`#37`, Main Menu → `Feedback`): Step `1/3` category (`Bug Report`, `Feature / Idea`, `Security Notice`), Step `2/3` Title + Details + optional sanitized env toggle (`OS/arch/Go` only), Step `3/3` pre-filled GitHub Issue / `mailto:contact@gnuluxtech.com` behind an explicit outside-Tor `[y/N]` gate (Security Notices block public GitHub) plus offline Win+V-excluded safe copy. |

### Hybrid CLI Flag Routing (`cmd/veil/main.go:main`)

| Flag | Behavior |
| :--- | :--- |
| `--listen` | Fast-tracks to 1:1 host mode (skips splash & main menu; still prompts passphrase unless `--burner-mode`). |
| `--room` | Fast-tracks to Ephemeral Group Room Host mode (`2–8` participants, skips splash & main menu; prompts passphrase unless `--burner-mode`). |
| `--max-peers <2-8>` | Sets the maximum participant cap (including Host, default `8`) when using `--room`. |
| `--connect <address>` | Fast-tracks to dial mode (auto-detects 1:1 vs. Group Room via AEAD `SessionHello`; skips splash & main menu; prompts passphrase unless `--burner-mode`). |
| `--burner-mode` | Generates a random RAM-only Ed25519 keypair, skips `identity.key` read/write and passphrase screens. |
| `--auto-accept` | Auto-accepts incoming connections and file offers from **saved contacts only** (`m.peerNick != ""`). |
| `--auto-lock <dur>` | Overrides the secure-by-default `5m` idle auto-lock timeout (`>= 30s`, or `off` to disable; active on `StateChat`/`StatePrompt`/`StateKeyMismatchWarning`, skipped during `StateLoading` wait screens). |
| `--quiet` | Suppresses `StateSplash` on interactive launches. |
| `--change-passphrase` | Fast-tracks directly to `StateChangePassphrase` (skips splash & main menu) to re-wrap `vault.key` atomically. |
| `-v` | Opens the bottom Split Diagnostics Drawer on launch (RAM-only 500-line ring buffer via `internal/diag`; `Ctrl+L` hides/shows drawer while active, `/verbose on \| off` controls live mode). Independent of `--quiet`. |
| `--license` | Prints the GNU GPLv3 notice, redistribution conditions, §15–16 warranty disclaimer, and `contact@gnuluxtech.com`, then exits. |
| `--warranty` | Prints the GPLv3 §15–16 Disclaimer of Warranty and Limitation of Liability, then exits. |
| `--feedback` | Prints bug report, feature idea, and private security disclosure channels (zero central telemetry), then exits. |
| `--support` | Prints voluntary support & donation channels (GitHub Sponsors, XMR, BTC, Lightning), then exits. |
| `--help`, `-h` | Prints styled CLI flag and in-chat command reference. |

---

## 2. Splash Screen Design (`a80602f`, upgraded `2026-12-27`)

- **Why inside Bubble Tea:** Rather than calling `fmt.Println` before `tea.NewProgram`, rendering the ASCII banner as `StateSplash` keeps it inside the exact same Lipgloss/Bubble Tea rendering pipeline with exact terminal row budgeting.
- **Standby behavior & visual layout:** Remains cleanly frameless on standby with a `700ms` pulsing `"Press any key to start"` prompt (`splashPulseTickMsg`), an optional `BURNER MODE · RAM-ONLY` badge when launched with `--burner-mode`, and a quiet bottom-pinned `LicenseFooterLine` footer. Any non-global `tea.KeyMsg` is consumed cleanly on `StateSplash` (preventing accidental leaks into passphrase inputs or menu activation) and advances to `m.nextState`, while `Ctrl+C` and `F12` continue to quit/panic globally.
- **Where shown:** Interactive launches (`shouldShowSplash(cfg)`: plain `.\veil.exe`, double-clicked `.exe`, `--burner-mode`, `-v`, `--auto-accept`).
- **Where skipped:** Automatically skipped on targeted CLI modes (`--listen`, `--connect`, `--change-passphrase`) and suppressible outright via `--quiet`.

---

## 3. Join Screen & Contact Management (`StateInputAddress`)

Introduced in `fe82fcd` (`2026-07-31`), expanded with CRUD shortcuts in `1533b75` (`2026-08-14`), and unified into the centered Veil Purple card layout in `#32` (`2026-12-27`):

- Rendered inside a centered `Join a Chat` card (`~68` cols max, clamped for narrow terminals) above the quiet bottom-pinned GPLv3 footer, matching the `#27` / `#32` pre-session visual flow.
- When saved contacts exist, focus defaults to the nested `Saved Contacts` list (`joinFocusList = true`, `.onion` `textinput` blurred), with `shortOnion()` descriptions so `(verified)` / `(unverified)` badges never clip.
- `Tab` switches focus between the nested `Saved Contacts` box (`#6124DF` active / `241` dim) and the `.onion` address input box (properly focusing/blurring `textinput`).
- `Ctrl+D` (contacts list focused) deletes the selected contact immediately via `RemoveContact` and returns focus to `.onion` input if the list becomes empty.
- `Ctrl+S` (address input focused) swaps cleanly to a centered `Save Contact` card overlay (`joinSavingContact = true`) to save the pasted `.onion` address locally (or RAM-only in `--burner-mode`).
- Inline verification badges (`✓` + `(verified)` vs. `(unverified)`) were added in `c73bbec`.

---

## 4. In-Session File Transfer (`/send`, `/accept`, `/reject`)

Implemented in `c6e539c` (`2026-08-14`), reusing the active encrypted AEAD stream:

1. **Offer:** Sender runs `/send <path>` → stats file, sends `MsgTypeFileOffer` JSON `{name, size}`.
2. **Decision:** Receiver replies with `/accept` or `/reject` (or auto-accepts if `--auto-accept` and `m.peerNick != ""`) → sends `MsgTypeFileResponse` (`0x01` / `0x00`).
3. **Streaming:** Sender streams `32768`-byte (`32 KiB`) chunks via `sendFileChunksCmd` over `MsgTypeFileChunk`.
4. **Progress UI (`internal/tui/message_ui.go`):** Framed Veil Purple mini transfer card (Option 1B) with embedded `↑`/`↓` filename header, TrueColor linear-RGB purple gradient `━`/`─` bar (`#6124DF` → `#C084FC` → `#E879F9`), percentage, ETA (`MM:SS`), bytes transferred/total, throughput (`formatSize`/s), and `32 KiB AEAD` badge; updates in-place at `ProgressMsgIdx` and collapses to a single-line completion notice when finished.
5. **Chat & System Message Boxes (`internal/tui/message_ui.go`):** Human chat messages in 1:1 sessions and group rooms render inside compact auto-fit left-aligned rounded boxes (Option 2A, capped at `74` cols for ultrawide readability) with sender name + local RAM-only `HH:MM` timestamp in the top border (`YOU` in teal/mint, deterministic 6-color palette for room peers, alert red on key mismatch). Single-line system notices render inside semantic-colored rounded boxes (`System` / `Notice` / `Alert`), and multi-line command outputs (`/help`, `/license`, `/support`, `/feedback`, `/who`, `/circuit`) render inside titled rounded boxes — all rendered dynamically via `msgMeta` inside `refreshChatViewport()` so every box re-wraps and re-frames cleanly on live terminal resize.
5. **Destination:** Receiver validates the offered filename with `sanitizeDownloadName()` (`filepath.Base`, rejects empty, `.`, `..`, `/`, `\`, `:`, and null bytes) before saving accepted files to `~/Downloads/<safeName>`. Unsafe filenames are rejected with `MsgTypeFileResponse` (`0x00`) and a security warning in chat *(resolved `2026-12-26`, M1; covered by `TestSanitizeDownloadName`)*.

---

## 5. In-Chat Slash Commands & Fallback Naming

| Command | Status | Effect |
| :--- | :--- | :--- |
| `/help` | Implemented | Lists available in-session commands |
| `/feedback` | Implemented | Prints local bug report, feature idea & private security disclosure channels (directing users to Main Menu → `Feedback` for the guided builder) |
| `/clear [diag \| all]` | Implemented | Clears local Chat Box (`/clear`), `-v` diagnostics log buffer (`/clear diag`), or both (`/clear all`) without notifying the peer; re-anchors any live file transfer bar at index `0` |
| `/sas [peer]`, `/verify [peer]` | Implemented | Opens interactive NATO SAS modal (`VEIL-SAS-v1` for 1:1/Host; `VEIL-ID-FP-v1` identity fingerprint for fellow room guests) |
| `/who` | Implemented | *(Group Rooms)* Lists active room members (nickname, short `.onion`, fingerprint, TOFU status) and pending Host lobby requests |
| `/admit <peer \| all>` | Implemented | *(Group Room Host)* Admits a waiting guest (by nickname or `.onion` prefix) or all pending guests into the room |
| `/deny <peer>` | Implemented | *(Group Room Host)* Rejects a waiting guest from the lobby via AEAD `SessionDecision(false)` |
| `/kick <peer>` | Implemented | *(Group Room Host)* Disconnects an active participant and broadcasts a Host-signed `kicked` roster update |
| `/lock`, `/unlock` | Implemented | *(Group Room Host)* Locks/unlocks the lobby so new callers receive immediate `VEIL-FULL-v1` rejection |
| `/verbose on \| off` | Implemented | Explicitly turns live verbose diagnostics ON (opens drawer + refreshes Tor hops, never closes it) or OFF (closes drawer); bare `/verbose` prints usage locally. `Ctrl+L` strictly hides/shows the drawer container while active; `Tab` focuses drawer in chat. |
| `/circuit [all]` | Implemented | Read-only compact 1-line Tor circuit snapshot prioritizing active `HS_*_REND`/`HS_SERVICE_INTRO` circuits + 1-line background summary (`all` dumps every built circuit) without altering verbose or drawer state |
| `/copy` | Implemented | Copies own `.onion` address (or hosted/joined room `.onion`) safely (Windows `CanIncludeInClipboardHistory=0`, `CanUploadToCloudClipboard=0`, `ExcludeClipboardContentFromMonitorProcessing`) |
| `/copy peer` | Implemented | Copies active 1:1 peer's `.onion` address safely with the same privacy flags |
| `/add <name>` / `/add <peer> <name>` | Implemented | Saves current 1:1 peer (or targeted room member) with pinned Ed25519 `PubKey` to encrypted `contacts.json` |
| `/remove <name>` | Implemented | Removes contact by nickname |
| `/send <path>` | Implemented | Sends encrypted file offer to 1:1 peer (in group rooms, prints `"File transfers in group rooms coming soon — use 1:1 mode for /send."`) |
| `/accept` | Implemented | Accepts pending incoming file offer |
| `/reject` | Implemented | Rejects pending incoming file offer |
| `/autolock <dur \| off>` | Implemented | Configures or disables idle auto-lock (`default 5m`, minimum `30s`), engaging the `F10` Privacy Curtain after inactivity (status shown in the opening chat welcome banner) |
| `/bell [on \| off]` | Implemented | Toggles the taskbar-only ASCII terminal bell (`\a`, zero OS notification leaks; ON by default; silent on non-TTY) triggered on incoming connections, lobby knocks, file offers, and chat messages |
| `→` *(inline `/` hint)* | Implemented | Live context-aware slash-command suggestions & argument syntax rendered in the Input Box top border (0 extra vertical rows); pressing `→` at end-of-line completes without colliding with `Tab` focus cycling |
| `/exit` | Implemented | Cleanly closes the active 1:1 chat or group room (sending `MsgTypeRoomClosed` when Host), shuts down session Tor, scrubs chat state from RAM, restores vault identity, and returns to `StateMainMenu` |
| `F10` *(Privacy Curtain)* | Implemented | Instantly locks active session screens (`StateLoading`, `StatePrompt`, `StateKeyMismatchWarning`, `StateRoomKnock`, `StateChat`) behind a `72`-col centered Privacy Curtain card without disconnecting Tor: vault-backed sessions require master passphrase verification via `vault.Unlock()` (Argon2id + constant-time `rootKey` check, zero password cached in RAM, `F10` cannot bypass; `3` failed non-empty attempts trigger silent `/panic` wipe while preserving encrypted `~/.veil/`); global `--burner-mode` falls back to instant `F10` toggle. Incoming messages stay buffered in RAM and `F12` panic / `Ctrl+C` remain live |
| *(Passive on join)* | Implemented | One-shot read-only Windows process check (`internal/screen`, `CreateToolhelp32Snapshot`) on entering `StateChat` surfaces an amber `Notice` box if known screen-capture, overlay (Discord, Xbox Game Bar, NVIDIA Overlay, AMD ReLive), or remote-desktop software is running |
| `/panic` (`F12`) | Implemented | Silent best-effort RAM wipe, empties active clipboard + unpinned `Win+V` history (Windows), kills Tor, clears scrollback & exits immediately (preserves `~/.veil/`) |
| `/nuke` | Implemented | Replaces `/panic --shred` (`#34`, triggers immediately): wipes RAM/clipboard & kills Tor synchronously, exits AltScreen, shreds `~/.veil/` in the background via `ShredVeilDirWithProgress` while playing the centered `internal/skull` binary-matrix skull & live `[✓]` destruction feed, laughs once shredding finishes, auto-clears scrollback, closes parent interactive shell (best-effort) & exits |
| `/clip`, `/whoami`, `/whois`, `/disconnect` | Early spec only | Listed in original July 2026 `VEIL_PROJECT.md` design draft; not implemented (use `/exit` to return to Main Menu, `Ctrl+C` to quit) |

- **`peerDisplayName()` fallback (Aug 6 fix):** Returns `m.peerNick` when known, otherwise `"PEER"`, preventing blank or broken sender labels prior to saving a contact.

---

## 6. Architectural Decision Records (ADRs)

1. **ADR-1 — Encrypted Persistent Identity + `--burner-mode` (`2026-08-06`–`07`, `1952cce`):** Kept static `.onion` identities usable with saved contacts without sacrificing forward secrecy or offering weaker security at rest (see [[Cryptography & Identity Architecture]]).
2. **ADR-2 — Drop Opt-In Local Session Transcripts (`2026-08-14`, `1c4e782`):** Explicitly removed the planned opt-in transcript feature from the roadmap to uphold strict zero-disk-persistence for message contents.
3. **ADR-3 — GPLv3 + Separate Trademark Policy (`2026-07-13`, `ce5cb9d`):** Publicly auditable GPLv3 source code ([[LICENSE]]) paired with [[TRADEMARK]] so anyone can audit/fork the code while preventing confusing commercial re-brands using the Veil name or logo.
4. **ADR-4 — Single-Binary Windows Distribution via `go:embed` (`2026-07-18`, `4af6f7b`, `84e8dba`, `8835eba`):** Bundles `tor.exe` and Windows `.syso` icons (`386` and `amd64`) directly into `veil.exe` for zero-setup portability.
5. **ADR-5 — RAM-Only Split Diagnostics Drawer (`2026-09-21`, upgraded `2026-12-27` in `#26`):** Routes `-v` diagnostics through `verboseHub` (`verbose.go`) into a bottom Lipgloss drawer across session screens (zero alt-screen overwrite on interactive TTYs, zero disk logs, wiped on `/panic` & `Ctrl+C`, mirrors to `os.Stderr` only outside `p.Run()` or when stderr is redirected/piped).

---

## 7. Notable Bug History & Current Gaps

- **Fixed (`2026-09`):** Launching `veil.exe` directly (double-clicking instead of terminal) showed the splash screen, but choosing Host left the screen black after `"Starting Tor daemon (may take 30-60s)..."`. Resolved and verified working both via double-click and terminal invocation prior to `-v` work.
- **Historical panic screenshot (`2026-08-23`):** Early `.\veil.exe --listen` session experienced `Error: program was killed: program experienced a panic` during SAS/TOFU iteration (artifact preserved in conversation storage; resolved before `c73bbec` / subsequent testing).
- **Resolved (`2026-12-26`, M2):** `--change-passphrase` and `StateChangePassphrase` are now fully wired via both CLI flag and Main Menu.
- **Fixed (`2026-12-28`, `#38`) & Extended (`#40`):** Previously, a second peer dialing a host that was already in a prompt, key-mismatch warning, or active 1:1 session hung silently in the OS TCP backlog because `onion.Accept()` was only invoked once. Replaced single-call accept with `onionGate` (`internal/tui/commands.go`) and a 12-byte `protocol.BusySentinel` (`"VEIL-BUSY-v1"`, zero crypto CPU cost, TCP `CloseWrite` + bounded drain) so extra callers immediately receive a clean `"Host is busy"` error screen. Multi-peer ephemeral group rooms (`room.Hub`, `VEIL-FULL-v1`, `StateRoomKnock`) are now implemented in `#40` — see [[Ephemeral Group Rooms & Lobby Architecture]].
