---
authors: [Mattia]
date: 2026-12-24
time: "02:28"
tags: [agy, instructions, rules, vault-standard, veil]
status: active
---

Back to [[Project Summary]]. Related: [[AGY - Memory]], [[AGY - Active Development Memory]].

> [!info] Purpose & Scope
> These rules govern documentation, change tracking, verification, and Git hygiene strictly for **`GNU-LuxTech/Veil`** and its Obsidian vault **`Veil_Obsidian_Vault/`**. Do not carry over rules, tags, or history from unrelated projects.

---

## 1. Structured Format for New Notes

Every newly created note in `Veil_Obsidian_Vault/` must start with YAML frontmatter containing these properties:

| Property | Required | Description |
| :--- | :---: | :--- |
| `authors` | Yes | List of human creator(s), e.g. `[Mattia]`. Never record `AGY`. |
| `contributors` | No | Deduplicated list of additional human contributors who substantially edited the note. Never record `AGY`. |
| `date` | Yes | Creation date in `YYYY-MM-DD` format (immutable after creation). |
| `time` | Yes | Creation time in `"HH:mm"` local 24-hour format (immutable after creation). |
| `tags` | Yes | Lowercase YAML tag list including `veil`. |
| `status` | Yes | Lifecycle state: `draft`, `active`, `inactive`, or `archived`. |

### Lifecycle Definitions
- **`draft`** — Work in progress, incomplete spec, or unverified note.
- **`active`** — Current, maintained source of truth.
- **`inactive`** — Paused or superseded topic kept for reference.
- **`archived`** — Historical record retained unchanged for auditability.

### New Note Template
```markdown
---
authors: [<Author>]
date: YYYY-MM-DD
time: "HH:mm"
tags: [veil, <topic-tag>]
status: active
---

Back to [[Project Summary]]. Related: [[README]], [[AGY - Instructions]].

# <Title>

<Content>
```

---

## 2. Rules & Chronological Versioning

### 2.1 Rule Format
Each active rule in Section 3 follows this structure:
- Heading: `### <Number>. <Rule Title>`
- Metadata line immediately beneath the heading: ``*Active · `added -> YYYY-MM-DD HH:mm by <Author>`*``
- Clear, enforceable rule body
- Horizontal rule (`---`) separating consecutive rules

### 2.2 Version History Callout
When an existing rule is amended, never overwrite or delete its prior text. Append a cascading collapsible callout immediately before the rule's `---` divider (`v3` → `v2` → `v1`):

```markdown
> [!note]- Version History
> - **`v2`** — `YYYY-MM-DD HH:mm` by `<Author>`: <Summary of change>
>   - *Previous (`v1`):* <Verbatim or summarized prior requirement>
> - **`v1`** — `YYYY-MM-DD HH:mm` by `<Author>`: Initial rule creation.
```

### 2.3 Dual-Log Routing (5-Tier Reverse-Chronological Hierarchy)

All work entries are organized newest-first using this exact 5-tier hierarchy, where `Week <W>` is computed as `ceil(day / 7)` (`01–07` = Week 1, `08–14` = Week 2, `15–21` = Week 3, `22–28` = Week 4, `29–31` = Week 5):

1. **Year:** `### <YYYY>`
2. **Month:** `#### <Month Name>`
3. **Week:** `> [!example]- **Week <W>** · <D> day|days · <N> entry|entries`
4. **Day:** ``> > [!abstract]- `YYYY-MM-DD` · **<M> entry|entries**``
5. **Entry:** ``> > > [!note]- `HH:mm` — <Short Action Title>``

| Work Category | Destination Log |
| :--- | :--- |
| Vault structure, governance, rules, specs, docs, release notes, reminders | [[AGY - Memory]] |
| Active Go code, Bubble Tea TUI, cryptography, Tor/`bine` integration, builds, bug fixes, tests | [[AGY - Active Development Memory]] |

Never duplicate the same entry across both logs. Keep the week and day entry counts strictly accurate whenever adding entries.

#### Template A — `AGY - Memory` Entry
```markdown
> > > [!note]- `HH:mm` — <Concise Title>
> > > - **Category:** Governance / Documentation / Vault Structure / Spec Update
> > > - **Summary:** <1–2 sentence overview of what changed and why.>
> > > - **Affected Notes / Files:**
> > >   - `path/to/file.md` — <what changed>
> > > - **Verification:** <link checks, structure checks, or constraints verified>
> > > - **Follow-Ups:** <none, or concrete next items>
```

#### Template B — `AGY - Active Development Memory` Entry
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

## 3. Active Rules Set

### 1. Mandatory Note Properties, Dynamic Attribution & Immutable Creation Signature
*Active · `added -> 2026-12-24 02:28 by Mattia`*

Always confirm the human author before creating notes when not already specified, and **never record `AGY`** in `authors` or `contributors`. Every new note requires `authors`, `date`, `time`, `tags`, and `status` in YAML frontmatter (see Section 1). Once written, a note's original `authors`/`author`, `date`/`created`, and `time` signature is immutable — preserve existing metadata on historical notes as-is, and record subsequent human editors in an optional, deduplicated `contributors` list.

---

### 2. Rule Heading, Timestamp & Author Attribution
*Active · `added -> 2026-12-24 02:28 by Mattia`*

Every rule in this document must use a numbered `### <Number>. <Rule Title>` heading followed directly by ``*Active · `added -> YYYY-MM-DD HH:mm by <Author>`*`` (and `updated ->` notes inside the Version History callout when modified).

---

### 3. Chronological Rule Versioning
*Active · `added -> 2026-12-24 02:28 by Mattia`*

Never silently overwrite or erase rule history. Any edit to an existing rule must preserve the previous text inside a cascading `> [!note]- Version History` callout ordered newest-first (`v3` → `v2` → `v1`).

---

### 4. File Naming Convention
*Active · `added -> 2026-12-24 02:28 by Mattia`*

Use clear, human-readable `<Topic>.md` filenames for project notes. Reserve the `AGY - ` prefix strictly for AGY governance and memory logs (`AGY - Instructions.md`, `AGY - Memory.md`, `AGY - Active Development Memory.md`) unless the user explicitly asks otherwise.

---

### 5. Project Summary & README Synchronization
*Active · `added -> 2026-12-24 02:28 by Mattia`*

Update [[Project Summary]], the repository root `README.md`, and the vault companion [[README]] only on substantive changes to project structure, Go toolchain/dependencies, CLI flags, cryptographic primitives, Tor integration, build process, or core technical specifications. Avoid noisy edits for minor wording tweaks.

---

### 6. Vault Connectivity
*Active · `added -> 2026-12-24 02:28 by Mattia`*

Every note in `Veil_Obsidian_Vault/` must backlink `[[Project Summary]]` (with `Project Summary.md` listing its `Related:` hub links) and be registered in Section 4 (Vault Notes Map) of [[Project Summary]]. Verbatim legal documents (such as [[LICENSE]] and [[TRADEMARK]]) remain unmodified and are registered from `Project Summary.md` rather than edited to insert backlinks.

---

### 7. Mandatory In-Depth Work Log (Dual-Log Routing)
*Active · `added -> 2026-12-24 02:28 by Mattia`*

Log every meaningful vault, governance, specification, or code change in the matching log using the 5-tier reverse-chronological format and templates defined in Section 2.3:
- Governance, vault layout, docs, release notes, reminders → [[AGY - Memory]]
- Go code, crypto, Tor/`bine`, TUI, build, bug fixes, tests → [[AGY - Active Development Memory]]

Update week and day entry counters accurately and avoid duplicating entries across both logs.

---

### 8. Git Operations Consent, Diff-Based Commit Messages & Autolink Hygiene
*Active · `added -> 2026-12-24 02:28 by Mattia`*

Never run mutating Git commands (`git add`, `git rm`, `git mv`, `git commit`, `git push`, `git reset`, `git checkout`, `git rebase`, etc.) without explicit user consent. Propose commit messages **both automatically** at the end of any turn or session that modifies repository files **and on demand** whenever explicitly requested by the user. Derive every proposed or created commit message strictly from the actual staged/working diff using Conventional Commits with a **concise bullet-point body**, splitting unrelated scopes into separate commits when appropriate. Reserve `#<number>` autolinks strictly for real GitHub Issues or Pull Requests in `GNU-LuxTech/Veil`.

#### Commit Message Template
```text
<type>(<scope>): <imperative summary>

- <Concrete change derived from diff>
- <Concrete change derived from diff>
```

> [!note]- Version History
> - **`v3`** — `2026-12-26 02:01` by `Mattia` (`updated -> 2026-12-26 02:01`): Required concise bullet-point bodies and added the canonical Conventional Commit template (with scope-splitting guidance).
>   - *Previous (`v2`):* Never run mutating Git commands (`git add`, `git rm`, `git mv`, `git commit`, `git push`, `git reset`, `git checkout`, `git rebase`, etc.) without explicit user consent. Propose commit messages **both automatically** at the end of any turn or session that modifies repository files **and on demand** whenever explicitly requested by the user. Derive every proposed or created commit message strictly from the actual staged/working diff using Conventional Commits (e.g., `docs(vault): ...`, `feat(crypto): ...`, `fix(tui): ...`, `chore(git): ...`). Reserve `#<number>` autolinks strictly for real GitHub Issues or Pull Requests in `GNU-LuxTech/Veil`.
> - **`v2`** — `2026-12-26 01:51` by `Mattia` (`updated -> 2026-12-26 01:51`): Expanded commit message proposals to run both automatically after file-modifying sessions and on demand.
>   - *Previous (`v1`):* Never run mutating Git commands (`git add`, `git rm`, `git mv`, `git commit`, `git push`, `git reset`, `git checkout`, `git rebase`, etc.) without explicit user consent. When asked to propose or create commits, derive messages strictly from the actual staged/working diff using Conventional Commits (e.g., `docs(vault): ...`, `feat(crypto): ...`, `fix(tui): ...`). Reserve `#<number>` autolinks strictly for real GitHub Issues or Pull Requests in `GNU-LuxTech/Veil`.
> - **`v1`** — `2026-12-24 02:28` by `Mattia`: Initial rule creation.

---

### 9. Veil Verification, Security Hygiene & Vault Isolation
*Active · `added -> 2026-12-24 02:28 by Mattia`*

1. **Go verification before completion:** Run `go vet ./...`, `go build ./...`, and `go test ./...` before completing any Go code changes in `Veil_App/`.
2. **Secrets & disclaimer hygiene:** Never commit private identity keys (`~/.veil/identity.key`), passphrases, `.veil-tor-data*`, or real contact lists (`~/.veil/contacts.json`). Whenever cryptography, handshake, key pinning, SAS, or Tor behavior changes, keep the experimental/unaudited security disclaimer accurate across documentation.
3. **Obsidian & trash isolation:** Keep `Veil_Obsidian_Vault/.obsidian/` and `**/.trash/` ignored in `.gitignore` and out of Git commits.

---

### 10. Interactive Visual Explanations (Generative UI Artifacts)
*Active · `added -> 2026-12-26 02:01 by Mattia`*

Use self-contained interactive HTML/SVG artifacts (via the `generative_ui` workflow) whenever visual intuition beats plain prose:

1. **On-Demand & Proactive Trigger:** Generate an interactive HTML visual explanation whenever the user explicitly asks to see or visualize a concept (e.g., "visualize this", "show me visually", "generate something to see...") and proactively whenever explaining multi-step or spatial concepts (such as Tor v3 circuits and onion routing, X25519/Ed25519 handshakes, SAS/TOFU verification states, Bubble Tea state transitions, encrypted wire framing, or Git branching/merges).
2. **Artifact-Only Storage & Placement:** Always write new `.html` visuals inside the conversation's artifact directory (`<appDataDir>/brain/<conversation-id>/`) — **never** inside the Git repository or `Veil_Obsidian_Vault/` unless the user explicitly asks to persist them. Embed compact single-purpose visuals (`≤ 450px` tall) inline in chat via `<agent-embed>`, and present larger diagrams or multi-view dashboards as standalone side-pane artifacts.
3. **Interactive, Real-Context & Theme-Aware Design Bar:**
   - Default to interactive controls (step buttons, before/after toggles, or sliders) rather than static diagrams when comparing states or progressions.
   - Ground examples in real Veil entities (actual commits, Go functions/states in `main.go`/`crypto.go`/`contacts.go`, Tor circuits, handshake payloads, or CLI flags) rather than generic abstract placeholders.
   - Style strictly with injected semantic CSS theme variables so visuals remain legible in both light and dark themes, and follow every inline visual with a concise 2–3 sentence plain-English takeaway in chat.
4. **Design Standard & Optional Reference Template:** Match the layout density, interactivity, SVG clarity, and semantic CSS variable conventions defined in the `generative_ui` skill; if a Veil reference template is persisted later under `Veil_Obsidian_Vault/AGY Governance & Engineering Log/Examples/`, treat it strictly as AGY's reusable reference template rather than a standalone browser page.

---

### 11. GitHub Issue & Veil Roadmap Tracking
*Active · `added -> 2026-12-27 18:32 by Mattia`*

Keep `GNU-LuxTech/Veil` GitHub Issues, Milestones, and Project v2 **`#6` (`Veil Roadmap`)** synchronized with every substantive code or specification task:

1. **Issue Creation & Naming:** Before or alongside implementing any new feature, TUI/UX refinement, refactor, bug fix, compliance update, or security task on `GNU-LuxTech/Veil`, ensure a matching GitHub Issue exists (create one via `gh issue create` if none exists yet) using a concise bracketed prefix (`[Refinement]`, `[Feature]`, `[Fix]`, `[Refactor]`, `[Compliance]`, `[Security]`, or `[Horizon]`) and accurate repository labels (`tui`, `tor`, `security`, `documentation`, `ci/cd`, `release`, etc.). Skip issue creation for trivial typo fixes or purely administrative log updates.
2. **Milestone & Project Board Linking:** Assign the issue to the appropriate milestone — defaulting to **`Refinements & Polish`** (`#6`, zero due dates) for incremental improvements and fixes, or **`Horizon — Road to v1.0.0`** (`#5`) for pre-`v1.0.0` release gates — and add it to GitHub Project v2 **`#6` (`Veil Roadmap`)** under owner `GNU-LuxTech` with Status set to **`In Progress`** while actively being worked or tested.
3. **Cross-Referencing & Closure:** Link the real issue number (`#<N>`) in the matching [[AGY - Active Development Memory]] (or [[AGY - Memory]]) entry and include `Closes #<N>` in the proposed Conventional Commit message (per Rule 8). Once committed and pushed (or confirmed complete), close the issue and ensure its `Veil Roadmap` status is **`Done`**.

---

### 12. Release Promo Videos, Automated ElevenLabs Sync & YouTube Draft Publishing
*Active · `added -> 2026-12-29 05:00 by Mattia` · `updated -> 2026-12-29 19:50 by Mattia`*

Standardize end-to-end release promo video generation and YouTube publishing via the sibling private Remotion workspace (`../Veil_Promo/`), local `F:\Softwares\faster-whisper\`, and zero-plaintext **KeePassXC** RAM secret injection:

1. **Post-Release Prompt (Step E):** Immediately after completing Step D of [[CI-CD & Release Pipeline]] (GitHub Release published and `Veil_Website` changelog live), proactively ask Mattia whether to: *(1)* create a new dedicated `35–45s` release promo (`16:9` + `9:16`), *(2)* also refresh the flagship `VeilPromo` compositions for the new release, or *(3)* skip promo videos for this release.
2. **Script Approval Gate & Human-Run KeePassXC Voiceover:** Draft the narration script directly from the finalized changelog/release notes and wait for Mattia's explicit approval. Once approved, hand Mattia `npm run kp:elevenlabs` to run in **his own terminal** (unlocking `Veil/ElevenLabs` from KeePassXC into process RAM only — zero plaintext files on disk and zero key exposure to AGY). Keep manual MP3 drop-in + local `faster-whisper` alignment (`npm run sync:elevenlabs`) supported as a fallback.
3. **Dual-Format Rendering & Custom Thumbnail:** Register release compositions in `Veil_Promo/src/Root.tsx` reusing Veil's design tokens, self-hosted fonts, backdrop, and word-synced captions. Render both `16:9` (`1920×1080`) and `9:16` (`1080×1920`) H.264 MP4s plus a custom `1280×720` Remotion thumbnail PNG (`VeilThumbnail`), visually auditing keyframes before final export.
4. **YouTube Private Draft Guardrail & Privacy-Safe Website Link:** Draft SEO title, description (linking `veil.gnuluxtech.com/changelog/<slug>/` and `GNU-LuxTech/Veil`), chapters/timestamps, and tags, verify paths via `npm run upload:youtube:dry`, wait for Mattia's approval, and hand Mattia `npm run kp:youtube` to execute in **his own terminal** so **both** `16:9` (standard video + thumbnail) and `9:16` (YouTube Short) upload strictly as **`private`** drafts using KeePassXC RAM-only OAuth credentials — **never** publish `public` autonomously. Once Mattia flips a video public in YouTube Studio, optionally offer to add a plain outbound YouTube link to the `Veil_Website` changelog page (strictly zero third-party `<iframe>` embeds per `Veil_Website` Rule 9).
5. **Zero-Secrets & KeePassXC AI-Isolation Guardrail:** Maintain `Veil_Promo/` as its own **private** Git repository (never pushed with secrets, `.kdbx`, `.keyx`, or `.mp4` outputs). Store all API keys and OAuth client/token JSONs encrypted inside Mattia's dedicated KeePassXC dev vault (`Veil/ElevenLabs`, `Veil/YouTube`) and inject them solely into RAM at runtime via `scripts/run-with-keepass.ps1`. AGY must **never** read `.kdbx` vaults, keyfiles, or plaintext secret files. Log each release promo generation/upload in [[AGY - Memory]] (Rule 7).

> [!note]- Version History
> - **`v2`** — `2026-12-29 19:50` by `Mattia` (`updated -> 2026-12-29 19:50`): Upgraded credential handling from out-of-repo plaintext files (`%USERPROFILE%\.veil-promo\`) to zero-plaintext-on-disk KeePassXC RAM injection (`npm run kp:*` executed in Mattia's own terminal) with an explicit prohibition against AGY reading `.kdbx`/keyfile/secret stores.
>   - *Previous (`v1`):* Standardize end-to-end release promo video generation and YouTube publishing via the sibling private Remotion workspace (`../Veil_Promo/`) and local `F:\Softwares\faster-whisper\`: (1) Post-Release Prompt after Step D; (2) Script Approval Gate before `npm run voiceover:elevenlabs`; (3) Dual-Format Rendering & `1280×720` `VeilThumbnail`; (4) YouTube Private Draft Guardrail via `upload_youtube.py` + privacy-safe outbound link only for `Veil_Website`; (5) Zero-Secrets Isolation storing `elevenlabs.json`, `youtube_client_secret.json`, and `youtube_token.json` outside Git under `%USERPROFILE%\.veil-promo\`.
> - **`v1`** — `2026-12-29 05:00` by `Mattia`: Initial rule creation.

---
