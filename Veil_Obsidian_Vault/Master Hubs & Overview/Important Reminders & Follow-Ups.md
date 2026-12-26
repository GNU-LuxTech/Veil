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

## 1. Release Integrity & PGP Signing
- [ ] Generate and publish a dedicated PGP/GPG release signing key (and document its fingerprint in root `README.md` / release announcements).
- [ ] For every GitHub release artifact (`veil.exe` and future cross-platform binaries), generate `SHA256SUMS` and a detached signature `SHA256SUMS.asc`.
- [ ] Verify downloaded release artifacts locally with `gpg --verify SHA256SUMS.asc SHA256SUMS` and `Get-FileHash` / `sha256sum -c` before announcing a release.

---

## 2. Embedded `tor.exe` Maintenance
- [ ] Track [Tor Project Expert Bundle](https://www.torproject.org/download/tor/) releases for security advisories affecting the bundled `tor.exe`.
- [ ] Always verify the official Tor Project GPG signature on the Expert Bundle archive before replacing `tor.exe` in the repo root.
- [ ] Record any `tor.exe` version bump, checksum, and verification test in [[AGY - Active Development Memory]].

---

## 3. Security Audit Readiness & Hardening Checklist
- [ ] Wire up the `--change-passphrase` UI flow (currently listed as a known issue in root `README.md` and [[Project Summary]]).
- [ ] Live-test `-v` verbose diagnostic mode (`.\veil.exe -v --listen` and `.\veil.exe -v --connect <address>.onion`) and verify stderr rendering + `circuit-status` parsing without breaking Bubble Tea's alt-screen.
- [ ] Sanitize `-v` handshake logging (`main.go:1998`) so it no longer prints 8 bytes of the derived `SHA-256(ECDH)` session key; also gate `t.Control.GetInfo` calls behind `if verboseMode && t.Control != nil` in `startTorCmd`.
- [ ] Fix missing `0x01` acceptance-byte write on server-side `autoAccept` (`StateLoading` → `incomingConnectionMsg`) and `StateKeyMismatchWarning` (`y` continuation) flows in `main.go` so the dialer does not hang at `io.ReadFull(conn, status)`.
- [ ] Sanitize incoming file-offer filenames with `filepath.Base(offer.Name)` in `/accept` and `autoAccept` before joining with `~/Downloads/` to prevent path traversal.
- [ ] Fix 3 `go vet ./...` redundant trailing newlines inside `fmt.Println(...)` in `main.go:flag.Usage` (lines `1795`, `1804`, `1812`), which currently also block `go test ./...`.
- [ ] Keep the **experimental / unaudited** disclaimer accurate across root `README.md`, [[README]], [[Project Summary]], and the Core Technical Specifications whenever cryptographic, handshake, SAS, key-pinning, or Tor behavior changes (Rule 9).
- [ ] Clearly document that `~/.veil/contacts.json` (including pinned public keys) is currently stored in plaintext — and evaluate encrypting it at rest.
- [ ] Evaluate roadmap hardening items prior to external security audit:
  - [ ] `/panic` emergency RAM wipe
  - [ ] Traffic padding / cover traffic
  - [ ] Binary canary / tamper detection mode
  - [ ] Migrate session key derivation from raw `SHA-256(secret)` to domain-separated HKDF-SHA256
  - [ ] Post-quantum / hybrid handshake review (noting current Ed25519/X25519 assumptions)
  - [ ] Automated Go unit tests for `crypto.go` (`encryptIdentity`/`decryptIdentity`/`generateSAS`) and `contacts.go` (including legacy migration and atomic temp-file + rename writes)

---

## 4. Git & Vault Hygiene Follow-Ups
- [x] **Optional (requires explicit Rule 8 consent):** Untrack already-committed Obsidian plugin/UI files so local workspace noise stops appearing in diffs *(executed `2026-12-24` with explicit consent; staged in Git index, ready for next commit)*:
  ```powershell
  git rm -r --cached Veil_Obsidian_Vault/.obsidian
  ```
- [x] Review and decide whether to clean up untracked root files `README0.md` and `README.1.md` *(resolved `2026-12-24`: promoted `README.1.md` to root `README.md`, removed `README0.md` and `README.1.md`, synced vault [[README]])*.
- [ ] Optionally add brief Documentation Vault links in the repository root `README.md` pointing to `Project Summary.md`, `AGY - Memory.md`, and `AGY - Active Development Memory.md`.
- [ ] Confirm `go.sum` and `go.mod` stay tidy and run `go vet ./...`, `go build ./...`, and `go test ./...` before any Go release tag.
