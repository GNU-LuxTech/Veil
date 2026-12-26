---
authors: [Mattia]
date: 2026-12-24
time: "02:28"
tags: [veil, reminders, security, operations]
status: active
---

Back to [[Project Summary]]. Related: [[AGY - Instructions]], [[AGY - Active Development Memory]].

# Important Reminders & Follow-Ups

Operational, security, release-engineering, and repository hygiene items for `GNU-LuxTech/Veil`.

---

## 1. Versioning & Compatibility Policy
- **Pre-`v1.0.0` (Current):** **No backwards compatibility** is guaranteed until `v1.0.0` is officially released. Clean breaking changes to local vault files (`~/.veil/*`) and the wire protocol are permitted during alpha hardening (e.g., M2 KEK-DEK `vault.key` envelope and M3 directional HKDF-SHA256 padded framing).
- **Post-`v1.0.0`:** Starting with the official `v1.0.0` release, maintain backwards compatibility (or ship explicit, documented migrations) across releases.

---

## 2. Release Integrity & PGP Signing
- [ ] Generate and publish a dedicated PGP/GPG release signing key (and document its fingerprint in root `README.md` / release announcements).
- [ ] For every GitHub release artifact (`veil.exe` and future cross-platform binaries), generate `SHA256SUMS` (automated via `.github/workflows/release.yml` into a Draft Release) and attach an offline detached signature `SHA256SUMS.asc`.
- [ ] Verify downloaded release artifacts locally with `gpg --verify SHA256SUMS.asc SHA256SUMS` and `Get-FileHash` / `sha256sum -c` before publishing and updating `Veil_Website` (`pgp_signed: true`, `--stub <slug>`). See [[CI-CD & Release Pipeline]].

---

## 3. Embedded `tor.exe` Maintenance
- [ ] Track [Tor Project Expert Bundle](https://www.torproject.org/download/tor/) releases for security advisories affecting the bundled `tor.exe`.
- [ ] Always verify the official Tor Project GPG signature on the Expert Bundle archive before replacing `tor.exe` in the repo root.
- [ ] Record any `tor.exe` version bump, checksum, and verification test in [[AGY - Active Development Memory]].

---

## 4. Security Audit Readiness & Hardening Checklist
- [x] Wire up the `--change-passphrase` UI flow (CLI flag + Main Menu) and re-wrap `vault.key` atomically *(M2, `2026-12-26`, `[P3.5]`)*
- [x] Encrypt `~/.veil/contacts.json` at rest via M2's KEK-DEK `vault.key` envelope (`HKDF-SHA256(rootKey, "VEIL-CONTACTS-v1")` + XChaCha20-Poly1305) *(M2, `2026-12-26`, `[P4.4]`)*
- [ ] Live-test `-v` verbose diagnostic mode (`.\veil.exe -v --listen` and `.\veil.exe -v --connect <address>.onion`) and verify stderr rendering + `circuit-status` parsing without breaking Bubble Tea's alt-screen.
- [x] Sanitize `-v` handshake logging (`main.go:performHandshake`) so it no longer prints 8 bytes of the derived `SHA-256(ECDH)` session key; gate `t.Control.GetInfo` behind `if verboseMode && t.Control != nil` in `startTorCmd` *(M1, `2026-12-26`)*.
- [x] Fix missing `0x01`/`0x00` acceptance-byte write on server-side `autoAccept` (`StateLoading` → `incomingConnectionMsg`) and `StateKeyMismatchWarning` flows in `main.go` *(M1, `2026-12-26`)*.
- [x] Sanitize incoming file-offer filenames with `sanitizeDownloadName` (`filepath.Base` + separator/drive/null checks) in `/accept` and `autoAccept` *(M1, `2026-12-26`)*.
- [x] Fix 3 `go vet ./...` redundant trailing newlines inside `fmt.Println(...)` in `main.go:flag.Usage` *(M1, `2026-12-26`)*.
- [x] Implement atomic temp-file + `Chmod` + `Sync` + `Rename` writes in `contacts.go:SaveContacts` *(M1, `2026-12-26`)*.
- [ ] Keep the **experimental / unaudited** disclaimer accurate across root `README.md`, [[README]], [[Project Summary]], and the Core Technical Specifications whenever cryptographic, handshake, SAS, key-pinning, or Tor behavior changes (Rule 9).
- [ ] Evaluate roadmap hardening items prior to external security audit:
  - [x] `/panic` emergency RAM wipe (`F12` + opt-in `/panic --shred`, best-effort under Go GC) *(M4, `2026-12-26`, `[P4.6]`)*
  - [x] Traffic padding (`512B` / `32 KiB` CSPRNG padding) + randomized-jitter `MsgTypeDummy` cover frames *(M3, `2026-12-26`, `[P4.5]`)*
  - [x] Binary canary / tamper detection mode (`~/.veil/canary.sha256`, `--canary-verify`, `--canary-update`, extracted `tor.exe` check) *(M4, `2026-12-26`, `[P4.6]`)*
  - [x] Migrate session key derivation from raw `SHA-256(secret)` to directional transcript-bound HKDF-SHA256 *(M3, `2026-12-26`, `[P4.5]`)*
  - [ ] Post-quantum / hybrid handshake review (noting current Ed25519/X25519 assumptions)
  - [x] Automated Go unit tests for `crypto.go` (`encryptIdentity`/`decryptIdentity`/`generateSAS`), `contacts.go` (including legacy migration & atomic writes), and handshake/framing/sanitization protocol logic *(M1, `2026-12-26`; expand in M2–M4)*.

---

## 5. Git & Vault Hygiene Follow-Ups
- [x] **Optional (requires explicit Rule 8 consent):** Untrack already-committed Obsidian plugin/UI files so local workspace noise stops appearing in diffs *(executed `2026-12-24` with explicit consent; staged in Git index, ready for next commit)*:
  ```powershell
  git rm -r --cached Veil_Obsidian_Vault/.obsidian
  ```
- [x] Review and decide whether to clean up untracked root files `README0.md` and `README.1.md` *(resolved `2026-12-24`: promoted `README.1.md` to root `README.md`, removed `README0.md` and `README.1.md`, synced vault [[README]])*.
- [ ] Optionally add brief Documentation Vault links in the repository root `README.md` pointing to `Project Summary.md`, `AGY - Memory.md`, and `AGY - Active Development Memory.md`.
- [ ] Confirm `go.sum` and `go.mod` stay tidy and run `go vet ./...`, `go build ./...`, and `go test ./...` before any Go release tag.
