---
authors: [Mattia]
date: 2026-12-28
time: "23:24"
tags: [veil, brainstorm, future, forum, bbs, tor, monetization, architecture]
status: draft
---

Back to [[Project Summary]]. Related: [[Ephemeral Group Rooms & Lobby Architecture]], [[Cryptography & Identity Architecture]], [[LICENSE]], [[TRADEMARK]], [[Important Reminders & Follow-Ups]].

# Decentralized Tor Forum & Sibling Product Exploration (Draft — Post-`v1.0.0`)

> [!info] Strategic Brainstorm Record
> Captured on `2026-12-28` as a long-term exploration track — deliberately kept **out of scope** for `Veil` (`v1.0.0-Alpha.6` → `v1.0.0`) so Veil stays laser-focused as a pure, auditable, zero-persistence messenger while building brand trust for `GNU-LuxTech`.

---

## 1. Core Concept — Classic Forum / BBS Over Tor & Ed25519 Keypairs

Explore a **classic phpBB/BBS-style private & community forum** powered by the cryptographic and transport patterns proven in Veil:

- **Keypair identity (`Ed25519`):** No phone numbers, no email sign-ups, no corporate identity brokers — every post, reply, and moderation action is cryptographically signed by its author's Ed25519 key (building on Veil's `VEIL-ROOM-MSG-v1` envelope concept).
- **Tor v3 `.onion` transport:** Community hubs run over Tor onion services with zero IP leakage and zero NAT/port-forwarding friction.
- **Why a separate sibling product (NOT a "Social" tab inside Veil):**
  - Veil's core trust promise is **strictly synchronous, RAM-only, zero disk history**.
  - A forum is inherently **asynchronous and persistent** (threads, boards, and posts must survive offline periods).
  - Keeping them as **two clean sibling repos/products** under `GNU-LuxTech` preserves Veil's tight security audit surface while allowing the forum to evolve its own storage, moderation, and monetization model.

---

## 2. Licensing & Code-Reuse Considerations

- **Sole-author dual-licensing flexibility:** Because `Mattia` / `GNU-LuxTech` is the sole copyright author of Veil's original codebase, original components can legally be reused under another license in a separate sibling project.
- **Permissive dependency stack:** All current Veil dependencies (`cretz/bine`, `bubbletea`, `lipgloss`, `golang.org/x/crypto`, embedded `tor.exe`) use permissive MIT/BSD licenses (no GPL copyleft conflicts).
- **External PR watch-out:** Before accepting external third-party PRs into `GNU-LuxTech/Veil` without a CLA, remember third-party GPLv3 contributions cannot be re-licensed into non-GPL projects. If shared libraries are ever extracted for cross-product reuse, isolate them cleanly as author-owned or permissive packages from day one.

---

## 3. Monetization & Trust Analysis (Privacy Market Reality)

> [!warning] Closed-Source Privacy Client Trap
> In the privacy/Tor ecosystem, **closed-source clients trigger immediate distrust** (*"backdoor / honeypot?"*) and kill organic adoption. Successful privacy businesses (Mullvad, Proton, Bitwarden, Element/Matrix, Obsidian Sync, paid Nostr relays) keep the **client open-source for verifiable trust** and monetize **infrastructure, convenience, or anti-spam passes**.

### Candidate Sustainable Business Models to Research
1. **Managed Tor Forum Hosting (Turnkey SaaS — Strongest Fit):**
   - Open-source client + free self-hostable community node (Raspberry Pi / VPS).
   - Paid managed hosting (**\$5–\$20/month**) for communities that want 99.9% uptime, zero sysadmin maintenance, encrypted-blob backups, vanity `.onion` prefixes, and Tor DoS/PoW spam protection.
2. **Privacy-Preserving Anti-Spam Entry Passes:**
   - Small membership/relay fee payable anonymously via **Monero (`XMR`)**, **Bitcoin Lightning**, or blind tokens — simultaneously eliminates anonymous forum spam/bots and funds ongoing operations.
3. **Paid Signed GUI Convenience Builds / Pro Organization Features:**
   - Source code stays open on GitHub, while signed/notarized auto-updating desktop/mobile GUI installers or advanced multi-admin moderation tools carry a paid license.

---

## 4. Locked Sequencing Plan

1. **Now (Primary Focus — `GNU-LuxTech/Veil`):** Ship **`v1.0.0-Alpha.6` → `v1.0.0`** (plus the future desktop GUI track `cmd/veil-gui/` + `internal/gui/` with native `HWND` `WDA_EXCLUDEFROMCAPTURE` screen-capture protection). Veil serves as the flagship open-source reputation engine for `GNU-LuxTech`.
2. **Next (Dedicated Sibling Repo — Post-`v1.0.0`):** Once Veil reaches stability and an audience, conduct market & architecture research and prototype the Tor Forum / BBS in its own repository with a clear open-client + infrastructure monetization model.

---

## 5. Open Research Questions

- [ ] **Architecture model:** Self-hosted invite-only community hubs (classic phpBB/Discord-over-Tor) vs. global gossip/relay social feed (Nostr/SSB-over-Tor)?
- [ ] **Persistence & moderation:** How are encrypted threads stored/pruned on community hubs, and how do admins moderate spam/abuse without breaking author signature guarantees?
- [ ] **Anti-spam economics:** Hashcash/Equix PoW + optional anonymous Monero/Lightning pass vs. invite-only knock tokens?
- [ ] **Legal & compliance posture:** Hosting liability considerations for managed Tor hubs (self-hosted open software vs. operated infrastructure — critical legal review before offering managed hosting!).
