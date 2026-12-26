---
authors: [Mattia]
date: 2026-12-26
time: "01:45"
tags: [veil, sas, tofu, contacts, security, spec]
status: active
---

Back to [[Project Summary]]. Related: [[Cryptography & Identity Architecture]], [[TUI Architecture & Engineering Decisions]], [[Important Reminders & Follow-Ups]].

# SAS Verification & TOFU Key Pinning

> [!warning] Experimental & Unaudited
> SAS verification and TOFU key pinning strengthen authentication beyond automatic `.onion` binding, but they have **not** been independently audited. Always verify codes out-of-band (voice call, in person, or another trusted channel).

---

## 1. Cryptographic Construction (`crypto.go:generateSAS`)

To prevent silent impersonation and give users a human-verifiable guarantee (comparable to Signal's safety numbers), both peers independently derive a deterministic **Short Authentication String (SAS)** and hex fingerprint at the end of `performHandshake`:

1. **Deterministic public-key ordering:** Both 32-byte Ed25519 public keys (`k1`, `k2`) are sorted lexicographically (`if string(k1) > string(k2) { k1, k2 = k2, k1 }`) so initiator and listener always compute the exact same digest.
2. **Domain-separated digest:**
   ```text
   digest = SHA-256("VEIL-SAS-v1" || k1 || k2 || ecdhSecret)
   ```
3. **4-token NATO SAS code:** `digest[0..3]` are each reduced modulo `36` against `natoAlphabet` (26 NATO phonetic words `ALPHA`–`ZULU` + digits `0`–`9`), formatted as:
   ```text
   W1 - W2 - W3 - W4
   ```
   *(e.g., `TANGO - 7 - OSCAR - BRAVO` — $36^4 = 1{,}679{,}616$ combinations).*
4. **Hex fingerprint:** `digest[4:12]` (8 bytes = **16 uppercase hex characters**, formatted `XXXX-XXXX-XXXX-XXXX`, e.g. `4A8F-9C12-1D3E-5F60`).
   - *Minor doc note:* The inline comment in `crypto.go` says "8-character hex fingerprint" — it is actually 8 bytes (16 hex characters plus hyphens).

---

## 2. Interactive Verification Modal (`/sas` & `/verify`)

Both `/sas` and `/verify` open the same centered Lipgloss overlay modal (`showSASModal = true`) inside `StateChat`:

- **Display:** Shows the 4-token NATO code, hex fingerprint, and out-of-band comparison instructions.
- **Dismiss (`Esc`, `q`, `n`, `N`):** Closes the modal without pinning or changing verification status and logs `SAS verification modal dismissed.`.
- **Confirm (`Enter`, `y`, `Y`):**
  - If the peer is **already a saved contact** (`m.peerNick != ""`): updates `contacts[strings.ToLower(m.peerNick)]` on disk with `PubKey: m.peerPubB64` and `Verified: true`, sets `m.peerVerified = true`, closes the modal, and confirms verification in chat.
  - If the peer is **not yet saved** (`m.peerNick == ""`): transitions directly inside the modal to the **Save Verified Contact** nickname prompt (`sasPromptSaveContact = true`, `sasNickInput`), allowing the user to name and persist the newly verified peer with `PubKey` and `Verified: true` (or `Esc` to skip saving while keeping the verification message).

---

## 3. TOFU UX Design — Three Distinct States

Implemented in `c73bbec` (`2026-08-23`) based on explicit UX philosophy separating normal trusted reconnects from real attack cases:

| Scenario | Condition | Behavior |
| :--- | :--- | :--- |
| **Verified reconnect** (*silent confidence*) | Known contact with `c.Verified == true` and (`c.PubKey == ""` or `c.PubKey == m.peerPubB64`) | No repeated ritual. Displays `✓ Peer identity: VERIFIED` in chat and `[✓ VERIFIED]` badge in the chat header. |
| **Unverified contact** | Saved contact not yet SAS-confirmed (or unknown peer) | Displays inline NATO SAS code & fingerprint in chat, `(unverified)` badge in the header/contacts list. |
| **Key mismatch** (*loud attack warning*) | Saved contact where `c.PubKey != "" && c.PubKey != m.peerPubB64` | Enters `StateKeyMismatchWarning` before chat opens: displays loud `⚠⚠⚠ WARNING: Peer identity does NOT match previously pinned key!`, explains reinstall/lost key vs. impersonation, prints the new NATO code & fingerprint, and prompts `Proceed anyway? [y/N]` (aborting on `n`/`N`/`Esc`, or continuing marked **UNVERIFIED** on `y`/`Y`/`Enter`). |

### Inline Verification Badges in Saved Contacts (`main.go:contactItem`)

- Verified contact title: `✓ <Name>` · description: `<address>.onion  (verified)`
- Unverified contact title: `<Name>` · description: `<address>.onion  (unverified)`

---

## 4. Contact Book Storage (`contacts.go`)

- **File path:** `~/.veil/contacts.json` (fallback `.veil-contacts.json`), directory mode `0700`, file mode `0600`.
- **Schema (`Contact`):**
  ```json
  {
    "alice": {
      "name": "Alice",
      "address": "<56-char-onion-id-without-suffix>",
      "pubkey": "<base64-encoded-Ed25519-public-key>",
      "verified": true
    }
  }
  ```
- **Normalization & lookup:** Map keys are `strings.ToLower(strings.TrimSpace(name))`; `.onion` suffix is stripped on write and lookup (`strings.EqualFold`).
- **Legacy migration:** `LoadContacts` attempts to decode `map[string]Contact` first and transparently falls back to legacy `map[string]string` files (marking migrated entries `Verified: false` with empty `PubKey`).
- **Known limitation:** `contacts.json` is stored in **plaintext** (including pinned public keys and verification status). Encrypting it at rest is tracked in [[Important Reminders & Follow-Ups]].

---

## 5. Audit Findings (Flagged for Future Fix)

1. **Missing `0x01` accept byte on two server-side paths (`main.go`):**
   - `dialPeerCmd` blocks at `io.ReadFull(conn, status)` waiting for the listener to write `0x01` (accept) or `0x00` (reject).
   - Manual acceptance in `StatePrompt` correctly writes `[]byte{0x01}`.
   - However, when the **server** enters chat via `--auto-accept` (`StateLoading` → `incomingConnectionMsg`) or chooses `y` at `StateKeyMismatchWarning`, `main.go` transitions straight into `StateChat` **without** writing `[]byte{0x01}` — causing the dialer to hang waiting for the acceptance signal.
2. **Rejecting on server-side `StateKeyMismatchWarning`:** Pressing `n`/`Esc` closes `m.conn` cleanly (returning the server to `StateMainMenu` rather than waiting for another connection), which unblocks the client with a dropped-connection error.
3. **Non-atomic write in `SaveContacts`:** Comment states "writes the contacts map to disk atomically", while implementation calls `os.WriteFile` directly (not temp-file + `os.Rename`).
4. **Auto-pinning gap on `StatePrompt` vs `/add`:** Unverified peers saved via `/add` store `m.peerPubB64` with `Verified: m.peerVerified` (`false`), which does establish TOFU pinning for future mismatch detection. Note that saving via Join screen `Ctrl+S` stores empty `PubKey: ""`, so pinning only starts after a verified/chat `/add` or SAS confirmation.
