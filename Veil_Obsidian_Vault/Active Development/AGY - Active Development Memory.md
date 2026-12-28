---
authors: [Mattia]
date: 2026-12-24
time: "02:28"
tags: [agy, memory, active-development, work-log, changelog, veil]
status: active
---

Back to [[Project Summary]]. Related: [[AGY - Instructions]], [[AGY - Memory]].

# AGY — Active Development Memory

## 1. Structure & Usage Convention

This log tracks **active code and engineering changes** for `GNU-LuxTech/Veil`: Go source files (`main.go`, `crypto.go`, `contacts.go`), Bubble Tea TUI updates, cryptographic protocol work, Tor/`bine` integration, Windows resource/binary builds, bug fixes, and test suites.

Vault structure, governance rules, documentation sync, release notes, and reminders belong in [[AGY - Memory]] — never duplicate entries across both logs.

Entries follow the 5-tier reverse-chronological hierarchy defined in [[AGY - Instructions]] Section 2.3 (`Year` → `Month` → `Week ceil(day / 7)` → `Day` → `Entry`), newest first. Per Rule 9, record results for `go vet ./...`, `go build ./...`, and `go test ./...` whenever Go code changes.

### Template B
```markdown
> > > [!note]- `HH:mm` — <Concise Title>
> > > - **Category:** Feature / Bug Fix / Crypto / Tor / TUI / Build / Refactor / Security
> > > - **Summary:** <1–2 sentence overview of what changed and why.>
> > > - **Affected Files:**
> > >   - `path/to/file.go` — <what changed>
> > > - **Verification:**
> > >   - `go vet ./...` — <result>
> > >   - `go build ./...` — <result>
> > >   - `go test ./...` — <result>
> > > - **Security / Disclaimer Impact:** <Confirm whether crypto, Tor behavior, or the unaudited disclaimer changed.>
> > > - **Follow-Ups:** <none, or concrete next items>
```

---

## 2. Active Development Log (Newest First)

> [!info] Historical Backfill Notice
> Entries from July–September 2026 were reconstructed on `2026-12-26` from `Veil_App` Git history (`e1362ad`–`a80602f`), uncommitted working-tree code (`main.go`), conversation summary, and saved artifacts. Per-commit automated `go vet` / `go test` outputs were not recorded at the time of those historical commits.

### 2026
#### December
> [!example]- **Week 4** · 3 days · 28 entries
> > [!abstract]- `2026-12-28` · **14 entries**
> > > [!note]- `23:33` — Implemented `#41`: Idle Auto-Lock (`--auto-lock`/`/autolock`), Taskbar-Only `/bell` & Inline Slash-Command Completion
> > > - **Category:** Feature / UX / OPSEC / TUI
> > > - **Summary:** Added three `v1.0.0-Alpha.6` finishing touches tracked under `#41` (and logged `#42` in backlog for `/ping` Tor RTT): (1) Idle Auto-Lock (`--auto-lock <dur>` CLI flag + `/autolock <dur|off>` in-chat, secure-by-default **`5m`** overridable down to `30s` or `off`, skipped on `StateLoading` wait screens, surfaced cleanly inside the centered chat welcome banner) automatically engaging the passphrase-locked `F10` Privacy Curtain; (2) Taskbar-Only Terminal Bell (`/bell on|off`, ON by default, emitting TTY-guarded ASCII `\a` with zero OS Notification Center leaks on incoming connections, lobby knocks, room admission, file offers, and chat messages); and (3) Zero-extra-row Inline Slash-Command Hint & Completion (`internal/tui/autocomplete.go`), rendering context-aware command matches & live argument syntax directly in the Input Box top border while typing `/...` with `→` end-of-line completion (preserving `Tab` 3-box focus cycling).
> > > - **Affected Files:**
> > >   - `internal/tui/autocomplete.go` *(new)* — Full context-aware slash-command catalog (1:1 / Room Guest / Room Host), prefix & exact-command matching, top-border hint formatter, and completion engine.
> > >   - `cmd/veil/main.go`, `internal/tui/{model,commands,update,chat,room,layout}.go` — Wired `--auto-lock`, `ParseAutoLockDuration`, `autoLockTickCmd`, `engagePrivacyCurtain()`, `ringBellFunc`/`triggerBell()`, `/autolock`, `/bell`, `→` completion, and Input Box top-border hint rendering.
> > >   - `internal/tui/tui_layout_test.go` — Added `TestIdleAutoLockEngagesPrivacyCurtain`, `TestTaskbarBellTriggersAndToggles`, and `TestInlineSlashCommandHintAndRightArrowCompletion`.
> > >   - `README.md`, `Master Hubs & Overview/{README.md,Project Summary.md}`, `Core Technical Specifications/TUI Architecture & Engineering Decisions.md` — Synced `--auto-lock`, `/autolock`, `/bell`, inline `/` completion (`#41`), and `#42` (`/ping` backlog).
> > > - **Verification:**
> > >   - `go vet ./...`, `go test ./...` (all 11 packages including all 3 new `#41` test suites), `go build -o veil.exe ./cmd/veil`, and Linux `amd64` cross-compile — All passed (`exit 0`).
> > > - **Security / Disclaimer Impact:** Idle auto-lock reuses Argon2id `vault.Unlock()` + 3-try silent `/panic` without caching passphrases; terminal bell emits only ASCII `\a` (zero plaintext OS notification leaks). Experimental/unaudited disclaimer unchanged.
> > > - **Follow-Ups:** Live-test `/autolock`, `/bell`, and `/...` + `→` completion in `.\veil.exe`, then commit locally or push (`Closes #41`) and cut `v1.0.0-Alpha.6`.
> > > [!note]- `23:03` — Spaced Triple Alert Icons (`⚠  ⚠  ⚠`) Across Canary Alert & Key Mismatch Warnings
> > > - **Category:** Polish / TUI
> > > - **Summary:** Fixed visually overlapping `⚠⚠⚠` glyphs in Windows Terminal on the startup Canary alert (`cmd/veil/main.go`) and key-mismatch warnings (`internal/tui/view.go`, `internal/tui/room.go`) by spacing each `⚠` icon (`⚠  ⚠  ⚠`), padding between the icons and message text, and mirroring `⚠  ⚠  ⚠` symmetrically at the end of the banner.
> > > - **Affected Files:**
> > >   - `cmd/veil/main.go`, `internal/tui/view.go`, `internal/tui/room.go` — Updated triple-warning banners to symmetric `⚠  ⚠  ⚠   ...   ⚠  ⚠  ⚠` spacing.
> > > - **Verification:**
> > >   - `go vet ./...`, `go test ./...` (all 11 packages), `go build -o veil.exe ./cmd/veil`, and Linux `amd64` cross-compile — All passed (`exit 0`).
> > > - **Security / Disclaimer Impact:** Visual formatting only; canary verification, cryptography, and experimental/unaudited disclaimer unchanged.
> > > - **Follow-Ups:** Live-check Canary alert spacing in `.\veil.exe` and commit locally or push on Mattia's approval.
> > > [!note]- `22:28` — Added Passphrase-Locked `F10` Privacy Curtain & Passive Capture-Software Notice (`internal/screen`)
> > > - **Category:** Feature / OPSEC / TUI
> > > - **Summary:** Added an instant `F10` Privacy Curtain lock (`72`-col card) across active session screens (`StateLoading`, `StatePrompt`, `StateKeyMismatchWarning`, `StateRoomKnock`, `StateChat`) that hides all peer/chat/diagnostic details behind a centered card while keeping Tor connected and incoming messages buffered in RAM: vault-backed sessions require master passphrase verification via Argon2id `vault.Unlock()` + constant-time `rootKey` comparison (zero passphrase cached in RAM; `F10` cannot bypass; `3` failed non-empty attempts trigger silent `executePanic()` RAM/Tor/clipboard/scrollback wipe while preserving encrypted `~/.veil/`), while global `--burner-mode` falls back cleanly to instant `F10` hide/resume, with `F12` panic & `Ctrl+C` always live. Also added the new `internal/screen/` package using read-only Win32 `CreateToolhelp32Snapshot` (zero admin rights, zero injection, non-Windows stub) to run a one-shot passive check upon entering any 1:1 chat or group room and surface a bulleted amber `Notice` box when known capture, overlay (Discord, Xbox Game Bar, NVIDIA Overlay, AMD ReLive), screen-sharing, or remote-desktop tools are running.
> > > - **Affected Files:**
> > >   - `internal/screen/{detector.go,detector_windows.go,detector_other.go,detector_test.go}` *(new package)* — Curated capture/overlay/remote-desktop catalog, deduplicated matcher, Windows `CreateToolhelp32Snapshot` implementation, non-Windows stub, and unit tests.
> > >   - `internal/tui/{model,commands,message_ui,update,room,chat,view,layout,panic,tui_layout_test}.go`, `cmd/veil/main.go` — Wired passphrase-locked `F10` Privacy Curtain (`curtainPassInput` + `vault.Unlock()` + burner fallback), `checkCaptureSoftwareCmd()` on all 6 session entry points, bulleted amber `Notice` rendering, adaptive `[F10] lock`/`hide` header hints, `/help`/`--help`, and unit tests (`TestF10PrivacyCurtainHidesSessionSwallowsKeysAndResumes`, `TestPassiveCaptureSoftwareNoticeRenderedInNoticeBox`).
> > >   - `README.md`, `Master Hubs & Overview/{README.md,Project Summary.md}`, `Core Technical Specifications/TUI Architecture & Engineering Decisions.md` — Synced passphrase-locked `F10` Privacy Curtain, passive capture notice, `internal/screen/` layout, and future `cmd/veil-gui/` (`WDA_EXCLUDEFROMCAPTURE`) roadmap note.
> > > - **Verification:**
> > >   - `go vet ./...` — Passed (`exit 0`).
> > >   - `go test ./...` — Passed across all 11 internal packages including real Argon2id vault lock/unlock tests in `TestF10PrivacyCurtainHidesSessionSwallowsKeysAndResumes`.
> > >   - `go build -o veil.exe ./cmd/veil` & Linux `amd64` cross-compile — Both passed (`exit 0`).
> > > - **Security / Disclaimer Impact:** Strictly read-only OS process enumeration matching only known capture/remote executables (unmatched processes never stored or logged); `F10` lock verifies against `~/.veil/vault.key` without caching plaintext passphrases in RAM and wipes temporary buffers via `crypto.WipeBytes`. Experimental/unaudited disclaimer unchanged.
> > > - **Follow-Ups:** Live-test `F10` passphrase lock and bulleted capture notice in `.\veil.exe`, then commit locally or push on Mattia's approval.
> > > [!note]- `21:42` — Upgraded `/send` Progress UI to Framed Purple Gradient Card (1B) & Chat/System Messages to Live-Resize Rounded Boxes (2A)
> > > - **Category:** Polish / UX / TUI
> > > - **Summary:** Built Option 1B (framed Veil Purple mini transfer card with embedded `↑`/`↓` filename header, TrueColor `#6124DF`→`#C084FC`→`#E879F9` heavy `━`/`─` gradient bar on visible `#5A5078` track, `%`, ETA, throughput, and `32 KiB AEAD` badge that collapses into a boxed completion notice) and Option 2A (compact auto-fit left-aligned rounded boxes rendered dynamically via `msgMeta` in `refreshChatViewport()` so every box re-wraps cleanly on live terminal resize): human messages (`YOU` teal/mint, deterministic 6-color room peer tints, red mismatch alert, local RAM-only `HH:MM` timestamp), semantic single-line system boxes (`System` / `Notice` / `Alert`), and titled multi-line command boxes (`/help`, `/license`, `/support`, `/feedback`, `/who`, `/circuit`).
> > > - **Affected Files:**
> > >   - `internal/tui/message_ui.go` *(new)* — Added `chatBoxMeta`, `trimRightPad()`, `systemMetaFor()`, `renderPurpleGradientBar()`, `renderProgressCard()`, `renderTitledRoundedBox()`, `renderChatMessageBox()`, `renderSystemBox()`, `appendMessageEntry()`, `setMessageEntry()`, and `appendChatMessage()`.
> > >   - `internal/tui/model.go`, `layout.go`, `view.go`, `commands.go`, `chat.go`, `room.go`, `update.go`, `panic.go` — Wired `msgMeta` live rendering, boxed single-line & multi-line system outputs, framed transfer cards, and cleanup hooks.
> > >   - `internal/tui/tui_layout_test.go` — Added `TestFramedTransferProgressCard1B` and `TestRoundedChatMessageBoxes2A` asserting compact auto-fit widths (`"test" < 25` cols), uniform row widths, boxed system/command notices, and live `120×34 → 80×24` resize.
> > >   - `Veil_Obsidian_Vault/Core Technical Specifications/TUI Architecture & Engineering Decisions.md` — Documented `message_ui.go`, Option 1B progress card, and live-resize Option 2A chat & system boxes.
> > > - **Verification:**
> > >   - `go vet ./...` — Passed (`exit 0`).
> > >   - `go test ./...` — Passed across all 10 internal packages including `TestFramedTransferProgressCard1B` and `TestRoundedChatMessageBoxes2A`.
> > >   - `go build -o veil.exe ./cmd/veil` & Linux `amd64` cross-compile — Both passed (`exit 0`).
> > > - **Security / Disclaimer Impact:** Local `HH:MM` timestamps are RAM-only and never transmitted over the wire (no clock-skew metadata leak); cryptography and experimental/unaudited disclaimer unchanged.
> > > - **Follow-Ups:** Live-test boxed chat/system messages and transfer card in `.\veil.exe`, then commit locally or push on Mattia's approval.
> > > [!note]- `21:08` — Added Centered Responsive Chat Welcome Banner, Centered Session Status Lines & Host SAS Parity
> > > - **Category:** Polish / UX / TUI
> > > - **Summary:** Added a centered session welcome banner (`showChatBanner`, `chatBannerLines`, `appendBannerLine`, `renderChatWelcomeBanner`) rendered dynamically at the top of newly opened 1:1 chats and group rooms: displays the Veil Purple ASCII mark, subtitle, quiet mission-first GPLv3 + future-audit `/support` note, a wider `74`-col centered divider, and all opening session status lines (connection notice, NATO SAS/fingerprint, room address/moderation hints) centered directly underneath. Added NATO SAS / `VERIFIED` parity on manual Host `y` acceptance (`StatePrompt`), compact 2-line fallback on cramped `80×24` + `-v` terminals, `--quiet` suppression of the ASCII/support art while preserving opening status lines, and full scrub on `/clear`, `/exit`, and `/panic`.
> > > - **Affected Files:**
> > >   - `internal/tui/model.go`, `view.go`, `layout.go`, `update.go`, `room.go`, `chat.go`, `panic.go` — Added `showChatBanner`/`chatBannerLines`, `appendBannerLine()`, centered `renderChatWelcomeBanner()`, Host `StatePrompt` SAS/verified parity, and cleanup hooks across `/clear`, `/exit`, and `/panic`.
> > >   - `internal/tui/tui_layout_test.go` — Added `TestCenteredChatWelcomeBannerResponsiveQuietAndClear` asserting centered logo + centered status lines, tight `80×24` fallback, `--quiet` status preservation, and `/clear` dismissal.
> > >   - `Veil_Obsidian_Vault/Core Technical Specifications/TUI Architecture & Engineering Decisions.md` — Synced `StateChat` description.
> > > - **Verification:**
> > >   - `go vet ./...` — Passed (`exit 0`).
> > >   - `go test ./...` — Passed across all 10 internal packages including `TestCenteredChatWelcomeBannerResponsiveQuietAndClear`.
> > >   - `go build -o veil.exe ./cmd/veil` & Linux `amd64` cross-compile — Both passed (`exit 0`).
> > > - **Security / Disclaimer Impact:** TUI visual polish only; cryptography, Tor routing, and experimental/unaudited disclaimer unchanged.
> > > - **Follow-Ups:** Live-check centered welcome banner & Host/Caller SAS parity in `.\veil.exe`, then commit locally or push on Mattia's approval.
> > > [!note]- `20:54` — Added Chat Command Block Spacing & Clean `/exit` + `Esc` Return to Main Menu
> > > - **Category:** Polish / UX / TUI
> > > - **Summary:** Fixed cramped back-to-back multi-line slash command output in the Chat Box (`/help`, `/license`, `/support`, `/feedback`, `/who`, `/circuit`) by adding `appendSystemBlock()` with crisp first-line headers and single blank-line padding above/below (never double-blanking consecutive blocks while keeping normal chat messages compact). Also added clean session teardown back to `StateMainMenu` via `/exit` from 1:1 chats and group rooms plus `Esc` cancel from `StateLoading` (safely closing/discarding any late async startup handles and restoring the unlocked vault identity).
> > > - **Affected Files:**
> > >   - `internal/tui/view.go`, `chat.go`, `room.go`, `layout.go`, `update.go`, `cmd/veil/main.go` — Added `appendSystemBlock()`, `leaveSessionToMainMenu()`, `/exit`, `StateLoading` `Esc` cancel + stale startup message disposal, adaptive Chat Box `[/exit]` header hint, and updated `/help` / `--help`.
> > >   - `internal/tui/tui_layout_test.go` — Added `TestChatMultiLineCommandBlockSpacing` and `TestLeaveSessionToMainMenuFromChatRoomAndLoading`.
> > >   - `README.md`, `Master Hubs & Overview/README.md`, `Core Technical Specifications/TUI Architecture & Engineering Decisions.md` — Documented `/exit` and `StateLoading` `Esc` return flow.
> > > - **Verification:**
> > >   - `go vet ./...` — Passed (`exit 0`).
> > >   - `go test ./...` — Passed across all 10 internal packages including `TestChatMultiLineCommandBlockSpacing` and `TestLeaveSessionToMainMenuFromChatRoomAndLoading`.
> > >   - `go build -o veil.exe ./cmd/veil` & Linux `amd64` cross-compile — Both passed (`exit 0`).
> > > - **Security / Disclaimer Impact:** Returning to Main Menu cleanly closes active sessions/rooms/Tor, scrubs ephemeral chat messages from RAM, and zeros any per-session throwaway burner key before restoring vault identity; cryptography and experimental/unaudited disclaimer unchanged.
> > > - **Follow-Ups:** Live-test `/help` + `/license` + `/support` spacing and `/exit` / `Esc` Main Menu navigation in `.\veil.exe`, then commit locally or push on Mattia's approval.
> > > [!note]- `20:28` — Added Width-Safe Main Menu Emojis (with Legacy Console Fallback) & Subtle Group Divider
> > > - **Category:** Polish / TUI
> > > - **Summary:** Upgraded `StateMainMenu` rendering with single-codepoint width-safe full-color emojis (`💬`, `👥`, `🔗`, `🔑`, `📜`, `💡`, `💜`) on modern terminals (Windows Terminal, VS Code, WezTerm, Alacritty, ConEmu, mintty/xterm, macOS/Linux) with automatic fallback to universal 1-cell tinted glyphs (`●`, `◆`, `→`, `■`, `§`, `▲`, `♥`) on legacy Windows `conhost.exe`, `TERM=dumb|linux`, or `VEIL_NO_EMOJI=1`, plus a subtle horizontal divider separating Session actions from Vault & Info while keeping `m.list` selection indices unchanged.
> > > - **Affected Files:**
> > >   - `internal/tui/view.go` — Added `detectColorEmoji()` / `emojiSupportFunc`, `mainMenuIcons`, `renderMenuItemIcon()`, and grouped icon rendering inside `renderMainMenuCard()`.
> > >   - `internal/tui/tui_layout_test.go` — Added `TestMainMenuEmojisFallbackIconsAndGroupDivider` asserting single-codepoint non-`U+FE0F` emojis, fallback rendering, divider placement, and exact row budgets across `80×24`, `100×28`, and `120×34`.
> > >   - `Veil_Obsidian_Vault/Core Technical Specifications/TUI Architecture & Engineering Decisions.md` — Synced `StateMainMenu` description.
> > > - **Verification:**
> > >   - `go vet ./...` — Passed (`exit 0`).
> > >   - `go test ./...` — Passed across all 10 internal packages including `TestMainMenuEmojisFallbackIconsAndGroupDivider`.
> > >   - `go build -o veil.exe ./cmd/veil` & Linux `amd64` cross-compile — Both passed (`exit 0`).
> > > - **Security / Disclaimer Impact:** TUI visual polish only; cryptography, Tor routing, and experimental/unaudited disclaimer unchanged.
> > > - **Follow-Ups:** Live-check Main Menu in Windows Terminal and commit with `#40` on Mattia's approval.
> > > [!note]- `20:13` — Implemented `#40` (`v1.0.0-Alpha.6`): Ephemeral Group Rooms & Lobby Architecture (Star Hub + Ed25519 Author Signatures)
> > > - **Category:** Feature / Crypto / Protocol / Tor / TUI
> > > - **Summary:** Built Ephemeral Group Rooms & Lobby (`2–8` participants) directly on Veil's Tor v3 Onion Service + padded AEAD transport stack. Upgraded post-handshake negotiation to authenticated padded AEAD `SessionHello`/`SessionDecision` (replacing raw `0x01`/`0x00` bytes and adding `VEIL-FULL-v1` zero-CPU rejection for full/locked rooms), introduced the acyclic `internal/room/` Star Hub & Guest Client with per-message Ed25519 author signatures (`VEIL-ROOM-MSG-v1` bound to `roomID || authorPub || joinEpoch || seq || len || body`), Host-signed monotonic rosters (`VEIL-ROOM-ROSTER-v1`), optional constant-time AEAD knock passcodes (`VEIL-ROOM-KNOCK-v1`), non-blocking buffered per-peer fan-out, guest-to-guest `VEIL-ID-FP-v1` identity fingerprints + TOFU contact matching, Main Menu `Host a Room (Lobby)` + Host Room Options modal (`Max Participants 2–8`, masked passcode), `StateRoomKnock` (16th TUI state), `--room`/`--max-peers` CLI flags, and full room moderation slash commands (`/who`, `/admit`, `/deny`, `/kick`, `/lock`, `/unlock`, `/sas [peer]`, `/add <peer> <nick>`, `/copy`, Option A `/send` guard).
> > > - **Affected Files:**
> > >   - `internal/crypto/crypto.go`, `crypto_test.go` — Added deterministic `IdentityFingerprint(pubKey)` (`VEIL-ID-FP-v1`) and unit tests.
> > >   - `internal/protocol/framing.go`, `handshake.go`, `session.go` *(new)*, `protocol_test.go` — Added `MsgTypeSessionHello` (`0x10`) through `MsgTypeRoomClosed` (`0x16`), `FullSentinel` (`"VEIL-FULL-v1"`), `ErrRoomFull`, `WriteRoomFull`, `HandshakeResult.PeerEdPub`, `SessionConn.SetDeadline`/`SetReadDeadline`, AEAD `SendSessionHello`/`ReadSessionHello`/`SendSessionDecision`/`ReadSessionDecision`, and round-trip/sentinel tests.
> > >   - `internal/room/envelope.go`, `hub.go`, `client.go`, `room_test.go` *(new package)* — Implemented canonical Ed25519 author signing/verification with `(joinEpoch, seq)` rejoin-safe anti-replay, Host-signed rosters, constant-time knock token hashing, Star Hub fan-out (dropping stalled peers independently), Guest Client tamper detection, and adversarial/stall tests.
> > >   - `cmd/veil/main.go`, `internal/tui/{room.go,room_test.go}` *(new)*, `internal/tui/{model,commands,layout,view,update,chat,panic,session_test,options_test,splash_test,tui_layout_test,verbose_test}.go` — Wired `--room`/`--max-peers`, Main Menu `Host a Room (Lobby)`, Host Room Options modal, `StateRoomKnock`, room header badges, room slash commands, guest-to-guest `/sas` & `/add`, panic Hub/RAM scrubbing, and end-to-end TUI + `80×24` exact row-budget tests.
> > > - **Verification:**
> > >   - `go vet ./...` — Passed (`exit 0`).
> > >   - `go test -count=1 ./...` — Passed across all 10 internal packages (`canary`, `clipboard`, `crypto`, `diag`, `protocol`, `room`, `skull`, `tor`, `tui`, `vault`).
> > >   - `go build -o veil.exe ./cmd/veil`, `GOOS=linux GOARCH=amd64 go build`, and `.\veil.exe --help` — All passed (`exit 0`).
> > > - **Security / Disclaimer Impact:** Upgrades 1:1 & Room control signaling from raw cleartext bytes to padded AEAD frames and adds Ed25519 author-signed group messages + Host-signed rosters; explicitly documents the Star Hub Host visibility/moderation threat model. Experimental/unaudited disclaimer preserved accurately.
> > > - **Follow-Ups:** Live 3-terminal Tor smoke test (`.\veil.exe --room` + 2 dialing guests), commit & push on Mattia's approval (`Closes #40`), then cut `v1.0.0-Alpha.6` when ready.
> > > [!note]- `02:11` — Widened Centered Pre-Session Cards & Added Anti-Wrap Regression Test
> > > - **Category:** Bug Fix / TUI / Polish
> > > - **Summary:** Eliminated 1-word wrapping across Main Menu (`panic`), Host Session Options (`Auto-Accept` and `Burner` hints), Feedback Step `1/3` (`Security Notice` hint), Feedback Step `3/3` (OPSEC note & outside-Tor confirmation, also removing a duplicate `"external"` word), and `Create Vault` by widening the centered card widths in `layout.go` while keeping narrow-terminal clamping via `cardOuterWidth()`.
> > > - **Affected Files:**
> > >   - `internal/tui/layout.go` — Widened `passphraseCardWidth` (`60→66`), `mainMenuCardWidth` (`60→66`), `joinCardWidth` (`68→72`), `sessionOptionsCardWidth` (`64→78`), and `feedbackCardWidth` (`74→80`).
> > >   - `internal/tui/feedback.go` — Tightened Step `3/3` Security Notice OPSEC note and outside-Tor confirmation text (fixing `"Launch external external browser"` duplication) to fit cleanly on 1 line.
> > >   - `internal/tui/options_test.go` — Added `TestPreSessionCardHintsAndFootersStaySingleLine` covering Main Menu, Create Vault, all 3 Session Options hints, and Feedback Steps `1/3` & `3/3`.
> > > - **Verification:**
> > >   - `go vet ./...` — Passed (`exit 0`).
> > >   - `go test ./...` — Passed across all 9 internal packages including `TestPreSessionCardHintsAndFootersStaySingleLine`.
> > >   - `go build -o veil.exe ./cmd/veil` & Linux `amd64` cross-compile — Both passed (`exit 0`).
> > > - **Security / Disclaimer Impact:** TUI layout polish only; cryptography, Tor routing, and experimental/unaudited disclaimer unchanged.
> > > - **Follow-Ups:** Live-verify in `.\veil.exe` and commit locally when satisfied.
> > > [!note]- `01:56` — Implemented `#38`: Immediate `"Host is busy"` Rejection Gate (`onionGate` + `VEIL-BUSY-v1`) for Busy 1:1 Hosts
> > > - **Category:** Bug Fix / Protocol / Tor / TUI
> > > - **Summary:** Eliminated the silent TCP-backlog hang when a second peer dials a 1:1 Veil host that is already handling an incoming prompt, key-mismatch warning, or active session. Added a 12-byte `protocol.BusySentinel` (`"VEIL-BUSY-v1"`), `protocol.ErrHostBusy`, and TCP-safe `protocol.WriteHostBusy` (write half-close + bounded 256-byte drain under a 2s deadline so TCP RST cannot drop the sentinel from the caller's receive buffer). Replaced single-call `onion.Accept()` with a single-goroutine `onionGate` (`atomic.Bool` + `chan net.Conn`) that rejects extra callers concurrently with zero ECDH/Ed25519 CPU cost, releases cleanly on prompt rejection or failed handshakes, and surfaces `ErrHostBusy` on the dialer as a clear `"Host is busy"` screen.
> > > - **Affected Files:**
> > >   - `internal/protocol/handshake.go` & `internal/protocol/protocol_test.go` — Added `BusySentinel`, `ErrHostBusy`, TCP-safe `WriteHostBusy()`, client-side sentinel detection in `PerformHandshake` (checked before `writeErr`/`readErr`), and `TestPerformHandshakeDetectsHostBusySentinel`.
> > >   - `internal/tui/commands.go`, `model.go`, `update.go`, `panic.go` & `session_test.go` — Added `onionGate` (`newOnionGate`, `release`), `acceptFromGateCmd`, `"Host is busy"` handling in `dialPeerCmd`, lifecycle wiring across `onionCreatedMsg`/`StatePrompt`/`StateKeyMismatchWarning`/`StateFatalError`/`wipeModelMemory`, and `TestOnionGateRejectsSecondCallerWhenBusyAndAcceptsAfterRelease`.
> > > - **Verification:**
> > >   - `go vet ./...` — Passed (`exit 0`).
> > >   - `go test ./...` — Passed across all 9 internal packages including `TestPerformHandshakeDetectsHostBusySentinel` and `TestOnionGateRejectsSecondCallerWhenBusyAndAcceptsAfterRelease`.
> > >   - `go build -o veil.exe ./cmd/veil` & Linux `amd64` cross-compile — Both passed (`exit 0`).
> > > - **Security / Disclaimer Impact:** Busy rejections perform zero ECDH/Ed25519 work (DoS-resistant against busy-host floods) and avoid leaking peer metadata; cryptography, Tor routing, and experimental/unaudited disclaimer unchanged.
> > > - **Follow-Ups:** Live-test 2 concurrent dialers against a hosted `.onion`, then commit locally or push (`Closes #38`).
> > > [!note]- `01:18` — Implemented `#37`: Zero-Backend Guided 3-Step Feedback Wizard (`StateFeedback`), `/feedback` & `--feedback`
> > > - **Category:** Feature / TUI / OPSEC
> > > - **Summary:** Built Option A's zero-backend, zero-telemetry guided feedback workflow preserving Veil's zero-central-servers guarantee. Added `StateFeedback` (15th state, Main Menu → `Feedback`): Step `1/3` category selector (`Bug Report`, `Feature / Idea`, `Security Notice`), Step `2/3` Title + multi-line Details + sanitized env toggle (`OS/arch/Go` only, handling Windows `KeyRunes{' '}` Spacebar), and Step `3/3` delivery options with an explicit outside-Tor `[y/N]` confirmation gate before launching allowlisted pre-filled GitHub Issue or `mailto:contact@gnuluxtech.com` URLs (`rundll32 url.dll,FileProtocolHandler` on Windows, `open` on macOS, `xdg-open` on Linux) plus offline Win+V-excluded safe clipboard copy. `Security Notice` disables public GitHub Issue actions and routes strictly to private email. Also added local in-chat `/feedback`, CLI `--feedback`, and panic memory scrubbing of feedback drafts.
> > > - **Affected Files:**
> > >   - `internal/tui/feedback.go` & `internal/tui/feedback_test.go` — Implemented 3-step guided wizard, Markdown formatter, `%20`-encoded `mailto:` & GitHub URL builders, strict URL allowlist (`validateFeedbackURL`), safe OS launcher (`openExternalURL`), CLI/chat notices, and 4 unit test suites.
> > >   - `internal/tui/{model,layout,update,view,chat,panic,verbose_test}.go`, `cmd/veil/main.go` — Added `StateFeedback`, Main Menu `Feedback` entry, `/feedback`, `--feedback`, draft scrubbing in `wipeModelMemory()`, and `preSessionStates` coverage.
> > >   - `README.md`, `Veil_Obsidian_Vault/**` — Synced `--feedback`, `/feedback`, 15-state TUI spec, [[Project Summary]], and `Draft v1.0.0-alpha.5.md`.
> > > - **Verification:**
> > >   - `go vet ./...` — Passed (`exit 0`).
> > >   - `go test ./...` — Passed across all 9 internal packages including all 4 suites in `feedback_test.go`.
> > >   - `go build -o veil.exe ./cmd/veil`, Linux `amd64` cross-compile, and `.\veil.exe --feedback` — All passed (`exit 0`).
> > > - **Security / Disclaimer Impact:** Zero backend servers or automatic network calls; external URL launches are strictly allowlisted (`github.com/GNU-LuxTech/Veil/issues/new?` and `mailto:contact@gnuluxtech.com?`), gated behind an explicit outside-Tor `[y/N]` warning, and avoid `cmd.exe` shell metacharacter injection; Security Notices cannot be routed to public GitHub. Experimental/unaudited disclaimer unchanged.
> > > - **Follow-Ups:** Live-test Main Menu → `Feedback` (Bug Report, Security Notice, safe copy, outside-Tor cancel/confirm), then commit locally or push (`Closes #37`).
> > > [!note]- `00:58` — Fixed Spacebar Toggle in `StateSessionOptions` (`KeyRunes(' ')` on Windows) & Crisp `[X]` Indicator (`#36`)
> > > - **Category:** Bug Fix / TUI
> > > - **Summary:** Fixed Spacebar not toggling checkboxes in `StateSessionOptions` during live Windows testing: Bubble Tea `v1.3.10` (`coninput`) emits `KeyRunes{' '}` (`keyMsg.String() == " "`) rather than `tea.KeySpace` on Windows terminals. Handled `" "` alongside `tea.KeySpace` and `x`/`X`, switched checked boxes from `[×]` to bold ASCII `[X]` for sharper readability, and updated `options_test.go` to test real `KeyRunes(' ')` events.
> > > - **Affected Files:**
> > >   - `internal/tui/update.go` — Matched `case " ", "x", "X":` in `StateSessionOptions` alongside `tea.KeySpace`.
> > >   - `internal/tui/view.go` — Rendered checked checkboxes as `[X]` for crisp terminal visibility.
> > >   - `internal/tui/options_test.go` — Tested real-terminal `tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{' '}}` toggling and `[X]` assertions.
> > > - **Verification:**
> > >   - `go vet ./...` — Passed (`exit 0`).
> > >   - `go test ./...` — Passed across all 9 internal packages.
> > >   - `go build -o veil.exe ./cmd/veil` & Linux `amd64` cross-compile — Both passed (`exit 0`).
> > > - **Security / Disclaimer Impact:** TUI input-handling fix only; cryptography, Tor routing, and experimental/unaudited disclaimer unchanged.
> > > - **Follow-Ups:** Live-retest Spacebar toggling in `.\veil.exe`, then commit/push (`#36`).
> > > [!note]- `00:52` — Implemented `#36`: Interactive Host/Join Session Options Modal (`-v`, `Auto-Accept`, `Burner`) & Passphrase `[Ctrl+B]` Burner Mode
> > > - **Category:** Feature / TUI / UX
> > > - **Summary:** Added a centered Veil Purple pre-launch `StateSessionOptions` modal shown on **Host** (`Main Menu → Session Options → Host`) and after selecting a target on **Join** (`Main Menu → Join → Session Options → Connect`, displaying target contact/`.onion`), letting double-click and interactive users toggle `[ ] Verbose (-v)`, `[ ] Auto-Accept`, and `[ ] Burner` (per-session throwaway RAM-only Ed25519 keypair preserving `m.vaultIdentity` and zeroing it on return/panic/`Ctrl+C`) via `←/→`, `Space`, `Enter`, and `Esc` with dynamic helper hints. Also added `[Ctrl+B]` Burner Mode directly on `StateCreatePassphrase` and `StateEnterPassphrase` to skip creating/unlocking a vault with zero vault disk I/O.
> > > - **Affected Files:**
> > >   - `internal/tui/styles.go` — Added `optSelectedStyle`, `optCheckedStyle`, `optUncheckedStyle`, and `optLockedStyle`.
> > >   - `internal/tui/model.go`, `layout.go`, `view.go` — Added `StateSessionOptions` (14th state), `vaultIdentity`, `sessionBurner`, `optCursor`/`optVerbose`/`optAutoAccept`/`optBurner`, `buildMainMenuList()`, `renderSessionOptionsCard()`, and `[Ctrl+B] burner` passphrase hints.
> > >   - `internal/tui/update.go`, `chat.go`, `panic.go` — Wired `activateBurnerFromPassphrase()`, `openSessionOptions()`, `toggleCurrentSessionOption()`, `launchSessionWithOptions()`, `restoreVaultIdentity()`, `isActiveBurner()` / `activeVaultKey()` for RAM-only contact ops in per-session burner mode, and `crypto.WipeBytes(m.vaultIdentity)` in `Ctrl+C` & `wipeModelMemory()`.
> > >   - `internal/tui/options_test.go` & `verbose_test.go` — Added `TestPassphraseCtrlBEntersBurnerModeWithoutTouchingDisk` and `TestHostAndJoinSessionOptionsModalFlow`, plus registered `StateSessionOptions` in `preSessionStates`.
> > >   - `Veil_Obsidian_Vault/**` — Synced [[TUI Architecture & Engineering Decisions]], [[Project Summary]], and `Draft v1.0.0-alpha.5.md`.
> > > - **Verification:**
> > >   - `go vet ./...` — Passed (`exit 0`).
> > >   - `go test ./...` — Passed across all 9 internal packages including `options_test.go`.
> > >   - `go build -o veil.exe ./cmd/veil` & Linux `amd64` cross-compile — Both passed (`exit 0`).
> > > - **Security / Disclaimer Impact:** Preserves vault key zeroing across `m.myIdentity` + `m.vaultIdentity` on `/panic`, `/nuke`, and `Ctrl+C`, enforces zero disk contact writes in per-session burner mode, and documents the startup Canary nuance for double-click `Ctrl+B`; cryptography, Tor routing, and experimental/unaudited disclaimer unchanged.
> > > - **Follow-Ups:** Live-test `.\veil.exe` (`Ctrl+B`, Host options, Join → Target → options), then commit/push (`Closes #36`).
> > > [!note]- `00:21` — Implemented `#35`: Omitted Tor `GetInfo("address")` Apparent IP from `/circuit` & `-v` Snapshots
> > > - **Category:** Security / Tor / Diagnostics
> > > - **Summary:** Removed the Tor control-port `GetInfo("address")` (`apparent IP (as seen by Tor network)`) query from `QueryCircuitLines()` so `/circuit`, `/circuit all`, and `-v` snapshots can never accidentally expose a user's public or LAN IP address in screenshots, recordings, or demos while keeping full circuit hop diagnostics intact. Added a minimal `controlInfoGetter` seam and unit test verifying `"address"` is never queried or printed.
> > > - **Affected Files:**
> > >   - `internal/tor/circuits.go` — Removed `GetInfo("address")` query from `QueryCircuitLines()` and added `controlInfoGetter` / `queryCircuitLinesFrom()`.
> > >   - `internal/tor/tor_test.go` — Added `TestQueryCircuitLinesOmitsApparentIP` verifying neither `/circuit` nor `/circuit all` requests `"address"` or prints `"apparent IP"`.
> > >   - `Veil_Obsidian_Vault/Core Technical Specifications/Tor Integration & Verbose Diagnostics.md` — Synced Sections 2, 4, and 6 to reflect removal of `GetInfo("address")`.
> > > - **Verification:**
> > >   - `go vet ./...` — Passed (`exit 0`).
> > >   - `go test ./...` — Passed across all 9 internal packages including `TestQueryCircuitLinesOmitsApparentIP`.
> > >   - `go build -o veil.exe ./cmd/veil` & Linux `amd64` cross-compile — Both passed (`exit 0`).
> > > - **Security / Disclaimer Impact:** Eliminates accidental IP exposure in screenshots/recordings of `/circuit` output; cryptography, Tor routing, and experimental/unaudited disclaimer unchanged.
> > > - **Follow-Ups:** Commit locally or push pending work (`#32`–`#35`) when ready (`Closes #35`).
> > [!abstract]- `2026-12-27` · **9 entries**
> > > [!note]- `19:53` — Implemented `#34`: `/nuke` Self-Destruct (Replacing `/panic --shred`) with Concurrent Binary-Matrix Skull Animation, Live Destruction Feed & Terminal Close
> > > - **Category:** Feature / Security / TUI
> > > - **Summary:** Kept `F12` and `/panic` as instant, silent RAM/clipboard/Tor wipes while replacing `/panic --shred` with immediate `/nuke`. Vendored Mattia's zero-dependency TrueColor binary-matrix pirate skull into `internal/skull/`, added `vault.ShredVeilDirWithProgress(onEvent)` for real step telemetry, and wired `/nuke` to wipe RAM/clipboard/Tor synchronously inside `Update()`, exit Bubble Tea AltScreen cleanly, run real background `~/.veil/` shredding concurrently beneath the centered glitching skull with a live `[✓]` cascade (blocking laugh/exit on `<-shredDone` even under `Ctrl+C`), laugh `AHAHA!` on completion, auto-clear screen & scrollback, and perform best-effort parent shell close (strict interactive shell allowlist exiting code `0` so Windows Terminal closes tabs cleanly without touching `explorer.exe`/IDEs).
> > > - **Affected Files:**
> > >   - `internal/skull/{art,options,animator,terminal_windows,terminal_other,skull_test}.go` — Vendored zero-dep TrueColor `52×21` binary-matrix skull with centered adaptive-height rendering, paced real-event `[✓]` cascade, `WaitDone` safety barrier, auto-clear scrollback, safe `CloseParentTerminal()` + allowlist, and unit tests.
> > >   - `internal/vault/{shred,proc_windows,proc_other,vault_test}.go` — Added `ShredVeilDirWithProgress(onEvent func(string))` with `~/.veil/`-scoped Veil `tor.exe` termination (`terminateVeilTorProcesses`, never matching external Tor installations) and honest locked-file warning status reporting (`[!] ...`), plus `TestIsVeilManagedTorPathScope`.
> > >   - `internal/tui/{model,panic,chat,update,panic_test,verbose_test}.go`, `cmd/veil/main.go` — Split silent `executePanic(m)` from post-TUI `prepareNukeSync(m)` + `runNukeSequence(preSteps)`, replaced `/panic --shred` with immediate `/nuke`, updated `/help` & `--help`, and added full `/nuke` end-to-end unit test (`TestNukeCommandWipesShredsAnimatesAndClosesTerminal`).
> > >   - `README.md`, `Veil_Obsidian_Vault/**` — Synced `/nuke` & `internal/skull/` across root/vault README, [[Project Summary]], and [[TUI Architecture & Engineering Decisions]].
> > > - **Verification:**
> > >   - `go vet ./...` — Passed (`exit 0`).
> > >   - `go test -v ./...` — Passed across all 9 internal packages including new `internal/skull` and updated `panic_test.go`.
> > >   - `go build -o veil.exe ./cmd/veil`, Linux `amd64` cross-compile, and `.\veil.exe --help` — All passed (`exit 0`).
> > > - **Security / Disclaimer Impact:** Preserves instant silent OPSEC exit on `F12`/`/panic`, enforces synchronous RAM/Tor/clipboard wipe + mandatory `<-shredDone` barrier before exit on `/nuke`, and restricts parent process termination strictly to recognized interactive shells; experimental/unaudited disclaimer unchanged.
> > > - **Follow-Ups:** Live-test `/nuke` (remember to back up `~/.veil/` first if you want to keep your test identity!), then commit/push when ready (`Closes #34`).
> > > [!note]- `19:27` — Implemented `#33`: Local `/clear [diag | all]` In-Chat Command & Active File Transfer Bounds Safety
> > > - **Category:** Feature / TUI / Diagnostics
> > > - **Summary:** Added local-only `/clear` (scrubs `m.messages`, resets `chatAutoTail` & viewport scroll to empty), `/clear diag` (scrubs `internal/diag` log buffer & circuit dedup state via `ClearLogs()` while keeping verbose state, drawer visibility, and cover-traffic counters intact), and `/clear all` (clears both panes cleanly), plus `Usage: /clear [diag | all]` validation. Re-anchored any active file transfer progress bar at index `0` when clearing chat and added bounds guards at upload/download completion sites so mid-transfer `/clear` can never panic.
> > > - **Affected Files:**
> > >   - `internal/diag/diag.go` & `internal/diag/diag_test.go` — Added `Hub.ClearLogs()` and `TestClearLogsPreservesCountersAndResetsCircuitDedup`.
> > >   - `internal/tui/chat.go` & `internal/tui/clear_test.go` — Added `clearChatMessages()`, `clearDiagnosticsView()`, `/clear [diag | all]` routing, `/help` entry, upload/download completion bounds guards, and unit tests (`TestChatClearCommandModes`, `TestClearDuringActiveFileTransferReanchorsAndCompletesSafely`).
> > >   - `cmd/veil/main.go` — Listed `/clear [diag | all]` under `IN-CHAT COMMANDS` in `--help`.
> > >   - `README.md`, `Veil_Obsidian_Vault/Master Hubs & Overview/README.md`, `Veil_Obsidian_Vault/Core Technical Specifications/TUI Architecture & Engineering Decisions.md` — Synced command reference tables and promoted `/clear` from early spec to Implemented.
> > > - **Verification:**
> > >   - `go vet ./...` — Passed (`exit 0`).
> > >   - `go test -v ./...` — Passed across all 8 internal packages including new `clear_test.go` and `diag_test.go` suites.
> > >   - `go build -o veil.exe ./cmd/veil` & Linux `amd64` cross-compile — Both passed (`exit 0`); `.\veil.exe --help` verified.
> > > - **Security / Disclaimer Impact:** Strictly local UI/RAM buffer clearing with zero network traffic; cryptography, Tor routing, and experimental/unaudited disclaimer unchanged.
> > > - **Follow-Ups:** Commit locally or push (`Closes #33`, plus local `#32` commits `88de8d8` & `9ad5732`) when ready.
> > > [!note]- `18:43` — Implemented `#32`: Centered Veil Purple Card Layout for Pre-Session Screens (Passphrase, Main Menu, Join)
> > > - **Category:** TUI / Feature / Refactor
> > > - **Summary:** Eliminated the jarring top-left focus jump after `StateSplash` by unifying all pre-session screens (`StateEnterPassphrase`, `StateCreatePassphrase`, `StateChangePassphrase`, `StateMainMenu`, `StateInputAddress`, and the `Save Contact` overlay) into compact, centered Veil Purple (`#6124DF`) rounded cards matching `#27`, complete with internal `Veil` pill headers, step/burner badges, subtle `───` dividers, nested rounded input boxes, and a shared bottom-pinned GPLv3 footer (`placeCenteredWithFooter`) with exact terminal row budgeting.
> > > - **Affected Files:**
> > >   - `internal/tui/layout.go` — Added `cardOuterWidth`, `cardInnerWidth`, `joinContactsListSpec`, `rebuildContactsList`, `placeCenteredWithFooter`, `renderNestedInputBox`, and `renderCenteredCard`; updated `recalcLayout()` to size Main Menu list, passphrase/join/nickname inputs, and bounded Saved Contacts list to their centered cards.
> > >   - `internal/tui/view.go` — Refactored `renderSplash()` to reuse `placeCenteredWithFooter`, and added `renderPassphraseCard`, `renderMainMenuCard`, and `renderJoinCard` for all 5 pre-session states plus `Save Contact`.
> > >   - `internal/tui/model.go` — Configured compact single-line Veil Purple `Main Menu` delegate (hiding duplicate title/status/help/pagination), Veil Purple `Saved Contacts` delegate, and `shortOnion()` contact descriptions so `(verified)`/`(unverified)` badges never clip.
> > >   - `internal/tui/update.go` — Unified `rebuildContactsList()` calls and added crisp `textinput.Focus()`/`Blur()` toggling across `Join a Chat`, `Tab`, `Ctrl+S`, `Esc`, and `Ctrl+D`.
> > >   - `internal/tui/tui_layout_test.go` — Added `TestPreSessionCenteredCardsLayoutAndExactRowBudget` verifying centered card placement, exact row budgets (`80×24`, `100×28`, `120×34`), bottom-pinned footers, Main Menu items/burner badge, Join `Tab` focus toggle, and `Save Contact` overlay.
> > >   - `Veil_Obsidian_Vault/Core Technical Specifications/TUI Architecture & Engineering Decisions.md` — Synced Section 1 state table and Section 3 Join screen specification.
> > > - **Verification:**
> > >   - `go vet ./...` — Passed (`exit 0`).
> > >   - `go test -v ./...` — Passed across all 8 internal packages including new `TestPreSessionCenteredCardsLayoutAndExactRowBudget`.
> > >   - `go build -o veil.exe ./cmd/veil` & Linux cross-compile (`GOOS=linux GOARCH=amd64`) — Both passed (`exit 0`).
> > > - **Security / Disclaimer Impact:** Presentation & pre-session UX layout only; GPLv3 no-warranty footer stays anchored across all pre-session screens; zero changes to cryptography, Tor routing, or experimental/unaudited disclaimer.
> > > - **Follow-Ups:** Live-test `.\veil.exe` (Unlock → Main Menu → Join → Save Contact) and `.\veil.exe --burner-mode`, then commit & push on approval (`Closes #32`).
> > > [!note]- `18:26` — Implemented `#31`: Interactive Standby Splash Screen with Pulsing Prompt, Bottom Footer & Burner Badge
> > > - **Category:** TUI / Feature
> > > - **Summary:** Replaced the brief `750ms` auto-dismissing splash timer with a clean, frameless interactive standby screen showing a `700ms` pulsing `"Press any key to start"` prompt, a quiet bottom-pinned GPLv3 footer (`LicenseFooterLine`), and an optional `BURNER MODE · RAM-ONLY` badge under `--burner-mode`. Added `shouldShowSplash(cfg)` so `--change-passphrase` also bypasses `StateSplash` alongside `--quiet`, `--listen`, and `--connect`, and ensured the dismiss `tea.KeyMsg` is cleanly consumed on `StateSplash` without leaking into passphrase inputs or Main Menu actions while preserving global `Ctrl+C` and `F12`.
> > > - **Affected Files:**
> > >   - `internal/tui/styles.go` — Added `splashLogoStyle`, `splashSubtitleStyle`, `splashBurnerBadgeStyle`, `splashPromptBrightStyle`, and `splashPromptDimStyle`.
> > >   - `internal/tui/model.go` — Replaced `splashTickMsg` with `splashPulseTickMsg` (`700ms`), added `splashPulseOn`, `splashPulseCmd()`, `shouldShowSplash(cfg)` (bypassing `--change-passphrase`), defaulted `nextState: StateMainMenu`, and initialized `burnerMode: burner` in `initialModel`.
> > >   - `internal/tui/update.go` — Toggled pulse brightness on `splashPulseTickMsg` while on `StateSplash` (stopping ticks once exited) and added `case StateSplash:` consuming any non-global `tea.KeyMsg` cleanly before transitioning to `m.nextState`.
> > >   - `internal/tui/view.go` — Added `renderSplash()` with exact row budgeting, clean/frameless layout, pulsing prompt, conditional `BURNER MODE · RAM-ONLY` badge, and bottom-pinned `LicenseFooterLine`.
> > >   - `internal/tui/splash_test.go` — Added unit tests covering CLI flag routing (`shouldShowSplash`), standby pulse cycling, clean key consumption (rune, `Enter`, `Ctrl+C`, resize), exact row budgets (`80×24`, `100×28`, `120×34`), frameless check, burner badge, and bottom-pinned footer placement.
> > >   - `Veil_Obsidian_Vault/Core Technical Specifications/TUI Architecture & Engineering Decisions.md` — Synced `StateSplash`, `--change-passphrase`, and Section 2 splash screen spec.
> > > - **Verification:**
> > >   - `go vet ./...` — Passed (`exit 0`).
> > >   - `go test -v ./...` — Passed across all 8 internal packages including new `splash_test.go`.
> > >   - `go build -o veil.exe ./cmd/veil` & Linux cross-compile (`GOOS=linux GOARCH=amd64 go build ./cmd/veil`) — Both passed (`exit 0`).
> > > - **Security / Disclaimer Impact:** Presentation & startup UX only; GPLv3 no-warranty footer remains prominently bottom-pinned on `StateSplash`; zero changes to cryptography, Tor behavior, or experimental/unaudited disclaimer.
> > > - **Follow-Ups:** Live-test `.\veil.exe` and `.\veil.exe --burner-mode` (plus double-clicking `veil.exe`), then commit & push when ready (`Closes #31`).
> > > [!note]- `07:22` — Implemented `#30`: Voluntary Support Veil Section (`StateSupport`, `/support`, `--support`, `FUNDING.yml` & `Veil_Website`)
> > > - **Category:** Feature / TUI / Docs
> > > - **Summary:** Added a tasteful, zero-nag **Support Veil** section across `Veil_App` and `Veil_Website` wiring GitHub Sponsors (`https://github.com/sponsors/GNU-LuxTech`, 0% personal fee), Monero (`XMR` subaddress), Bitcoin (`BTC` Native SegWit), and Bitcoin Lightning (`gnuluxtech@cake.cash`). Added `.github/FUNDING.yml`, `internal/tui/support.go`, Main Menu `Support Veil` → framed scrollable `StateSupport` viewer with `[1]`–`[4]` Win+V-excluded safe copy hotkeys, local in-chat `/support`, and `--support` CLI flag. Added a matching dark-purple `#support` section on `Veil_Website/Website/index.html` + `style.css` (zero-inline CSP, reusing `data-copy` buttons) and synced the website's `go build -o veil.exe ./cmd/veil` snippet from `#28`.
> > > - **Affected Files:**
> > >   - `.github/FUNDING.yml` — Enabled native GitHub `Sponsor` button for `GNU-LuxTech`.
> > >   - `internal/tui/support.go` & `internal/tui/support_test.go` — Added single-source donation constants/notices and unit tests for `StateSupport` exact row budget, `[1]`–`[4]` safe copy hotkeys, and `/support`.
> > >   - `internal/tui/{model, layout, update, chat, view, panic}.go`, `cmd/veil/main.go` — Added `StateSupport`, `Support Veil` Main Menu entry, `/support`, and `--support`.
> > >   - `README.md`, `Veil_Obsidian_Vault/**` — Synced Support Veil section, `--support`, `/support`, and 13-state TUI spec.
> > >   - `Veil_Website/Website/{index.html, style.css}` — Added `#support` section, footer link, bumped `style.css?v=4`, and updated `go build -o veil.exe ./cmd/veil`.
> > > - **Verification:**
> > >   - `go vet ./...` — Passed (`exit 0`).
> > >   - `go test ./...` — Passed across all 8 internal packages including `support_test.go`.
> > >   - `go build -o veil.exe ./cmd/veil` & Linux cross-compile — Both passed (`exit 0`); `.\veil.exe --support` verified.
> > > - **Security / Disclaimer Impact:** Local-only UI/CLI display and static website section; zero changes to cryptography, Tor routing, or experimental/unaudited disclaimer.
> > > - **Follow-Ups:** Preview `Veil_Website` if desired; commit & push `Veil_App` and `Veil_Website` when ready (`Closes #30`).
> > > [!note]- `05:08` — Implemented `#29`: GPLv3 SPDX Headers, Interactive Notice, `--license`/`--warranty`, Main Menu `License` & `/license`
> > > - **Category:** Compliance / TUI / Feature
> > > - **Summary:** Applied FSF GPLv3 source and terminal-interaction guidance across Veil using `GNU-LuxTech <contact@gnuluxtech.com>`. Added 2-line `SPDX-License-Identifier: GPL-3.0-or-later` headers to all `internal/*/*.go` files (preserving `//go:build` tags) and updated the full GPLv3 header in `cmd/veil/main.go`. Created `internal/tui/legal.go` as the single source of truth for GPLv3 copyright, redistribution conditions, and §15–16 warranty notices; wired subtle muted footers on `StateSplash` and `StateMainMenu`, `--license` / `--warranty` CLI flags, a framed scrollable `StateLicense` viewer accessible from Main Menu's `License` item, and the local in-chat `/license` command.
> > > - **Affected Files:**
> > >   - `cmd/veil/main.go` — Updated full GPLv3 header with SPDX + `contact@gnuluxtech.com`, added `--license` and `--warranty` CLI flags, updated `--help`.
> > >   - `internal/tui/legal.go` & `internal/tui/legal_test.go` — Added shared GPLv3/warranty notice helpers and 3 unit test suites covering footers, `StateLicense` navigation & exact row budget, and `/license`.
> > >   - `internal/tui/{model, layout, update, chat, view, panic}.go` — Added `StateLicense` + `licenseViewport`, `License` Main Menu entry, Splash/Menu footer, and `/license` slash command.
> > >   - `internal/*/*.go` — Added 2-line SPDX copyright headers across all 35 package files.
> > >   - `README.md`, `Veil_Obsidian_Vault/**` — Synced flags, `/license`, contact email, and 12-state TUI documentation.
> > > - **Verification:**
> > >   - `go vet ./...` — Passed (`exit 0`).
> > >   - `go test ./...` — Passed across all 8 internal packages including new `legal_test.go`.
> > >   - `go build -o veil.exe ./cmd/veil` & Linux cross-compile (`GOOS=linux GOARCH=amd64 go build ./cmd/veil`) — Both passed (`exit 0`); `.\veil.exe --license` and `.\veil.exe --warranty` verified.
> > > - **Security / Disclaimer Impact:** Reinforces GPLv3 §15–16 no-warranty and experimental/unaudited disclosure interactively and in source headers; zero changes to cryptography or Tor behavior.
> > > - **Follow-Ups:** Commit locally on approval; next up is adding Support/Donations (Main Menu, `/support`, and `Veil_Website`) once Mattia confirms the exact donation URL(s).
> > > [!note]- `04:50` — Implemented `#28`: Standard Go Workspace Layout (`cmd/veil/` + `internal/<domain>/`)
> > > - **Category:** Refactor / Architecture / Build
> > > - **Summary:** Reorganized the flat root repository into an idiomatic Go `cmd/veil/` + `internal/` workspace leaving only strictly necessary repo files (`go.mod`, `go.sum`, `README.md`, `LICENSE.md`, `TRADEMARK.md`, `.gitignore`, `.github/`, `Veil_Obsidian_Vault/`, `assets/`, `cmd/`, `internal/`) at root. Extracted 8 acyclic internal packages (`canary`, `clipboard`, `crypto`, `diag`, `protocol`, `tor`, `tui`, `vault`), broke the 3,176-line monolithic `main.go` into 8 focused files inside `internal/tui/`, moved `tor.exe` into `internal/tor/` (`//go:embed tor.exe`), moved Windows `.syso` resources into `cmd/veil/`, moved `Veil_Logo.png` into `assets/`, colocated all `*_test.go` suites alongside their domain packages, and updated `.gitignore` and GitHub Actions CI/Release workflows to build `./cmd/veil`.
> > > - **Affected Files:**
> > >   - `cmd/veil/{main.go, rsrc_windows_*.syso}` — Thin CLI entrypoint and linked Windows icon resources.
> > >   - `internal/{crypto, clipboard, diag, vault, tor, canary, protocol, tui}/` — Modular Go packages + colocated unit test suites (`35` test functions across `8` packages) + embedded `internal/tor/tor.exe`.
> > >   - `assets/Veil_Logo.png` — Moved logo asset out of repository root.
> > >   - `.gitignore`, `.github/workflows/ci.yml`, `.github/workflows/release.yml` — Updated embedded Tor exclusion (`!internal/tor/tor.exe`) and `go build -o veil.exe ./cmd/veil`.
> > >   - `README.md`, `Veil_Obsidian_Vault/**` — Synced build instructions, repository layout, CI spec, and TUI spec.
> > > - **Verification:**
> > >   - `go vet ./...` — Passed (`exit 0`).
> > >   - `go test -v ./...` — Passed across all 8 internal packages (`canary`, `clipboard`, `crypto`, `diag`, `protocol`, `tor`, `tui`, `vault`).
> > >   - `go build -o veil.exe ./cmd/veil` & Linux cross-compile (`GOOS=linux GOARCH=amd64 go build ./cmd/veil`) — Both passed (`exit 0`); `.\veil.exe --help` smoke test passed (`exit 0`).
> > > - **Security / Disclaimer Impact:** Structural refactor only; cryptographic primitives, wire framing, Tor routing, Canary mode, `/panic` behavior, and experimental/unaudited disclaimer remain 100% identical.
> > > - **Follow-Ups:** Commit & push (`Closes #28`); also update the 2 `go build -o veil.exe` lines in `Veil_Website/index.html` (lines 811 & 813) to `go build -o veil.exe ./cmd/veil` when ready.
> > > [!note]- `04:28` — Implemented `#27`: Framed 3-Box TUI Layout & 3-Pane `Tab` Focus Cycle
> > > - **Category:** Feature / TUI / Refactor
> > > - **Summary:** Upgraded all 5 session screens (`StateLoading`, `StatePrompt`, `StateKeyMismatchWarning`, `StateFatalError`, `StateChat`) to cohesive, edge-to-edge rounded Lipgloss containers with exact terminal row-budgeting (`chatOuterH + inputOuterH(3) + drawerOuterH == windowHeight`). Replaced unframed chat + 3-row textarea with a framed Chat Box (internal `Veil` + `shortOnion()` peer header, `───` divider, right-aligned `[/help] [F12] panic` hint, soft-wrapped `refreshChatViewport()` with `chatAutoTail`), a sleek 3-row Input Box (`> ` prompt), and a full 3-pane `Tab`/`Shift+Tab` focus cycle (`FocusInput → FocusChat → FocusDiagnostics`, `Esc` returns to `FocusInput`) with Veil Purple (`#6124DF`) active border, `#4A3A7A` passive Chat/Loading border, gray (`241`) unfocused border, and red (`196`) alert border on KeyMismatch/FatalError.
> > > - **Affected Files:**
> > >   - `main.go` — Added `chatFocus` enum, `enterChatReset`, `setChatFocus`, `cycleChatFocus`, `handleChatScroll`, `refreshChatViewport`, `shortOnion`, `renderBoxHeader`, `renderChatBox`, `renderInputBox`, `renderSessionBox`, exact row-budget `recalcLayout()`, and updated `View()` for all 5 session states.
> > >   - `panic.go` — Reset `chatFocus` and `chatAutoTail` inside `wipeModelMemory()`.
> > >   - `tui_layout_test.go` & `verbose_test.go` — Added 3 new test suites verifying 3-pane `Tab`/`Shift+Tab`/`Esc` cycle, Chat Box scrolling + `PAUSED` badge, and exact terminal row counts across all 5 session screens at `80×24` & `120×34`.
> > > - **Verification:**
> > >   - `go vet ./...` — Passed (`exit 0`).
> > >   - `go test -v ./...` — Passed (`1.527s`, all 34 test suites green).
> > >   - `go build -o veil.exe .` & Linux cross-compile (`GOOS=linux GOARCH=amd64 go build ./...`) — Both passed (`exit 0`).
> > > - **Security / Disclaimer Impact:** Presentation & UX layout change only; cryptography, Tor routing, and experimental/unaudited disclaimer unchanged.
> > > - **Follow-Ups:** Live manual test, then commit & push (`Closes #27`).
> > > [!note]- `02:46` — Implemented `#26`: Split `-v` Diagnostics Drawer (Option 2)
> > > - **Category:** Feature / TUI / Tor / Security
> > > - **Summary:** Fixed `-v` output being overwritten by Bubble Tea's `AltScreen` spinner repaints by moving verbose logging into a thread-safe, bounded 500-line RAM-only `verboseHub` (`verbose.go`) feeding a bottom horizontal Split Diagnostics Drawer (`~30%` height, clamped `5`–`12` rows) across all 5 session screens (`StateLoading`, `StatePrompt`, `StateKeyMismatchWarning`, `StateChat`, `StateFatalError`). Added color-coded column-aligned log levels (`[INFO]` white, `[CIRCUIT]` yellow with compact 1-line hops, session-relevant filtering + 1-line background summary & per-session deduplication, `[DEBUG]` dim cyan, `[WARN]` bold red) with automatic 1-line blank padding between categories, separated explicit `/verbose on | off` (never closes on `/verbose on`; bare `/verbose` prints local usage), read-only `/circuit [all]`, and `Ctrl+L` (strictly hides/shows the drawer container when verbose is active without altering capture), added `Tab` focus-toggle + scroll (`Up`/`Down`/`PgUp`/`PgDn`/`End`), auto-refreshed Tor circuit snapshots on onion creation & session connect, sanitized `TX`/`RX` frame size telemetry with header cover-traffic counters (`cover TX:N RX:M`), `StateFatalError` view fix, and `/panic` + `Ctrl+C` RAM wipe.
> > > - **Affected Files:**
> > >   - `verbose.go` & `verbose_test.go` — Created `verboseHub` (atomic enable flag, structured 500-line `HH:MM:SS` ring buffer with `[INFO]`/`[CIRCUIT]`/`[DEBUG]`/`[WARN]` levels, circuit dedup set, single coalescing `p.Send` dispatcher, `!isatty` stderr mirror, `Wipe()`) and 7 unit test suites.
> > >   - `framing.go` — Instrumented `SendFrame`/`ReadFrame` with `vHub.IncDummyTx/Rx`, sanitized `[DEBUG]` TX/RX size/MAC logs (zero plaintext/keys), and `[WARN]` tamper rejection logs.
> > >   - `main.go` — Added drawer layout (`recalcLayout`), `formatVerboseEntries()` (per-level styling + 1-line category/circuit padding), `Ctrl+L` container toggle, `/verbose on | off`, `/circuit`, `Tab` focus-toggle & scroll, `renderVerboseDrawer` / `withVerboseDrawer`, `parseTorCircuitStatus` / `queryTorCircuitLines` / `fetchCircuitReportCmd`, `StateFatalError` view, `attachVerboseProgram`/`detachVerboseProgram`, and `Ctrl+C` wipe.
> > >   - `panic.go` — Added `vHub.Wipe()` and drawer state reset to `wipeModelMemory()`.
> > >   - `protocol_test.go` — Migrated `TestVerboseModeDoesNotLeakSessionKey` to atomic `setVerboseEnabled` / `vHub.Wipe()`.
> > >   - `go.mod` — Promoted `github.com/mattn/go-isatty` from indirect to direct require.
> > > - **Verification:**
> > >   - `go vet ./...` — Passed (`exit 0`).
> > >   - `go test -v ./...` — Passed (all 31 test suites green).
> > >   - `go build -o veil.exe .` & Linux cross-compile (`GOOS=linux GOARCH=amd64 go build ./...`) — Both passed (`exit 0`); `.\veil.exe --help` passed (`exit 0`).
> > > - **Security / Disclaimer Impact:** Strictly RAM-only diagnostic ring buffer wiped on `/panic` and `Ctrl+C`, zero raw secrets or chat plaintext logged. Experimental/unaudited disclaimer unchanged.
> > > - **Follow-Ups:** Commit & push on approval, close GitHub `#26`, and perform live two-terminal `-v` & `Ctrl+L` manual test.
> > [!abstract]- `2026-12-26` · **5 entries**
> > > [!note]- `21:25` — Manual-Test Polish: Windows Clipboard/Win+V Wipe, Safe `.onion` Copy & Full `--shred` Fix
> > > - **Category:** Security / Bug Fix / Feature / TUI
> > > - **Summary:** Closed two gaps found during manual testing of M4: added pure-Go Windows clipboard wipe (`EmptyClipboard()` + STA WinRT `IClipboardStatics2::ClearHistory()`) on `/panic`, added safe in-app `.onion` copy (`c` hotkey on host wait screen + `/copy` / `/copy peer` with `CanIncludeInClipboardHistory=0`, `CanUploadToCloudClipboard=0`, `ExcludeClipboardContentFromMonitorProcessing`), and fixed `/panic --shred` so Tor is force-terminated before shredding, Tor session artifacts (`tor-connect/`, `tor-listen/`) are shredded, CWD moves out of `~/.veil/`, and the directory itself is removed (skipping self-deletion if `veil.exe` lives inside `~/.veil/`).
> > > - **Affected Files:**
> > >   - `clipboard_windows.go`, `clipboard_other.go`, `clipboard_windows_test.go` — Pure-Go Win32/WinRT clipboard privacy & wipe helpers (via `RtlMoveMemory`, zero `unsafeptr` vet warnings, STA `RoInitialize`), non-Windows stubs, and non-destructive tests.
> > >   - `panic.go` & `panic_test.go` — Added `stopTorForPanic`, upgraded `shredVeilDir` (recursive Tor artifact shredding, CWD escape, self-exe guard, retry loop), hooked `panicClearClipboardFunc`, and added `TestSafeCopyHostWaitAndChatCommands`.
> > >   - `main.go` — Added `copyStatusMsg`, `copyClipboardFunc`, `ownOnionAddress()`, host wait `c` hotkey, `/copy` & `/copy peer`, unified `torDataDir()` via `veilConfigDir()`, and updated `/help` & `flag.Usage`.
> > >   - `go.mod` — Promoted `golang.org/x/sys v0.47.0` from indirect to direct dependency.
> > > - **Verification:**
> > >   - `go vet ./...` — Passed (`exit 0`, zero warnings).
> > >   - `go test -v ./...` — Passed (`2.506s`, all suites green incl. `TestWinRTClipboardStatics2Activation` & `TestExecutePanicShredDeletesVeilDir`).
> > >   - `go build -o veil.exe .` & Linux cross-compile (`GOOS=linux GOARCH=amd64 go build ./...`) — Both passed (`exit 0`).
> > > - **Security / Disclaimer Impact:** Mitigates Windows clipboard & unpinned `Win+V` leakage; honestly documents pinned `Win+V`, Cloud Clipboard, and manual terminal highlight limits. Experimental/unaudited disclaimer unchanged.
> > > - **Follow-Ups:** Commit & push polish batch, verify green CI, keep `veil.exe` outside `~/.veil/` for full `--shred` folder deletion, and prepare `v1.0.0-Alpha.4` release tag.
> > > [!note]- `20:36` — Completed M4: `/panic` RAM Wipe (`F12` + `--shred`) & Canary Mode (`[P4.6]`)
> > > - **Category:** Security / Feature / Tor / TUI
> > > - **Summary:** Added best-effort `/panic` + global `F12` emergency RAM wipe (closing Tor/session handles, zeroing mutable slices, clearing chat/contacts/UI & ANSI scrollback, opt-in `/panic --shred` disk erasure) and local TOFU Canary Mode (`~/.veil/canary.sha256`, `--canary-verify`, `--canary-update`, and extracted-vs-embedded `tor.exe` SHA-256 verification). Added `--canary-verify` smoke test to `ci.yml`.
> > > - **Affected Files:**
> > >   - `panic.go` & `panic_test.go` — Created `executePanic`, `wipeModelMemory`, `shredFile`, `shredVeilDir`, and unit tests.
> > >   - `canary.go` & `canary_test.go` — Created `verifyOrPinCanary`, `checkCanaryStatus`, `verifyExtractedTor`, `ErrCanaryMismatch`, `ErrTorTampered`, and unit tests.
> > >   - `main.go` — Wired `tea.KeyF12`, `/panic`, `/panic --shred`, `--canary-verify`, `--canary-update`, startup canary gate, and `extractTor()` integrity check; updated `/help` and `flag.Usage`.
> > >   - `.github/workflows/ci.yml` — Added `.\veil.exe --canary-verify` smoke test.
> > > - **Verification:**
> > >   - `go vet ./...` — Passed (`exit 0`).
> > >   - `go test -v ./...` — Passed (`2.276s`, all 21 test suites green).
> > >   - `go build -o veil.exe .` — Passed (`exit 0`); `.\veil.exe --help` & `.\veil.exe --canary-verify` (`UNPINNED`) both exited `0`.
> > > - **Security / Disclaimer Impact:** Added local tamper detection and emergency RAM wipe (honest Go GC caveat documented). Experimental/unaudited disclaimer unchanged.
> > > - **Follow-Ups:** Commit & push M4, verify green CI, perform live two-terminal smoke test, and prepare for external security audit (`[P4.7]`).
> > > [!note]- `20:28` — Completed M3: Directional HKDF-SHA256 Session Keys & Padded/Jitter Cover Traffic (`[P4.5]`)
> > > - **Category:** Crypto / Security / Feature
> > > - **Summary:** Replaced raw `SHA-256(secret)` with transcript-bound directional HKDF-SHA256 ciphers (`VEIL-SESSION-SALT-v2`, `VEIL-SESSION-C2S-v2`, `VEIL-SESSION-S2C-v2`) preventing reflection attacks, added `framing.go` (`sessionConn` with `512B` chat/control buckets, fixed `32 KiB` file chunks, CSPRNG padding, `writeMu`, `ErrFrameTampered`, and `3s`–`12s` `MsgTypeDummy` jitter cover traffic), and added a nil-safe guard in `startReader`.
> > > - **Affected Files:**
> > >   - `crypto.go` — Added `deriveSessionKeys()` with sorted transcript salt and directional stdlib `crypto/hkdf` derivation.
> > >   - `framing.go` — Created `sessionConn`, `MsgTypeDummy`, `ErrFrameTampered`, `padPlaintext`/`unpadPlaintext`, `SendFrame`/`ReadFrame`, and `StartCoverTraffic`/`StopCoverTraffic`.
> > >   - `main.go` — Migrated session handling to `*sessionConn`, started/stopped cover traffic on session lifecycle, wiped `secret`, silently discarded `MsgTypeDummy`, and guarded `startReader(nil)`.
> > >   - `protocol_test.go` — Added `TestDirectionalHKDFRejectsReflection`, `TestPaddedFramingUniformWireSizes`, and `TestCoverTrafficSilentDiscardAndConcurrency`.
> > > - **Verification:**
> > >   - `go vet ./...` — Passed (`exit 0`).
> > >   - `go test -v ./...` — Passed (`1.350s`, all 16 test suites green).
> > >   - `go build -o veil.exe .` — Passed (`exit 0`); M2 CI run `51996600258` green on GitHub Actions.
> > > - **Security / Disclaimer Impact:** Eliminated reflection/key-reuse risk across directions and obscured packet lengths/casual timing. Experimental/unaudited disclaimer unchanged.
> > > - **Follow-Ups:** Commit & push M3, then execute M4 (`[P4.6]` `/panic` RAM wipe + `F12` + Canary Mode).
> > > [!note]- `20:20` — Completed M2: KEK-DEK Envelope Vault, Encrypted `contacts.json` & `--change-passphrase` (`[P3.5]`, `[P4.4]`)
> > > - **Category:** Crypto / Security / Feature / TUI
> > > - **Summary:** Replaced standalone `identity.key` + plaintext `contacts.json` with a KEK-DEK envelope (`vault.key`, 88B Argon2id + XChaCha20-Poly1305) deriving independent stdlib `crypto/hkdf` subkeys (`VEIL-IDENTITY-v1`, `VEIL-CONTACTS-v1`), encrypted `contacts.json` at rest, added `ErrLegacyVaultDetected`, wired up `StateChangePassphrase` via both `--change-passphrase` and Main Menu (hidden in `--burner-mode`), and bypassed all three files in `--burner-mode`.
> > > - **Affected Files:**
> > >   - `vault.go` — Created KEK-DEK vault (`wipeBytes`, `sealWithKey`, `openWithKey`, `deriveSubkey`, `createVault`, `unlockVault`, `rewrapVault`, `saveEncryptedIdentity`, `loadOrCreateEncryptedIdentity`, `ErrLegacyVaultDetected`).
> > >   - `crypto.go` — Switched to `deriveKeyBytes()` and removed legacy standalone `encryptIdentity`/`decryptIdentity`.
> > >   - `contacts.go` — Encrypted `LoadContacts`/`SaveContacts`/`AddContact`/`RemoveContact` with `HKDF(rootKey, "VEIL-CONTACTS-v1")` + atomic writes; no-op on disk when `rootKey` is empty (`--burner-mode`).
> > >   - `main.go` — Stored mutable `rootKey []byte` & passphrase buffers, wired `StateChangePassphrase` (`Update`/`View`, 3rd Main Menu item), updated startup checks to `vault.key` + legacy guard, and wiped buffers on `Ctrl+C`.
> > >   - `vault_test.go`, `crypto_test.go`, `contacts_test.go`, `protocol_test.go` — Added full vault/rewrap/rotation/legacy-guard/UI tests, encrypted-contacts & zero-plaintext-on-disk assertions, and burner-mode diskless test.
> > > - **Verification:**
> > >   - `go vet ./...` — Passed (`exit 0`).
> > >   - `go test -v ./...` — Passed (`1.521s`, all 13 test suites green; local `-race` unavailable due to `CGO_ENABLED=0`, enabled on CI).
> > >   - `go build -o veil.exe .` — Passed (`exit 0`); `.\veil.exe --help` passed (`exit 0`).
> > > - **Security / Disclaimer Impact:** Eliminated plaintext `contacts.json` exposure and enabled 1-file atomic passphrase rotation; experimental/unaudited disclaimer unchanged.
> > > - **Follow-Ups:** Commit & push M2, then proceed to M3 (`[P4.5]` directional HKDF-SHA256 session keys & padded/jitter cover traffic).
> > > [!note]- `20:05` — Completed M1: Pre-Audit Bug Fixes, Unit Tests & GitHub Actions CI/CD (`[P4.2]`, `[P4.3]`)
> > > - **Category:** Bug Fix / Security / Build / Test
> > > - **Summary:** Resolved all pre-audit defects (`go vet` blockers, missing server-side `0x01`/`0x00` accept-byte signaling, `-v` session-key prefix leak & `GetInfo` gating, download filename path traversal, non-atomic `SaveContacts`), added 3 Go unit test suites (`crypto_test.go`, `contacts_test.go`, `protocol_test.go`), and added `.github/workflows/ci.yml` + `release.yml`.
> > > - **Affected Files:**
> > >   - `main.go` — Fixed 3 redundant `\n` in `flag.Usage`; wrote `0x01`/`0x00` on server-side `autoAccept` and `StateKeyMismatchWarning`; sanitized `-v` handshake output & gated `GetInfo` behind `verboseMode`; added `sanitizeDownloadName()` used by `/accept` and `autoAccept`.
> > >   - `contacts.go` — Added `veilDirOverride`, `veilConfigDir()`, and `atomicWriteFile()` (temp file + `Chmod(0600)` + `Sync()` + `Close()` + `Rename()`); refactored `SaveContacts` to use it.
> > >   - `crypto_test.go`, `contacts_test.go`, `protocol_test.go` — Added unit tests for encryption/tamper rejection, SAS symmetry, legacy migration, atomic writes, path-traversal blocking, handshake/frame round-trip, `0x01`/`0x00` accept-byte signaling, and `-v` hygiene.
> > >   - `.github/workflows/ci.yml` & `.github/workflows/release.yml` — Added push/PR CI (`go vet`, `CGO_ENABLED=1 go test -race`, Windows build, Linux→Windows cross-check) and tag-triggered Draft Release build + `SHA256SUMS`.
> > > - **Verification:**
> > >   - `go vet ./...` — Passed (`exit 0`).
> > >   - `go build -o veil.exe .` — Passed (`exit 0`); `.\veil.exe --help` passed (`exit 0`).
> > >   - `go test -v ./...` — Passed (`0.754s`, all tests/subtests green); local `go test -race` skipped because `CGO_ENABLED=0` and no local `gcc` is installed (CI runs `CGO_ENABLED=1 go test -race` on `windows-latest`).
> > > - **Security / Disclaimer Impact:** Closed 4 concrete security/correctness gaps (`0x01` hang, `-v` key prefix, download path traversal, atomic contact writes). Experimental/unaudited disclaimer remains unchanged.
> > > - **Follow-Ups:** Commit & push M1, verify green GitHub Actions CI run, then proceed to M2 (`[P3.5]` `--change-passphrase` + `[P4.4]` KEK-DEK `vault.key` envelope & encrypted `contacts.json`).

#### September
> [!example]- **Week 3** · 1 day · 1 entry
> > [!abstract]- `2026-09-21` · **1 entry**
> > > [!note]- `19:26` — Implemented `-v` Verbose Diagnostic Mode (Uncommitted)
> > > - **Category:** Feature / Tor / Crypto *(Reconstructed from uncommitted `main.go` & walkthrough)*
> > > - **Summary:** Added `-v` flag, `verboseMode` global, dim-cyan `verboseStyle`, `vlog()` (stderr-only, zero disk writes), and `shortHex()`, instrumenting `startTorCmd()` (`GetInfo("address")` / `GetInfo("circuit-status")`), `createOnionCmd()`, `dialPeerCmd()`, and the 8-step `performHandshake()` trace.
> > > - **Affected Files:**
> > >   - `main.go` — Added `encoding/hex`, `verboseMode`, `vlog()`, `shortHex()`, `-v` flag & usage text, and diagnostic instrumentation (+137 lines uncommitted).
> > > - **Verification:**
> > >   - `go vet ./...` — Current baseline (`2026-12-26`) exited `1`: 3 redundant `\n` in `fmt.Println` inside `flag.Usage` (`main.go:1795`, `1804`, `1812`).
> > >   - `go build ./...` — Historical `go build -o veil.exe .` exited `0` (`2026-09-21`); `.\veil.exe --help` listed `-v`.
> > >   - `go test ./...` — Current baseline (`2026-12-26`) exited `1` (blocked by the same `flag.Usage` vet errors; no `*_test.go` files exist yet).
> > > - **Security / Disclaimer Impact:** Unaudited disclaimer unchanged. Audit observation: `main.go:1998` prints 8 bytes of the derived `SHA-256(ECDH)` session key; tracked in [[Important Reminders & Follow-Ups]] to omit/replace before external audit.
> > > - **Follow-Ups:** Live-test `.\veil.exe -v --listen` and `-v --connect`; sanitize session-key prefix in `vlog()`; gate `GetInfo` calls behind `if verboseMode`.

> [!example]- **Week 2** · 1 day · 1 entry
> > [!abstract]- `2026-09-10` · **1 entry**
> > > [!note]- `14:08` — Implemented ASCII Splash Screen, `--quiet` Flag & Startup Flow (`a80602f`)
> > > - **Category:** TUI / Feature *(Reconstructed from Git `a80602f` & chat summary)*
> > > - **Summary:** Added `StateSplash` (`750ms` `splashTickMsg`) displaying a Lipgloss-styled ASCII `"VEIL"` banner inside Bubble Tea, skipped on CLI fast-track modes (`--listen` / `--connect`) or `--quiet`, and resolved the direct `.exe` double-click black-screen bug on Tor startup.
> > > - **Affected Files:**
> > >   - `main.go` — Added `StateSplash`, `splashTickMsg`, `quietMode`/`nextState`, `--quiet` flag, and splash rendering/transition logic (`+130/-22` lines).
> > > - **Verification:**
> > >   - `go vet ./...` — Not recorded at commit time (reconstructed).
> > >   - `go build ./...` — Not recorded at commit time; user verified direct `.exe` and terminal launches working afterward.
> > >   - `go test ./...` — Not recorded at commit time (reconstructed).
> > > - **Security / Disclaimer Impact:** UI-only change; cryptographic and Tor behavior unchanged.
> > > - **Follow-Ups:** None (commit also initialized the original flat `Veil_Obsidian_Vault/`, later restructured on `2026-12-24`).

#### August
> [!example]- **Week 4** · 1 day · 2 entries
> > [!abstract]- `2026-08-23` · **2 entries**
> > > [!note]- `17:48` — Implemented SAS Verification Modal & TOFU Key Pinning (`c73bbec`, `12c9132`)
> > > - **Category:** Crypto / Security / TUI *(Reconstructed from Git `c73bbec`, `12c9132`)*
> > > - **Summary:** Added domain-separated (`VEIL-SAS-v1`) 4-token NATO SAS & hex fingerprint generation (`generateSAS`), upgraded `contacts.json` to store `PubKey` & `Verified` with legacy `map[string]string` migration, wired `/sas` & `/verify` to an interactive confirmation modal with post-verify nickname save prompt, added inline verification badges, and implemented `StateKeyMismatchWarning` for key changes.
> > > - **Affected Files:**
> > >   - `crypto.go` — Added `natoAlphabet` and `generateSAS()` (`+38` lines).
> > >   - `contacts.go` — Added `Contact` struct, `PubKey`/`Verified` persistence, and legacy map fallback (`+46/-17` lines).
> > >   - `main.go` — Added `StateKeyMismatchWarning`, `showSASModal`, `sasPromptSaveContact`, `/sas`/`/verify` modal UI, silent verified reconnect, and contact verification badges (`+304/-53` lines).
> > > - **Verification:**
> > >   - `go vet ./...` — Not recorded at commit time (reconstructed).
> > >   - `go build ./...` — Not recorded at commit time (reconstructed).
> > >   - `go test ./...` — Not recorded at commit time (reconstructed).
> > > - **Security / Disclaimer Impact:** Strengthened authentication with optional out-of-band SAS and TOFU pinning; unaudited disclaimer remains required. Audit noted `contacts.json` is plaintext and server-side `autoAccept` / `StateKeyMismatchWarning` skip writing the `0x01` accept byte.
> > > - **Follow-Ups:** Fix missing `0x01` byte on server-side `autoAccept` / mismatch continuation; evaluate encrypting `contacts.json`.
> > > [!note]- `11:36` — Scaffolded `--change-passphrase` CLI Flag & State (`ff749d7`)
> > > - **Category:** Feature / Refactor *(Reconstructed from Git `ff749d7` & source check)*
> > > - **Summary:** Registered `--change-passphrase` flag and `StateChangePassphrase` model fields (`changePassStep`, `changePassCurrent`, `changePassNew`) in `main.go`, leaving `Update()` and `View()` handlers unwired (tracked as a known issue).
> > > - **Affected Files:**
> > >   - `main.go` — Added flag parsing and initial state routing (`+6` lines).
> > > - **Verification:**
> > >   - `go vet ./...` — Not recorded at commit time (reconstructed).
> > >   - `go build ./...` — Not recorded at commit time (reconstructed).
> > >   - `go test ./...` — Not recorded at commit time (reconstructed).
> > > - **Security / Disclaimer Impact:** No change to active cryptography; feature is non-functional until UI handlers are implemented.
> > > - **Follow-Ups:** Implement `StateChangePassphrase` `Update()` and `View()` flow to verify current passphrase and re-encrypt `identity.key`.

> [!example]- **Week 2** · 1 day · 3 entries
> > [!abstract]- `2026-08-14` · **3 entries**
> > > [!note]- `08:08` — Added Contacts Menu Management (`Ctrl+S`/`Ctrl+D`) & Header Update (`1533b75`, `51e4496`)
> > > - **Category:** TUI / Feature *(Reconstructed from Git `1533b75`, `51e4496`)*
> > > - **Summary:** Expanded `StateInputAddress` with inline nickname saving (`Ctrl+S`) and deletion (`Ctrl+D`) directly from the Join screen, and updated the copyright holder header in `main.go`.
> > > - **Affected Files:**
> > >   - `main.go` — Added `joinSavingContact`, `joinNickInput`, `joinStatusMsg`, and `Ctrl+S`/`Ctrl+D` handlers (`+109/-4` lines); updated header (`51e4496`).
> > > - **Verification:**
> > >   - `go vet ./...` — Not recorded at commit time (reconstructed).
> > >   - `go build ./...` — Not recorded at commit time (reconstructed).
> > >   - `go test ./...` — Not recorded at commit time (reconstructed).
> > > - **Security / Disclaimer Impact:** UI-only change; no crypto or Tor protocol change.
> > > - **Follow-Ups:** None.
> > > [!note]- `07:46` — Added `--auto-accept` Whitelist & `/help` Slash Command (`4fa152e`, `c4b4969`)
> > > - **Category:** Feature / TUI *(Reconstructed from Git `4fa152e`, `c4b4969`)*
> > > - **Summary:** Added `--auto-accept` to bypass prompts for saved contacts (connections and file offers) and implemented the `/help` in-session command listing available slash operations.
> > > - **Affected Files:**
> > >   - `main.go` — Added `autoAccept` flag/checks (`+47/-2` lines) and `/help` handler (`+15` lines).
> > > - **Verification:**
> > >   - `go vet ./...` — Not recorded at commit time (reconstructed).
> > >   - `go build ./...` — Not recorded at commit time (reconstructed).
> > >   - `go test ./...` — Not recorded at commit time (reconstructed).
> > > - **Security / Disclaimer Impact:** Auto-accept trusts saved contacts automatically. Audit later noted server-side `autoAccept` omits writing the `0x01` acceptance byte back to `dialPeerCmd`.
> > > - **Follow-Ups:** Fix missing `0x01` accept byte on server-side `autoAccept`.
> > > [!note]- `06:55` — Implemented Encrypted P2P File Transfer (`/send`, `/accept`, `/reject`) & `--help` (`c6e539c`)
> > > - **Category:** Feature / Crypto / TUI *(Reconstructed from Git `c6e539c`)*
> > > - **Summary:** Implemented offer/accept/reject file transfer over the existing AEAD frame channel using `32 KiB` chunks (`MsgTypeFileOffer`, `MsgTypeFileResponse`, `MsgTypeFileChunk`), live progress bar with speed and ETA, and custom styled `--help` CLI output.
> > > - **Affected Files:**
> > >   - `main.go` — Added `FileOfferPayload`, `TransferState`, `sendFileChunksCmd`, `renderProgressBar`, `formatSize`, `/send`/`/accept`/`/reject` handlers, and `flag.Usage` (`+408/-18` lines).
> > > - **Verification:**
> > >   - `go vet ./...` — Not recorded at commit time (reconstructed).
> > >   - `go build ./...` — Not recorded at commit time (reconstructed).
> > >   - `go test ./...` — Not recorded at commit time (reconstructed).
> > > - **Security / Disclaimer Impact:** File chunks reuse per-frame XChaCha20-Poly1305 encryption. Audit noted receiver should apply `filepath.Base(offer.Name)` to prevent path traversal outside `~/Downloads/`.
> > > - **Follow-Ups:** Sanitize incoming filenames with `filepath.Base`.

> [!example]- **Week 1** · 1 day · 1 entry
> > [!abstract]- `2026-08-07` · **1 entry**
> > > [!note]- `00:37` — Implemented Encrypted Persistent Identity (`identity.key`) & `--burner-mode` (`1952cce`)
> > > - **Category:** Crypto / Security / Feature *(Reconstructed from Git `1952cce` & Aug 6 PDF)*
> > > - **Summary:** Resolved the broken-contacts architectural flaw (ephemeral-only `.onion` addresses changing every launch) by introducing `~/.veil/identity.key` (`0600`) encrypted with Argon2id (`t=3`, `m=64 MiB`, `p=4`) + XChaCha20-Poly1305 (24-byte nonce), plus `--burner-mode` for one-time RAM-only identities.
> > > - **Affected Files:**
> > >   - `crypto.go` — Created with `deriveKey`, `encryptIdentity`, and `decryptIdentity` (`+81` lines).
> > >   - `main.go` — Added `StateCreatePassphrase`, `StateEnterPassphrase`, `--burner-mode`, and `identityKeyPath()` (`+209/-24` lines).
> > > - **Verification:**
> > >   - `go vet ./...` — Not recorded at commit time (reconstructed).
> > >   - `go build ./...` — Not recorded at commit time (reconstructed).
> > >   - `go test ./...` — Not recorded at commit time (reconstructed).
> > > - **Security / Disclaimer Impact:** Changed identity storage from zero-disk to passphrase-encrypted key at rest; PFS preserved via ephemeral X25519 session keys. Released as `v1.0.0-alpha.2`.
> > > - **Follow-Ups:** Add unit tests for `encryptIdentity` / `decryptIdentity` in `crypto.go`.

#### July
> [!example]- **Week 5** · 1 day · 1 entry
> > [!abstract]- `2026-07-31` · **1 entry**
> > > [!note]- `00:26` — Implemented Local Contact Alias System & Navigable Contacts UI (`fe82fcd`)
> > > - **Category:** Feature / TUI *(Reconstructed from Git `fe82fcd`)*
> > > - **Summary:** Created `contacts.go` for local nickname-to-`.onion` persistence (`~/.veil/contacts.json`, `0600`) and added arrow-key navigable `Saved Contacts` list with `Tab` focus toggle on the Join screen, plus `/add` and `/remove` slash commands.
> > > - **Affected Files:**
> > >   - `contacts.go` — Created initial contact storage and lookup helpers (`+85` lines).
> > >   - `main.go` — Added `contactItem`, `contactsList`, `buildContactsList`, `Tab` toggle, and `/add`/`/remove` commands (`+374/-89` lines).
> > > - **Verification:**
> > >   - `go vet ./...` — Not recorded at commit time (reconstructed).
> > >   - `go build ./...` — Not recorded at commit time (reconstructed).
> > >   - `go test ./...` — Not recorded at commit time (reconstructed).
> > > - **Security / Disclaimer Impact:** Introduced plaintext `~/.veil/contacts.json` on disk; highlighted necessity of persistent identities (`1952cce`).
> > > - **Follow-Ups:** Upgrade contacts to persistent identity keys (done `2026-08-07`) and eventually encrypt `contacts.json`.

> [!example]- **Week 3** · 1 day · 2 entries
> > [!abstract]- `2026-07-18` · **2 entries**
> > > [!note]- `04:05` — Completed Phase 2 Bubble Tea TUI & Tracked Embedded `tor.exe` (`2ee7ac3`, `9fb7a0d`, `8835eba`)
> > > - **Category:** TUI / Build *(Reconstructed from Git `2ee7ac3`, `9fb7a0d`, `8835eba`)*
> > > - **Summary:** Migrated the CLI interface to a full Charm Bubble Tea / Bubbles / Lipgloss TUI with menu, address input, loading spinners, connection prompt, and scrollable chat viewport; updated `.gitignore` to track `tor.exe` (`10,215,424` bytes) for reproducible `go:embed` builds (`v1.0.0-alpha`).
> > > - **Affected Files:**
> > >   - `main.go` — Rebuilt UI on Bubble Tea state machine (`+250` in `2ee7ac3`, `+819/-332` in `9fb7a0d`).
> > >   - `go.mod` / `go.sum` — Added Bubble Tea, Bubbles, and Lipgloss dependencies.
> > >   - `tor.exe` / `.gitignore` — Tracked embedded Windows Tor binary.
> > > - **Verification:**
> > >   - `go vet ./...` — Not recorded at commit time (reconstructed).
> > >   - `go build ./...` — Not recorded at commit time (reconstructed).
> > >   - `go test ./...` — Not recorded at commit time (reconstructed).
> > > - **Security / Disclaimer Impact:** Embedded Tor binary must be maintained against Tor Project advisories with GPG verification.
> > > - **Follow-Ups:** Track Tor Expert Bundle updates in [[Important Reminders & Follow-Ups]].
> > > [!note]- `03:00` — Embedded Tor Binary (`go:embed`), Authenticated Handshakes & Windows Icons (`84e8dba`, `4af6f7b`)
> > > - **Category:** Tor / Crypto / Build *(Reconstructed from Git `84e8dba`, `4af6f7b`)*
> > > - **Summary:** Integrated `//go:embed tor.exe` with role-separated extraction directories, added Ed25519 signature authentication to the X25519 handshake with dialer `.onion` binding verification, added peer accept/reject logic, and committed Windows `.syso` icon/manifest resources (`386` and `amd64`).
> > > - **Affected Files:**
> > >   - `main.go` — Embedded Tor extraction, Ed25519-authenticated handshake, and accept/reject byte (`+214/-64` lines).
> > >   - `rsrc_windows_386.syso` / `rsrc_windows_amd64.syso` — Windows icon & manifest resources.
> > > - **Verification:**
> > >   - `go vet ./...` — Not recorded at commit time (reconstructed).
> > >   - `go build ./...` — Not recorded at commit time (reconstructed).
> > >   - `go test ./...` — Not recorded at commit time (reconstructed).
> > > - **Security / Disclaimer Impact:** Added cryptographic peer identity binding against active MITM attacks.
> > > - **Follow-Ups:** Keep experimental/unaudited disclaimer visible.

> [!example]- **Week 2** · 1 day · 2 entries
> > [!abstract]- `2026-07-10` · **2 entries**
> > > [!note]- `21:44` — Phase 1 Steps 3–4: Tor P2P Chat, X25519 Handshake & XChaCha20-Poly1305 E2EE (`44dd5c0`, `b5525f8`, `ea2995b`)
> > > - **Category:** Crypto / Tor *(Reconstructed from Git `44dd5c0`, `b5525f8`, `ea2995b`)*
> > > - **Summary:** Built bidirectional P2P chat over Tor via stdin/stdout, redirected Tor logs to file to suppress console noise, and layered X25519 ECDH + XChaCha20-Poly1305 end-to-end encryption over the Tor stream.
> > > - **Affected Files:**
> > >   - `main.go` — P2P Tor messaging loop, log redirection, X25519 key exchange, and AEAD stream encryption.
> > >   - `go.mod` / `go.sum` — Added `golang.org/x/crypto`.
> > > - **Verification:**
> > >   - `go vet ./...` — Not recorded at commit time (reconstructed).
> > >   - `go build ./...` — Not recorded at commit time (reconstructed).
> > >   - `go test ./...` — Not recorded at commit time (reconstructed).
> > > - **Security / Disclaimer Impact:** Initial E2EE layer established (ephemeral identities only at this stage; no Ed25519 handshake auth yet).
> > > - **Follow-Ups:** Add Ed25519 identity signature binding (completed `2026-07-18`).
> > > [!note]- `20:55` — Phase 1 Steps 1–2: Ed25519 Identity & Embedded Tor v3 Onion Service (`e1362ad`, `2f0b0b2`)
> > > - **Category:** Tor / Crypto *(Reconstructed from Git `e1362ad`, `2f0b0b2`)*
> > > - **Summary:** Initialized Go module, generated Ed25519 keypairs with `.onion` address preview, and bootstrapped an embedded Tor daemon and v3 Onion Service using `cretz/bine`.
> > > - **Affected Files:**
> > >   - `main.go` — Initial Ed25519 generation and `bine` Tor v3 listener.
> > >   - `go.mod` / `go.sum` — Initialized `github.com/GNU-LuxTech/Veil` and added `github.com/cretz/bine`.
> > > - **Verification:**
> > >   - `go vet ./...` — Not recorded at commit time (reconstructed).
> > >   - `go build ./...` — Not recorded at commit time (reconstructed).
> > >   - `go test ./...` — Not recorded at commit time (reconstructed).
> > > - **Security / Disclaimer Impact:** Prototype foundation; unaudited personal project.
> > > - **Follow-Ups:** Add bidirectional chat and E2EE framing.
