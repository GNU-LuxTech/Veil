---
authors: [Mattia]
date: 2026-12-26
time: "20:04"
tags: [veil, ci-cd, github-actions, release, pgp, spec]
status: active
---

Back to [[Project Summary]]. Related: [[Tor Integration & Verbose Diagnostics]], [[Important Reminders & Follow-Ups]], [[AGY - Active Development Memory]].

# CI-CD & Release Pipeline

> [!info] Cross-Repository Release Architecture
> Automated builds, tests, and checksum generation live in **`GNU-LuxTech/Veil`** (`.github/workflows/`), while narrative release notes, interactive protocol walkthroughs, and RSS live in **`GNU-LuxTech/Veil_Website`** (`veil.gnuluxtech.com/changelog/`). Offline PGP signing remains strictly manual on the maintainer's machine — no private signing key ever touches GitHub Actions.

---

## 1. Continuous Integration (`.github/workflows/ci.yml`)

Triggered on every `push` to `main`, every `pull_request`, and manual `workflow_dispatch`:

| Job | Runner | Steps |
| :--- | :--- | :--- |
| **`test-windows`** | `windows-latest` | `actions/checkout@v4`, `actions/setup-go@v5` (`go-version-file: go.mod`), `go vet ./...`, `go test -race -v ./...`, `go build -o veil.exe ./cmd/veil`, `.\veil.exe --help`, `.\veil.exe --canary-verify` |
| **`cross-check-linux`** | `ubuntu-latest` | `GOOS=windows GOARCH=amd64 go vet ./...` and `go build -o veil.exe ./cmd/veil` (verifies `internal/tor` `go:embed tor.exe` cross-compilation stays green) |

### Test Suite Coverage (`internal/*/*_test.go`)
- **`internal/crypto/crypto_test.go`** — Argon2id derivation, `GenerateSAS` symmetry & domain separation, and directional HKDF reflection rejection.
- **`internal/vault/{vault,contacts}_test.go`** — Envelope `vault.key` CRUD, passphrase rewrap, identity rotation without losing contacts, legacy guard, and encrypted `contacts.json` CRUD + burner zero-disk checks.
- **`internal/protocol/protocol_test.go`** — `SanitizeDownloadName` path-traversal rejection, `PerformHandshake` over `net.Pipe()`, uniform padded wire sizes, cover traffic concurrency, and sanitized `-v` telemetry.
- **`internal/canary/canary_test.go` & `internal/tor/tor_test.go`** — Local TOFU `canary.sha256` pinning/mismatch/update, extracted `tor.exe` SHA-256 verification, and compact Tor circuit parser filtering/dedup/`all`.
- **`internal/clipboard/clipboard_windows_test.go` & `internal/diag/diag_test.go`** — Win32 anti-history format registration, STA WinRT `IClipboardStatics2` activation, 500-line diagnostics ring buffer, and log-level category padding.
- **`internal/tui/{tui_layout,verbose,panic,session}_test.go`** — Framed 3-box exact row budget (`80×24` & `120×34`), 3-pane `Tab` focus cycle, `Ctrl+L` / `/verbose on|off` / `/circuit`, `/panic` RAM + `--shred` wipe, safe `/copy`, passphrase state flow, and accept-byte signaling.

---

## 2. Automated Draft Releases (`.github/workflows/release.yml`)

Triggered by pushing a `v*` Git tag (or manual `workflow_dispatch` with a `tag` input):

1. Runs `go vet ./...` and `go test -race ./...` on `windows-latest`.
2. Compiles the self-contained `veil.exe` (with embedded `tor.exe`).
3. Computes lowercase SHA-256 and writes UTF-8 (no BOM, LF) `SHA256SUMS` (`<sha256>  veil.exe`).
4. Creates a **Draft** GitHub Release via `gh release create` with `veil.exe` and `SHA256SUMS` attached — **never auto-published**, so the maintainer can verify and attach an offline PGP signature first.

---

## 3. Offline PGP Release-Signing & `Veil_Website` Changelog Runbook

Follow this exact cross-repo sequence for every tagged release:

### Step A — Tag & Draft Build (`GNU-LuxTech/Veil`)
```powershell
git tag v1.0.0-Alpha.4
git push origin v1.0.0-Alpha.4
```
Wait for `release.yml` to finish and confirm the Draft Release contains `veil.exe` and `SHA256SUMS`.

### Step B — Offline PGP Sign & Verify (Local Maintainer Machine)
Download `veil.exe` and `SHA256SUMS` from the Draft Release into a clean folder:
```bash
# Confirm local hash matches CI output
sha256sum -c SHA256SUMS

# Sign SHA256SUMS offline with maintainer PGP key
gpg --armor --detach-sign SHA256SUMS

# Verify detached signature before uploading
gpg --verify SHA256SUMS.asc SHA256SUMS
```
Upload `SHA256SUMS.asc` to the Draft GitHub Release on `GNU-LuxTech/Veil`.

### Step C — Publish Canonical Changelog (`GNU-LuxTech/Veil_Website`)
1. Author `content/changelog/<slug>.md` drawing from `Veil_App`'s release notes / `Unreleased` draft.
2. Set both frontmatter fields (supported by `scripts/build-changelog.mjs`):
   ```yaml
   sha256: "<64-hex-sha256-from-SHA256SUMS>"
   pgp_signed: true
   ```
3. *(Optional)* Add a declarative 3-column stepper widget JSON under `content/changelog/widgets/<id>.json` and embed it with `:::widget <id>`.
4. Rebuild and verify drift-free output locally:
   ```powershell
   node scripts/build-changelog.mjs
   node scripts/build-changelog.mjs --check
   ```
5. Commit and push `Veil_Website` so Cloudflare Workers deploys `https://veil.gnuluxtech.com/changelog/<slug>/` (with automatic `SHA256SUMS`, `PGP Signature (.asc)`, and `gpg --verify` UI rows).

### Step D — Apply `--stub` & Publish GitHub Release
```powershell
node scripts/build-changelog.mjs --stub <slug>
```
Paste the generated PGP-aware stub (linking back to the canonical changelog page + checksum/GPG verification block) into the Draft Release notes on `GNU-LuxTech/Veil`, review everything, and click **Publish release**.

*(Users can also run `.\veil.exe --canary-verify` locally once Milestone 4 lands to pin and verify their local binary and extracted `tor.exe`.)*

### Step E — Release Promo Videos & YouTube Private Drafts (`../Veil_Promo/`, Rule 12)
Once Step D is live, AGY proactively asks whether to generate a release promo video (`35–45s` dedicated release video, flagship promo refresh, or skip):
1. **Draft & Approve Script:** Author the release script from `content/changelog/<slug>.md` and get Mattia's explicit approval before spending ElevenLabs credits.
2. **Generate Voiceover (Mattia's Terminal via KeePassXC) & Render:**
   ```powershell
   cd ..\Veil_Promo
   npm run kp:elevenlabs          # run in YOUR terminal: KeePassXC -> RAM env var -> synced audio + captions
   npm run render:all             # exports 16:9 MP4, 9:16 MP4 & 1280x720 thumbnail PNG
   ```
3. **Approve Metadata & Upload Private Drafts (Mattia's Terminal via KeePassXC):** AGY drafts the YouTube title, description, chapters, and tags, runs `npm run upload:youtube:dry` (no secrets), waits for approval, and hands Mattia `npm run kp:youtube` to execute in his own terminal — uploading **both** `16:9` (with custom thumbnail) and `9:16` (`#Shorts`) strictly as **`private`** drafts using KeePassXC RAM-only OAuth credentials (refresh tokens are automatically re-encrypted back into KeePassXC).
4. **Manual Flip & Optional Link:** Mattia reviews and clicks **Public** in YouTube Studio; optionally add a plain outbound YouTube link (no tracking `<iframe>`) to the `Veil_Website` changelog page. Log the promo in [[AGY - Memory]].

---

## 4. Compatibility Policy & Versioning

- **Before `v1.0.0`:** Breaking changes to local files (`~/.veil/*`) and wire framing are permitted freely without backwards-compatibility shims (documented in [[Important Reminders & Follow-Ups]]).
- **From `v1.0.0` onward:** Maintain backwards compatibility across releases and document migrations explicitly inside `content/changelog/<slug>.md`.
