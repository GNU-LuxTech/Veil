---
authors: [Mattia]
date: 2026-12-24
time: "02:28"
tags: [agy, memory, work-log, changelog, veil]
status: active
---

Back to [[Project Summary]]. Related: [[AGY - Instructions]], [[AGY - Active Development Memory]].

# AGY — Memory (Governance & Documentation Log)

## 1. Structure & Usage Convention

This log tracks **non-code** work for `GNU-LuxTech/Veil`: vault organization, governance rules, documentation synchronization, technical specifications, release notes, and operational reminders.

Active Go, Bubble Tea TUI, cryptography, Tor/`bine`, build, and bug-fix changes belong in [[AGY - Active Development Memory]] — never duplicate entries across both logs.

Entries follow the 5-tier reverse-chronological hierarchy defined in [[AGY - Instructions]] Section 2.3 (`Year` → `Month` → `Week ceil(day / 7)` → `Day` → `Entry`), newest first.

### Template A
```markdown
> > > [!note]- `HH:mm` — <Concise Title>
> > > - **Category:** Governance / Documentation / Vault Structure / Spec Update
> > > - **Summary:** <1–2 sentence overview of what changed and why.>
> > > - **Affected Notes / Files:**
> > >   - `path/to/file.md` — <what changed>
> > > - **Verification:** <link checks, structure checks, or constraints verified>
> > > - **Follow-Ups:** <none, or concrete next items>
```

---

## 2. Work Log (Newest First)

### 2026
#### December
> [!example]- **Week 5** · 1 day · 2 entries
> > [!abstract]- `2026-12-29` · **2 entries**
> > > [!note]- `19:50` — Upgraded Rule 12 & `Veil_Promo` to Zero-Plaintext KeePassXC RAM Secret Injection (`v2`)
> > > - **Category:** Governance / Security / Release Engineering
> > > - **Summary:** Eliminated plaintext API key / OAuth files from the release promo workflow by upgrading `Veil_Promo` scripts (`generate_elevenlabs_vo.py`, `upload_youtube.py`) to read credentials strictly from RAM environment variables injected via `scripts/run-with-keepass.ps1` (`keepassxc-cli.exe` with masked master-password prompt, encrypted `youtube_token.json` round-trip back into `Veil/YouTube`, and `finally` memory/temp-file wiping), amended **Rule 12** (`v2` per Rule 3) and **Step E** in [[CI-CD & Release Pipeline]], and strengthened `.agents/rules/veil-core.md` and `veil-release.md` so AGY never touches `.kdbx` vaults and hands Mattia `npm run kp:*` commands for his own terminal.
> > > - **Affected Notes / Files:**
> > >   - `AGY Governance & Engineering Log/AGY - Instructions.md` — Amended Rule 12 to `v2` (`updated -> 2026-12-29 19:50`) with cascading `Version History` callout (Rule 3).
> > >   - `Core Technical Specifications/CI-CD & Release Pipeline.md` — Updated Step E runbook to human-run `npm run kp:elevenlabs` and `npm run kp:youtube`.
> > >   - `../.agents/rules/veil-core.md` & `veil-release.md` — Added explicit KeePassXC AI-isolation guardrail forbidding AGY from reading `.kdbx`/keyfiles or executing secret-bearing `npm run kp:*` commands.
> > >   - `../Veil_Promo/` — Added `scripts/run-with-keepass.ps1`, upgraded `generate_elevenlabs_vo.py` & `upload_youtube.py` to RAM-only env vars, added `npm run kp:*` scripts, `*.kdbx`/`*.keyx` `.gitignore` guards, and updated `README.md`.
> > > - **Verification:** Verified Python `py_compile`, PowerShell parser AST check on `run-with-keepass.ps1`, non-secret dry-runs (`voiceover:elevenlabs:dry`, `upload:youtube:dry`), Rule 3 version history, exact Week 5 (`1 day · 2 entries`) and `2026-12-29` (`2 entries`) counters, and zero mutating Git commands run (Rule 8).
> > > - **Follow-Ups:** Mattia tests `npm run kp:elevenlabs:dry` and `npm run kp:youtube:auth` in his own terminal; commit `Veil_App` governance updates and initialize `Veil_Promo` private Git repo on approval.
> > > [!note]- `05:00` — Added Rule 12 (Release Promo Videos & YouTube Draft Publishing), Step E & Workspace Rule
> > > - **Category:** Governance / Release Engineering / Documentation
> > > - **Summary:** Added **Rule 12** (`Release Promo Videos, Automated ElevenLabs Sync & YouTube Draft Publishing`) to [[AGY - Instructions]], added **Step E** to [[CI-CD & Release Pipeline]], updated `Rules 1–12` references in [[Project Summary]], and created the auto-loaded workspace rule `.agents/rules/veil-release.md` alongside the new sibling private Remotion studio `Veil_Promo/` (with ElevenLabs API + `F:\Softwares\faster-whisper\` alignment, custom `1280×720` thumbnail, and YouTube Data API v3 Private-draft uploader using credentials isolated strictly in `%USERPROFILE%\.veil-promo\`).
> > > - **Affected Notes / Files:**
> > >   - `AGY Governance & Engineering Log/AGY - Instructions.md` — Added Rule 12 (`2026-12-29 05:00 by Mattia`).
> > >   - `Core Technical Specifications/CI-CD & Release Pipeline.md` — Added Step E (post-release promo prompt, ElevenLabs/Remotion render, and Private YouTube draft upload runbook).
> > >   - `Master Hubs & Overview/Project Summary.md` — Synced `Rules 1–12` references in Section 2 and Section 5.
> > >   - `../.agents/rules/` *(new, workspace root)* — Auto-loaded Antigravity router rules (`veil-core.md` `always_on`; `veil-app.md`, `veil-website.md`, `veil-release.md` `model_decision`) pointing to canonical Obsidian `AGY - Instructions.md` hubs and zero-secrets boundaries.
> > >   - `../Veil_Promo/` *(new, separate private repo)* — Created flagship `16:9`/`9:16` Remotion promo studio, ElevenLabs API sync, `1280×720` thumbnail composition, and YouTube Data API v3 draft uploader.
> > > - **Verification:** Verified Rule 1–7 formatting, exact Week 5 (`1 day · 1 entry`) and `2026-12-29` (`1 entry`) counters, zero broken `[[WikiLinks]]`, zero credentials inside any repository, and zero mutating Git commands run (Rule 8).
> > > - **Follow-Ups:** Configure `%USERPROFILE%\.veil-promo\elevenlabs.json` and `youtube_client_secret.json` when ready; initialize private Git remote for `Veil_Promo/` and commit `Veil_App` governance updates upon Mattia's consent.
> [!example]- **Week 4** · 4 days · 20 entries
> > [!abstract]- `2026-12-28` · **7 entries**
> > > [!note]- `23:52` — Prepared `v1.0.0-Alpha.6` Release, `Veil_Website` Changelog + Widget & Vault Promotion
> > > - **Category:** Release Engineering / Documentation / Governance
> > > - **Summary:** Committed `#41` (`0eaf7b5`) and pushed `8d4e866..0eaf7b5` to `GNU-LuxTech/Veil` `main`, confirmed green GitHub Actions `CI` (`52402457345`, all 11 packages with `-race`), verified `#41` auto-closed and moved to `Done` on **Veil Roadmap** (while tracking `/ping` as `#42` `Todo`), tagged & pushed `v1.0.0-Alpha.6` (`release.yml` run `52402700632`, `21.6 MB` `veil.exe`, SHA-256 `0cdaadfa3e70979ea6f3baf791491aaa854294c43e76dd0341ce61fd717921a5` locally verified `HASH_MATCH=True`), authored `Veil_Website` `v1.0.0-alpha.6.md` + 5-step interactive widget (`alpha6-rooms-opsec.json`) + homepage sync, promoted [[v1.0.0-alpha.6]] in the vault, and staged clean signing artifacts (`veil.exe`, `SHA256SUMS`, `release-stub.md`) in `Release_Staging/v1.0.0-Alpha.6/` for Mattia's offline PGP signature.
> > > - **Affected Notes / Files:**
> > >   - `Active Development/Releases/v1.0.0-alpha.6.md` *(new)* — Promoted active release note (`authors: [Mattia]`, verified `21.6 MB` & `SHA256SUMS` hash, canonical website link).
> > >   - `Master Hubs & Overview/Project Summary.md` & `Active Development/Releases/v1.0.0-alpha.5.md` — Registered and cross-linked [[v1.0.0-alpha.6]].
> > >   - `Veil_Website` — Added `content/changelog/v1.0.0-alpha.6.md`, `content/changelog/widgets/alpha6-rooms-opsec.json`, updated `Website/index.html` (`v1.0.0-Alpha.6` badges, balanced 13-row CLI/command cards, roadmap), and rebuilt generated changelog/RSS/sitemap artifacts.
> > > - **Verification:** Verified green `CI` (`52402457345`) & `release.yml` (`52402700632`), exact local SHA-256 match (`HASH_MATCH=True`), `build-changelog.mjs --check`, zero-inline CSP audit, `wrangler deploy --dry-run`, zero broken `[[WikiLinks]]` across both vaults, and exact Week 4 / Day counters.
> > > - **Follow-Ups:** Mattia offline PGP-signs `SHA256SUMS` in `Release_Staging/v1.0.0-Alpha.6/` → upload `SHA256SUMS.asc`, commit & push `Veil_Website` + `Veil_App` vault release note on approval, apply `release-stub.md` to Draft Release, and publish `v1.0.0-Alpha.6`.
> > > [!note]- `23:24` — Logged Post-`v1.0.0` `Decentralized Tor Forum & Sibling Product Exploration` Draft Spec
> > > - **Category:** Strategy / Spec Update / Vault Structure
> > > - **Summary:** Captured the long-term strategic brainstorm for a classic Tor/Ed25519 encrypted Forum/BBS sibling product (product separation from Veil's RAM-only messenger, GPLv3 sole-author dual-licensing & third-party PR considerations, open-client vs. managed-hosting/anti-spam monetization analysis, legal hosting research questions, and locked sequencing: ship `Veil v1.0.0-Alpha.6 → v1.0.0` + future GUI first, then explore the forum in its own separate repo) as a `status: draft` vault note and registered it in [[Project Summary]] (Rule 6).
> > > - **Affected Notes / Files:**
> > >   - `Core Technical Specifications/Decentralized Tor Forum & Sibling Product Exploration.md` *(new)* — Created `status: draft` exploration note (`authors: [Mattia]`, backlinked to [[Project Summary]]).
> > >   - `Master Hubs & Overview/Project Summary.md` — Registered [[Decentralized Tor Forum & Sibling Product Exploration]] in Section 2 tree, Section 4 Horizon, and Section 5 Vault Notes Map (Rule 6).
> > > - **Verification:** Verified Rule 1 frontmatter (`authors: [Mattia]`), Rule 6 registration, exact Week 4 (`4 days · 19 entries`) and `2026-12-28` (`6 entries`) counters, zero broken `[[WikiLinks]]`, and zero mutating Git commands run.
> > > - **Follow-Ups:** Revisit after `Veil v1.0.0` ships; research legal/hosting implications and community-hub vs. decentralized-feed architecture.
> > > [!note]- `20:13` — Promoted `Ephemeral Group Rooms & Lobby Architecture` Spec (`#40`) & Synced Docs/Vault Hubs
> > > - **Category:** Spec Update / Documentation / Project Tracking
> > > - **Summary:** Created GitHub Issue `#40` (`[Feature] Ephemeral Group Rooms & Lobby Architecture (Star Hub + Ed25519 Author Signatures)`, Milestone `#6` `Refinements & Polish`, Project v2 `#6` `Veil Roadmap`, Status `In Progress`), promoted [[Ephemeral Group Rooms & Lobby Architecture]] from `status: draft` to `status: active` matching the shipped `v1.0.0-Alpha.6` wire/crypto/TUI design, and synchronized root `README.md`, vault [[README]], [[Project Summary]], [[TUI Architecture & Engineering Decisions]], and [[Cryptography & Identity Architecture]] (including honest Star Hub threat-model disclosure).
> > > - **Affected Notes / Files:**
> > >   - `Core Technical Specifications/Ephemeral Group Rooms & Lobby Architecture.md` — Promoted `status: active` (original `authors: [Mattia]`, `date: 2026-12-28`, `time: "01:52"` preserved); documented AEAD `SessionHello`/`SessionDecision`, `VEIL-FULL-v1`, `VEIL-ROOM-KNOCK-v1`, `(joinEpoch, seq)` `VEIL-ROOM-MSG-v1`, `VEIL-ROOM-ROSTER-v1`, `VEIL-ID-FP-v1`, `StateRoomKnock`, room commands, and Host threat model.
> > >   - `README.md` & `Master Hubs & Overview/README.md` — Synced Ephemeral Group Rooms features, AEAD Handshake Mermaid diagram, `--room`/`--max-peers` flags, room usage & slash commands, Star Hub threat-model caveat, and Active Refinements checklist (Rule 5).
> > >   - `Master Hubs & Overview/Project Summary.md` — Added `internal/room/` (10 internal packages), updated TUI to 16 states, updated What Veil Is NOT / Threat Model / Active Refinements (`#40`), and synced Section 5 Vault Notes Map (Rule 6).
> > >   - `Core Technical Specifications/TUI Architecture & Engineering Decisions.md` & `Cryptography & Identity Architecture.md` — Synced 16-state machine (`StateRoomKnock`, `Host a Room (Lobby)`, room slash commands), AEAD `SessionHello`/`SessionDecision`, `VEIL-ID-FP-v1`, and `0x10`–`0x16` wire framing table.
> > >   - GitHub `GNU-LuxTech/Veil` — Opened Issue `#40` (`enhancement`, `crypto`, `tor`, `security`, `tui`) and linked to Project v2 `#6` (`Veil Roadmap`, `In Progress`).
> > > - **Verification:** Verified zero broken `[[WikiLinks]]` across `Veil_Obsidian_Vault/`, Rule 1 immutable frontmatter preserved, exact Week 4 / Day counters across both logs, and zero mutating Git commands run.
> > > - **Follow-Ups:** Commit & push `#40` + docs on Mattia's approval; close `#40` and mark `Done` on `Veil Roadmap` after push.
> > > [!note]- `19:09` — Synced Stale Docs & Technical Specs to `v1.0.0-Alpha.5` and Removed Stray `veil.exe~`
> > > - **Category:** Documentation / Repository Hygiene
> > > - **Summary:** Cleaned up stale pre-`Alpha.4`/`Alpha.5` references uncovered during the full parent-workspace scan (Handshake Mermaid diagrams, encrypted `contacts.json` note, Threat Model summary, and Active Refinements roadmap across root `README.md`, vault [[README]], [[Project Summary]], [[Cryptography & Identity Architecture]], and [[SAS Verification & TOFU Key Pinning]]) and deleted the stray gitignored `veil.exe~` backup binary from `Veil_App/`.
> > > - **Affected Notes / Files:**
> > >   - `README.md` & `Master Hubs & Overview/README.md` — Synced Identity paragraph (`vault.key` envelope), updated Handshake Mermaid diagram from `SHA-256` to directional `HKDF-SHA256`, and checked off `v1.0.0-Alpha.5` Active Refinements.
> > >   - `Master Hubs & Overview/Project Summary.md` — Updated Section 3 Threat Model caveats (removing outdated plaintext `contacts.json` and no-padding notes) and synced Section 4 Active Refinements (`#26`–`#38`, `v1.0.0-Alpha.5`).
> > >   - `Core Technical Specifications/Cryptography & Identity Architecture.md` — Updated Section 3 Mermaid diagram note from `SHA-256(secret)` to directional `HKDF-SHA256`.
> > >   - `Core Technical Specifications/SAS Verification & TOFU Key Pinning.md` — Updated Section 4 `contacts.json` storage note from plaintext to M2 `HKDF-SHA256` + `XChaCha20-Poly1305` encryption at rest.
> > >   - `veil.exe~` — Removed untracked backup binary from repo root (`veil.exe` untouched).
> > > - **Verification:** Verified zero broken `[[WikiLinks]]` across `Veil_Obsidian_Vault/`, exact Week 4 (`4 days · 17 entries`) and `2026-12-28` (`4 entries`) counters, original note frontmatter preserved, and zero mutating Git commands run.
> > > - **Follow-Ups:** Review and commit doc cleanup on approval before scoping `v1.0.0-Alpha.6`.
> > > [!note]- `16:33` — Prepared `v1.0.0-Alpha.5` Release, `Veil_Website` Changelog + Interactive Widget & Vault Promotion
> > > - **Category:** Release Engineering / Documentation / Governance
> > > - **Summary:** Pushed 17 commits to `GNU-LuxTech/Veil` `main` (`0dc08b1..97ad8cb`), confirmed green `CI` (`52325983667`), auto-closed `#32`–`#38` and marked them `Done` on **Veil Roadmap**, tagged `v1.0.0-Alpha.5` (`release.yml` run `52326260129`, `20.4 MB` `veil.exe`, SHA-256 `af9262af791208eefe4c107b9fee83827fcbcc3239e7a24e6b996e5edd18a260` locally verified), authored `Veil_Website` changelog + 5-step interactive widget (`alpha5-tui-lifecycle`) + homepage version/CLI/roadmap sync (`build-changelog.mjs --check` passing), promoted [[v1.0.0-alpha.5]] in the vault (retiring `Draft v1.0.0-alpha.5.md`), and staged clean signing artifacts (`veil.exe`, `SHA256SUMS`, `release-stub.md`) for Mattia's offline PGP signature.
> > > - **Affected Notes / Files:**
> > >   - `Active Development/Releases/v1.0.0-alpha.5.md` — Promoted active release note (`authors: [Mattia]`, verified `20.4 MB` & `SHA256SUMS` hash, canonical website link).
> > >   - `Active Development/Releases/Draft v1.0.0-alpha.5.md` — Removed superseded staging draft and converted retired historical log WikiLinks to inline code spans.
> > >   - `Master Hubs & Overview/Project Summary.md`, `v1.0.0-alpha.4.md`, `Ephemeral Group Rooms & Lobby Architecture.md` — Registered and cross-linked [[v1.0.0-alpha.5]].
> > >   - `Veil_Website` — Added `content/changelog/v1.0.0-alpha.5.md`, `content/changelog/widgets/alpha5-tui-lifecycle.json`, updated `Website/index.html` (v1.0.0-Alpha.5 badges, `/nuke` + `/clear` + `/verbose`/`/circuit` CLI rows, roadmap refinements), and rebuilt all 8 generated changelog/RSS/sitemap artifacts.
> > > - **Verification:** Verified green `CI` & `release.yml`, exact local SHA-256 match (`MATCH=True`), `build-changelog.mjs --check` drift-free output, zero broken `[[WikiLinks]]` across `Veil_Obsidian_Vault/`, and exact Week 4 / Day counters.
> > > - **Follow-Ups:** Mattia offline PGP-signs `SHA256SUMS` → upload `SHA256SUMS.asc`, commit & push `Veil_Website` + `Veil_App` vault promotion on approval, apply `release-stub.md` to Draft Release, and publish `v1.0.0-Alpha.5`.
> > > [!note]- `01:56` — Logged `Ephemeral Group Rooms & Lobby Architecture` Spec (Candidate `v1.0.0-Alpha.6`), Opened `#38` & Synced `Draft v1.0.0-alpha.5`
> > > - **Category:** Architecture Spec / Documentation / Project Tracking
> > > - **Summary:** Captured the multi-peer Ephemeral Group Rooms & Lobby architecture brainstorm (Star Hub + Ed25519 author-signed envelopes `"VEIL-ROOM-MSG-v1" || roomID || uint64(seq) || body`, trade-offs vs. Full Mesh, room lifecycle/evaporation on Host exit or `/panic`/`/nuke`, lobby admission, threat model, and phased rollout plan) as a `status: draft` technical spec candidate for `v1.0.0-Alpha.6`, registered it in [[Project Summary]] (Rule 6), opened GitHub Issue `#38` on Milestone `#6` (`Refinements & Polish`) and Project `#6` (`Veil Roadmap`, `In Progress`), and synced [[TUI Architecture & Engineering Decisions]] and `Draft v1.0.0-alpha.5.md` with `#38` (and `#37`'s commit SHA `3bae93b`).
> > > - **Affected Notes / Files:**
> > >   - `Core Technical Specifications/Ephemeral Group Rooms & Lobby Architecture.md` — Created `status: draft` architecture specification (`authors: [Mattia]`, backlinked to [[Project Summary]]).
> > >   - `Master Hubs & Overview/Project Summary.md` — Registered [[Ephemeral Group Rooms & Lobby Architecture]] in Section 2 tree and Section 5 Vault Notes Map.
> > >   - `Core Technical Specifications/TUI Architecture & Engineering Decisions.md` — Documented `onionGate` + `VEIL-BUSY-v1` (`#38`), cross-linked [[Ephemeral Group Rooms & Lobby Architecture]], and synced `Feedback` in `StateMainMenu`.
> > >   - `Active Development/Releases/Draft v1.0.0-alpha.5.md` — Added `#38` to Website copy (`Fixed` + `tldr`), GitHub `--stub` TL;DR, and Section 3 inventory (`#26`–`#38`), and updated `#37` commit SHA (`3bae93b`).
> > >   - GitHub `GNU-LuxTech/Veil` — Created Issue `#38` (`tor`, `tui`, Milestone `#6`) and linked to Project v2 `#6` (`Veil Roadmap`, Status `In Progress`).
> > > - **Verification:** Verified zero broken `[[WikiLinks]]` across `Veil_Obsidian_Vault/`, Rule 1 frontmatter (`authors: [Mattia]`), Rule 6 registration, exact Week 4 / Day counters across both logs, and zero mutating Git commands run.
> > > - **Follow-Ups:** Commit `#38` and vault docs upon Mattia's approval; revisit [[Ephemeral Group Rooms & Lobby Architecture]] when scoping `v1.0.0-Alpha.6`.
> > > [!note]- `00:32` — Removed Archived `Unreleased (Post v1.0.0-alpha.3).md` & Created `Draft v1.0.0-alpha.5.md` (Website + GitHub Release Copy)
> > > - **Category:** Release Engineering / Documentation / Vault Structure
> > > - **Summary:** Removed the obsolete archived `Unreleased (Post v1.0.0-alpha.3).md` draft, replaced the post-`alpha.4` staging note with `Draft v1.0.0-alpha.5.md` containing ready-to-paste `Veil_Website` changelog markdown (`content/changelog/v1.0.0-alpha.5.md`), GitHub Release `--stub` copy, and the `#26`–`#35` commit inventory, updated [[Project Summary]] (Rule 6), and scrubbed all retired `Unreleased` WikiLinks across `Releases/` and historical log entries so zero broken WikiLinks remain.
> > > - **Affected Notes / Files:**
> > >   - `Active Development/Releases/Draft v1.0.0-alpha.5.md` — Created release draft (`authors: [Mattia]`, `status: draft`) with full Website + GitHub copy for `#26`–`#35`.
> > >   - `Active Development/Releases/Unreleased (Post v1.0.0-alpha.3).md` — Removed obsolete archived pre-`alpha.4` draft on disk.
> > >   - `Master Hubs & Overview/Project Summary.md` — Removed retired `Unreleased` entries and registered `Draft v1.0.0-alpha.5.md` in Section 2 & Section 5.
> > >   - `Active Development/Releases/v1.0.0-alpha.md`, `v1.0.0-alpha.3.md`, `v1.0.0-alpha.4.md` — Updated footer WikiLinks to point to [[v1.0.0-alpha.4]] and `Draft v1.0.0-alpha.5.md` (original frontmatter preserved).
> > >   - `AGY Governance & Engineering Log/AGY - Memory.md` — Logged this update under `2026-12-28` (`Week 4 · 4 days · 14 entries`) and converted retired historical `Unreleased (Post v1.0.0-alpha.3)` WikiLinks to inline code spans.
> > > - **Verification:** Verified zero broken `[[WikiLinks]]` across the entire vault, Rule 1 frontmatter (`authors: [Mattia]`), Rule 6 registration, accurate Week 4/Day counters, and zero mutating Git commands run.
> > > - **Follow-Ups:** Review/edit `Draft v1.0.0-alpha.5.md` copy, push pending `#32`–`#35` + vault commits when ready, and fill in `SHA256SUMS` + `<ASSET_SIZE_MB>` when cutting `v1.0.0-Alpha.5`.
> > [!abstract]- `2026-12-27` · **2 entries**
> > > [!note]- `18:32` — Added Rule 11 (GitHub Issue & Veil Roadmap Tracking) & Opened Issue `#31`
> > > - **Category:** Governance / Project Tracking
> > > - **Summary:** Created GitHub Issue `#31` (`[Refinement] Interactive standby splash screen with pulsing prompt, bottom footer & burner badge`, label `tui`, Milestone `#6` `Refinements & Polish`), linked it to GitHub Project v2 `#6` (`Veil Roadmap`) with Status `In Progress`, added **Rule 11** to [[AGY - Instructions]] standardizing GitHub issue/milestone/board tracking for all substantive tasks, synced `Rules 1–11` references in [[Project Summary]], and linked `#31` in [[AGY - Active Development Memory]].
> > > - **Affected Notes / Files:**
> > >   - GitHub `GNU-LuxTech/Veil` — Created `#31` under Milestone `#6` (`Refinements & Polish`) with label `tui` and added it to Project v2 `#6` (`Veil Roadmap`, Status `In Progress`).
> > >   - `AGY Governance & Engineering Log/AGY - Instructions.md` — Added Rule 11 (`GitHub Issue & Veil Roadmap Tracking`).
> > >   - `Master Hubs & Overview/Project Summary.md` — Updated `AGY - Instructions.md` references from `Rules 1–10` to `Rules 1–11`.
> > >   - `Active Development/AGY - Active Development Memory.md` — Cross-referenced `#31` and `Closes #31` in the `18:26` standby splash entry.
> > >   - `AGY Governance & Engineering Log/AGY - Memory.md` — Logged this governance update and incremented Week 4 (`3 days · 13 entries`) and `2026-12-27` (`2 entries`) counters.
> > > - **Verification:** Verified `#31` URL, `tui` label, Milestone `#6`, Project `#6` Status `In Progress`, zero broken WikiLinks, accurate Week/Day counters, and zero mutating Git commands run.
> > > - **Follow-Ups:** Commit & push `#31` + governance docs on approval, then mark `#31` `Done` / closed.
> > > [!note]- `02:25` — Realigned Roadmap to Layout A (Phases 1–4 Complete + Unnumbered Future Tracks)
> > > - **Category:** Governance / Documentation / Roadmap
> > > - **Summary:** Realigned GitHub (`GNU-LuxTech/Veil`), `Veil_Website`, root/vault `README.md`, and [[Project Summary]] to **Layout A**: closed Milestone `#4` (`Phase 4`) so Phases 1–4 are complete as of `v1.0.0-Alpha.4`, renamed Milestone `#5` to `Horizon — Road to v1.0.0` (holding `#23` Audit, `#24` Multi-platform, `#25` `v1.0.0`), created living Milestone `#6` (`Refinements & Polish`) with `#26` (Option 2 Split `-v` diagnostics drawer, added to Project `#6`), and updated the website roadmap grid to 3×2 (6 cards) with explicit unscheduled / subject-to-change phrasing.
> > > - **Affected Notes / Files:**
> > >   - GitHub `GNU-LuxTech/Veil` — Closed M`#4`, renamed M`#5`, created M`#6` & issue `#26` (added to Project v2 `#6`), moved `#23` to M`#5`, zero due dates.
> > >   - `Veil_Website` — Updated `.roadmap-phases` to 3×2 (`style.css`), bumped `STYLE_VERSION = '3'`, updated 6 cards in `Website/index.html`, and rebuilt changelog HTML.
> > >   - `README.md` & `Master Hubs & Overview/README.md` — Replaced `Planned` with `Active Refinements` and `Horizon — Road to v1.0.0`.
> > >   - `Master Hubs & Overview/Project Summary.md` — Closed Phase 4, replaced Phase 5 with unnumbered Active/Horizon tracks.
> > > - **Verification:** Verified GitHub milestones/issues, `build-changelog.mjs --check`, zero broken WikiLinks, and exact Week/Day counters.
> > > - **Follow-Ups:** Commit & push both repos on approval, then implement `#26` (Split `-v` diagnostics drawer).
> > [!abstract]- `2026-12-26` · **8 entries**
> > > [!note]- `21:40` — Prepared `v1.0.0-Alpha.4` Release, `Veil_Website` Changelog & Vault Promotion
> > > - **Category:** Release Engineering / Documentation / Governance
> > > - **Summary:** Tagged `v1.0.0-Alpha.4` on `a5ebd21`, waited for green `release.yml` Draft Release build (`52005261277`, `18.9 MB`, SHA-256 verified), authored `Veil_Website` changelog + 5-step interactive widget (`alpha4-hardening-pipeline`), bumped homepage references, promoted [[v1.0.0-alpha.4]] in the vault, and archived `Unreleased (Post v1.0.0-alpha.3).md`.
> > > - **Affected Notes / Files:**
> > >   - `Active Development/Releases/v1.0.0-alpha.4.md` — Created release note with verified `SHA256SUMS` hash and canonical website link.
> > >   - `Active Development/Releases/Unreleased (Post v1.0.0-alpha.3).md` — Marked `status: archived` with pointer to [[v1.0.0-alpha.4]].
> > >   - `Master Hubs & Overview/Project Summary.md` — Registered [[v1.0.0-alpha.4]] in Section 2 tree and Section 5 registry.
> > >   - `Veil_Website` — Added `v1.0.0-alpha.4.md`, `widgets/alpha4-hardening-pipeline.json`, and updated `Website/index.html` references.
> > > - **Verification:** Verified `release.yml` asset SHA-256 match, `build-changelog.mjs --check` drift-free output, zero broken WikiLinks, and exact Week/Day counters.
> > > - **Follow-Ups:** Offline PGP sign `SHA256SUMS` → upload `SHA256SUMS.asc`, commit/push both repos on approval, apply `release-stub.md`, and publish Draft Release.
> > > [!note]- `20:36` — Synced Docs & Vault Specs for M4 `/panic` & Canary Mode
> > > - **Category:** Documentation / Governance
> > > - **Summary:** Updated root and vault `README.md`, [[Project Summary]], [[Cryptography & Identity Architecture]], [[Tor Integration & Verbose Diagnostics]], and [[Important Reminders & Follow-Ups]] for M4's `/panic` (`F12` + `--shred`) RAM wipe and Canary Mode (`canary.sha256` + extracted `tor.exe` integrity check).
> > > - **Affected Notes / Files:**
> > >   - `README.md` & `Master Hubs & Overview/README.md` — Added `--canary-verify`/`--canary-update`, `/panic`, `canary.sha256`, and checked off Phase 4 items.
> > >   - `Master Hubs & Overview/Project Summary.md` — Added `panic.go`/`canary.go` and tests; checked off `[P4.6]`.
> > >   - `Core Technical Specifications/Cryptography & Identity Architecture.md` & `Tor Integration & Verbose Diagnostics.md` — Recorded M4 resolution, Go GC caveat, and `verifyExtractedTor()`.
> > >   - `Master Hubs & Overview/Important Reminders & Follow-Ups.md` — Checked off `/panic` and Canary Mode.
> > > - **Verification:** Confirmed zero broken WikiLinks and exact Week/Day counters.
> > > - **Follow-Ups:** Close GitHub issue `#22` (`[P4.6]`), commit & push M4 upon approval, and prepare for `[P4.7]` external security audit.
> > > [!note]- `20:28` — Synced Docs & Vault Specs for M3 HKDF-SHA256 & Traffic Padding
> > > - **Category:** Documentation / Governance
> > > - **Summary:** Updated root and vault `README.md`, [[Project Summary]], [[Cryptography & Identity Architecture]], and [[Important Reminders & Follow-Ups]] for M3's directional HKDF-SHA256 session keys, `512B`/`32 KiB` CSPRNG padding, and randomized-jitter `MsgTypeDummy` cover traffic.
> > > - **Affected Notes / Files:**
> > >   - `README.md` & `Master Hubs & Overview/README.md` — Checked off HKDF + traffic padding and replaced outdated traffic-analysis note with accurate caveat.
> > >   - `Master Hubs & Overview/Project Summary.md` — Added `framing.go` to layout and checked off `[P4.5]`.
> > >   - `Core Technical Specifications/Cryptography & Identity Architecture.md` — Updated Sections 3–5 with directional HKDF and padded wire frame table.
> > >   - `Master Hubs & Overview/Important Reminders & Follow-Ups.md` — Checked off HKDF-SHA256 and traffic padding.
> > > - **Verification:** Confirmed zero broken WikiLinks and accurate Week/Day counters.
> > > - **Follow-Ups:** Close GitHub issue `#21` (`[P4.5]`), commit & push M3 upon approval, then proceed to M4.
> > > [!note]- `20:20` — Synced Docs & Vault Specs for M2 Envelope Vault and `--change-passphrase`
> > > - **Category:** Documentation / Governance
> > > - **Summary:** Updated root and vault `README.md`, [[Project Summary]], [[Cryptography & Identity Architecture]], and [[Important Reminders & Follow-Ups]] to document the M2 KEK-DEK `vault.key` envelope, encrypted `contacts.json`, working `--change-passphrase` flow, and closed Phase 3 roadmap status.
> > > - **Affected Notes / Files:**
> > >   - `README.md` & `Master Hubs & Overview/README.md` — Updated storage table, roadmap, and closed both old Known Issues (replaced with pre-`v1.0.0` envelope reset notice).
> > >   - `Master Hubs & Overview/Project Summary.md` — Checked off `--change-passphrase` and `[P4.4]`, added `vault.go`/`vault_test.go`.
> > >   - `Core Technical Specifications/Cryptography & Identity Architecture.md` — Updated Section 2 to KEK-DEK envelope layout (`vault.key` 88B, `identity.key` 104B, `contacts.json`).
> > >   - `Master Hubs & Overview/Important Reminders & Follow-Ups.md` — Checked off `[P3.5]` and `[P4.4]`.
> > > - **Verification:** Confirmed zero broken WikiLinks, accurate Week/Day counters, and consistent cross-doc status.
> > > - **Follow-Ups:** Close GitHub issues `#19`, `#20`, and Milestone `#3` (`Phase 3`); commit & push M2 upon approval.
> > > [!note]- `20:05` — Created GitHub Roadmap (Project v2 #6), Logged `v1.0.0` Compat Policy & Added CI/CD Spec
> > > - **Category:** Governance / Documentation / Release Engineering
> > > - **Summary:** Created 6 Veil-native labels, 5 Milestones (no due dates/schedules; Phases 1–2 closed), 22 Issues (`#4`–`#16` closed historical, `#17`–`#25` open), and linked Project v2 board `#6` (`Veil Roadmap`) on `GNU-LuxTech/Veil`. Added [[CI-CD & Release Pipeline]] covering `ci.yml`, `release.yml`, offline PGP signing, and `Veil_Website` (`pgp_signed: true` + `--stub`) handoff, recorded the pre-`v1.0.0` compatibility policy, and synced technical specs for M1 fixes.
> > > - **Affected Notes / Files:**
> > >   - `Core Technical Specifications/CI-CD & Release Pipeline.md` — Created CI/CD & cross-repo release runbook.
> > >   - `Master Hubs & Overview/Important Reminders & Follow-Ups.md` — Added pre-`v1.0.0` no-backwards-compatibility policy and checked off M1 items.
> > >   - `Master Hubs & Overview/Project Summary.md` — Registered CI/CD spec (17 notes total), added workflow/test files to layout, and removed resolved `go vet` Known Issue.
> > >   - `Core Technical Specifications/SAS Verification & TOFU Key Pinning.md`, `Tor Integration & Verbose Diagnostics.md`, `TUI Architecture & Engineering Decisions.md` — Marked M1 audit findings resolved.
> > >   - `AGY Governance & Engineering Log/AGY - Memory.md` — Logged this update and incremented Week 4 (`2 days · 7 entries`) and `2026-12-26` (`4 entries`) counters.
> > > - **Verification:** Verified zero due dates/schedules on GitHub Milestones, 17 vault notes registered with zero broken WikiLinks, and accurate Week/Day counters.
> > > - **Follow-Ups:** Close M1 issues `#17` and `#18`, commit & push M1 upon approval, and proceed to M2.
> > > [!note]- `02:01` — Amended Rule 8 (Bullet-Body Commit Template) & Added Rule 10 (Interactive Visual Explanations)
> > > - **Category:** Governance
> > > - **Summary:** Amended Rule 8 in [[AGY - Instructions]] to `v3` requiring concise bullet-point bodies and a canonical Conventional Commit template (with scope-splitting guidance), added Rule 10 covering on-demand and proactive `generative_ui` HTML/SVG artifacts scoped strictly to `GNU-LuxTech/Veil`, updated rule-range labels in [[Project Summary]], and incremented log counters.
> > > - **Affected Notes / Files:**
> > >   - `AGY Governance & Engineering Log/AGY - Instructions.md` — Amended Rule 8 (`v3` → `v2` → `v1` Version History callout, bullet-body commit template) and added Rule 10 (Interactive Visual Explanations).
> > >   - `Master Hubs & Overview/Project Summary.md` — Updated `AGY - Instructions.md` references from `Rules 1–9` to `Rules 1–10`.
> > >   - `AGY Governance & Engineering Log/AGY - Memory.md` — Logged this governance update and incremented Week 4 (`2 days · 6 entries`) and `2026-12-26` (`3 entries`) counters.
> > > - **Verification:** Confirmed verbatim `v2` & `v1` text preserved in Rule 8, zero unrelated project names in `Veil_Obsidian_Vault/`, accurate Week/Day counters, and zero mutating Git commands run.
> > > - **Follow-Ups:** Review/commit the proposed `docs(governance)` bullet-body commit message when ready.
> > > [!note]- `01:51` — Amended Rule 8 to Propose Commit Messages Automatically and On Demand
> > > - **Category:** Governance
> > > - **Summary:** Updated Rule 8 in [[AGY - Instructions]] so commit message proposals are emitted both automatically after any turn/session that modifies repository files and on demand, while preserving explicit Git consent, diff-based Conventional Commits, and `#<number>` autolink hygiene. Appended the required `v2` → `v1` cascading Version History callout.
> > > - **Affected Notes / Files:**
> > >   - `AGY Governance & Engineering Log/AGY - Instructions.md` — Amended Rule 8 and appended `v2` → `v1` Version History callout (original frontmatter and `added ->` metadata preserved).
> > >   - `AGY Governance & Engineering Log/AGY - Memory.md` — Logged this governance amendment and incremented Week 4 (`2 days · 5 entries`) and `2026-12-26` (`2 entries`) counters.
> > > - **Verification:** Confirmed verbatim `v1` rule text preserved, Week 4 & Day `2026-12-26` counters match actual entries, and zero mutating Git commands were run.
> > > - **Follow-Ups:** Propose diff-based Conventional Commit messages for the current `Veil_App` working tree and staged index.
> > > [!note]- `01:45` — Consolidated Vault Hub, Created Technical Specs & Backfilled Development History
> > > - **Category:** Vault Structure / Documentation / Governance
> > > - **Summary:** Merged redundant `VEIL_PROJECT.md` (root & vault) and `App Overview.md` into `Project Summary.md` as the single canonical vault hub, created 4 topic-based Core Technical Specification notes and a draft Unreleased changelog mined from chat history, saved artifacts, 30 Git commits, and Go source code, reconciled `-v` / `--change-passphrase` status across both root and vault docs, and backfilled 13 reconstructed Jul–Sep 2026 milestones into [[AGY - Active Development Memory]].
> > > - **Affected Notes / Files:**
> > >   - `Master Hubs & Overview/Project Summary.md` — Consolidated vision, core principles, threat model, architecture, connection diagram, phased roadmap (reconciled with `main.go`), known issues, and Rule 6 registry (16 notes).
> > >   - `Core Technical Specifications/Cryptography & Identity Architecture.md` — Created (Aug 6 persistence trade-off, Argon2id + 24B-nonce XChaCha20-Poly1305 layout, 8-step handshake, framing, audit notes).
> > >   - `Core Technical Specifications/SAS Verification & TOFU Key Pinning.md` — Created (`VEIL-SAS-v1`, `/sas` & `/verify` modal, 3 TOFU states, `contacts.json`, server `0x01` audit findings).
> > >   - `Core Technical Specifications/Tor Integration & Verbose Diagnostics.md` — Created (embedded `tor.exe`, `bine` control port vs. `tracert`, privacy-by-construction, `-v` session-key prefix audit note).
> > >   - `Core Technical Specifications/TUI Architecture & Engineering Decisions.md` — Created (11-state Bubble Tea machine, splash screen, file transfer, slash commands, ADR-1–ADR-5, bug history).
> > >   - `Active Development/Releases/Unreleased (Post v1.0.0-alpha.3).md` — Created draft changelog covering post-`v1.0.0-alpha.3` commits and uncommitted `-v`.
> > >   - `Active Development/AGY - Active Development Memory.md` — Backfilled 13 reconstructed Jul–Sep 2026 milestones in 5-tier reverse-chronological Template B format.
> > >   - `README.md` & `Master Hubs & Overview/README.md` — Reconciled `-v` verbose mode from Planned to Implemented (live runtime test pending) and updated vault WikiLinks.
> > >   - `Master Hubs & Overview/Important Reminders & Follow-Ups.md` — Added source-audit items (`-v` session-key prefix & `GetInfo` gating, missing `0x01` accept byte paths, `filepath.Base` download sanitization, `go vet` `fmt.Println` newlines, HKDF-SHA256 migration).
> > >   - `AGY Governance & Engineering Log/AGY - Instructions.md` — Updated Section 1 note template WikiLinks (`[[App Overview]]`, `[[VEIL_PROJECT]]` → `[[README]]`, `[[AGY - Instructions]]`).
> > >   - `Active Development/Releases/v1.0.0-alpha*.md` — Updated footer WikiLinks from `[[VEIL_PROJECT]]` to `[[Project Summary]]` and cross-linked `Unreleased (Post v1.0.0-alpha.3).md`.
> > >   - Deleted `Veil_App/VEIL_PROJECT.md`, `Core Technical Specifications/VEIL_PROJECT.md`, and `Core Technical Specifications/App Overview.md` on disk (plain filesystem removal; no mutating Git commands run).
> > > - **Verification:** Verified 16 vault notes exist across the 4 folders, 0 broken `[[WikiLinks]]`, exact 5-tier Week/Day counters in both logs, Rule 1 metadata (`authors: [Mattia]`, zero `AGY` authors, original frontmatter preserved on pre-existing notes), `LICENSE.md` & `TRADEMARK.md` untouched, and zero mutating Git commands executed. Also ran read-only `go vet ./...` / `go test ./...` baseline (flagged 3 redundant `\n` in `main.go:flag.Usage`).
> > > - **Follow-Ups:** Review/commit working-tree changes when ready, fix `main.go` `flag.Usage` vet errors + `-v` live test + pre-audit items in [[Important Reminders & Follow-Ups]].
> > [!abstract]- `2026-12-24` · **3 entries**
> > > [!note]- `02:43` — Untracked `Veil_Obsidian_Vault/.obsidian/` from Git Index
> > > - **Category:** Repository Hygiene / Governance
> > > - **Summary:** Executed `git rm -r --cached Veil_Obsidian_Vault/.obsidian` with explicit user consent (Rule 8) to stop tracking 18 local Obsidian configuration/plugin files in Git while keeping them intact on disk; `**/.obsidian/` in `.gitignore` prevents re-tracking.
> > > - **Affected Notes / Files:**
> > >   - `Veil_Obsidian_Vault/.obsidian/` — Removed 18 tracked files from Git index only (`--cached`); local workspace and plugins preserved on disk.
> > >   - `Master Hubs & Overview/Important Reminders & Follow-Ups.md` — Checked off the `.obsidian/` untracking item as executed and staged.
> > > - **Verification:** Confirmed `Veil_Obsidian_Vault/.obsidian/workspace.json` remains on disk and `git status --short` shows `.obsidian/` entries staged for index removal with no untracked plugin noise.
> > > - **Follow-Ups:** Commit staged removals when ready, and optionally add Documentation Vault links to root `README.md`.
> > > [!note]- `02:38` — Promoted `README.1.md` to Root `README.md` & Removed Unused Backups
> > > - **Category:** Documentation / Repository Hygiene
> > > - **Summary:** Replaced root `README.md` with the newer `README.1.md` draft (expanded `--change-passphrase` workaround and plaintext `contacts.json` entry under `## Known Issues`), deleted the obsolete `README0.md` backup, synced the vault companion note while keeping its original `2026-07-08` frontmatter, and checked off the cleanup reminder.
> > > - **Affected Notes / Files:**
> > >   - `README.md` — Replaced with `README.1.md` content (`23603` bytes, `2026-09-21 18:37`).
> > >   - `README.1.md` — Removed after promotion to `README.md`.
> > >   - `README0.md` — Deleted old August 2026 draft backup.
> > >   - `Master Hubs & Overview/README.md` — Synced body to updated root `README.md` (preserving `created: 2026-07-08`, `author: Mattia Vacca`, backlink, companion callout, and WikiLinks to `[[LICENSE]]`, `[[TRADEMARK]]`, and `VEIL_PROJECT.md`).
> > >   - `Master Hubs & Overview/Important Reminders & Follow-Ups.md` — Marked the `README0.md` / `README.1.md` cleanup item complete.
> > > - **Verification:** Confirmed only `README.md` remains at repo root among `README*.md`, updated `## Known Issues` content is present, zero broken `[[WikiLinks]]` exist across the 13 vault notes, and no mutating Git commands were run.
> > > - **Follow-Ups:** Optional untracking of `Veil_Obsidian_Vault/.obsidian/` and adding Documentation Vault links to root `README.md`.
> > > [!note]- `02:28` — Initialized `Veil_Obsidian_Vault` 4-Folder Governance Structure
> > > - **Category:** Vault Structure / Governance
> > > - **Summary:** Reorganized the existing flat `Veil_Obsidian_Vault/` into the standardized 4-folder layout (`Master Hubs & Overview/`, `Core Technical Specifications/`, `Active Development/`, `AGY Governance & Engineering Log/`), preserving all 8 existing notes and original `created`/`author` frontmatter, creating the 5 core hub/governance notes, and hardening `.gitignore` against Obsidian UI state and secret files.
> > > - **Affected Notes / Files:**
> > >   - `.gitignore` — Appended `**/.obsidian/`, `**/.trash/`, `.env*`, and certificate/key file ignores (`*.pem`, `*.key`, `*.crt`, `*.p12`).
> > >   - `Master Hubs & Overview/Project Summary.md` — Created master hub, repo layout tree, architecture summary, and Rule 6 Vault Notes Map covering all 13 notes.
> > >   - `Master Hubs & Overview/Important Reminders & Follow-Ups.md` — Created Veil operational checklist (PGP release signing, `tor.exe` updates, audit/hardening items, Git/vault hygiene).
> > >   - `Master Hubs & Overview/README.md` — Moved from vault root; preserved `2026-07-08` origin and body; added `[[Project Summary]]` backlink and Vault Companion Note callout linking `../../README.md`.
> > >   - `Master Hubs & Overview/LICENSE.md` — Moved from vault root; content left 100% untouched.
> > >   - `Master Hubs & Overview/TRADEMARK.md` — Moved from vault root; content left 100% untouched.
> > >   - `Core Technical Specifications/App Overview.md` — Moved from vault root; added `[[Project Summary]]` backlink and updated file tree to match actual repo & 4-folder vault layout (removed nonexistent `Benvenuto.md`).
> > >   - `Core Technical Specifications/VEIL_PROJECT.md` — Moved from vault root; preserved `2026-07-10` origin and body; added `[[Project Summary]]` backlink.
> > >   - `Active Development/AGY - Active Development Memory.md` — Created 5-tier Go/Tor/crypto/TUI development log with empty Section 2 ready for the first implementation entry.
> > >   - `Active Development/Releases/v1.0.0-alpha.md`, `v1.0.0-alpha.2.md`, `v1.0.0-alpha.3.md` — Moved from vault root; preserved original frontmatter, body, and release WikiLinks; added `[[Project Summary]]` backlink.
> > >   - `AGY Governance & Engineering Log/AGY - Instructions.md` — Created Rules 1–9 scoped strictly to `GNU-LuxTech/Veil` with Veil-specific Rule 9 guardrails.
> > >   - `AGY Governance & Engineering Log/AGY - Memory.md` — Created this governance log with Entry 1 recording vault initialization.
> > > - **Verification:** Confirmed zero mutating Git commands were executed, existing uncommitted root files (`main.go`, `README.md`, `VEIL_PROJECT.md`, `README0.md`, `README.1.md`) remained untouched, all 13 vault notes sit in the target folders, all `[[WikiLinks]]` resolve cleanly, and zero unrelated project copy or `AGY` author entries exist.
> > > - **Follow-Ups:** Optionally untrack already-tracked `Veil_Obsidian_Vault/.obsidian/` files (`git rm -r --cached Veil_Obsidian_Vault/.obsidian`) with explicit consent, decide whether to keep or remove untracked `README0.md` / `README.1.md`, and optionally add Documentation Vault links to root `README.md`.
