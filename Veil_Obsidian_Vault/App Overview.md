# Veil — App Overview & Project Structure

## 📌 Project Summary
**Veil** is a terminal-based, session-only, peer-to-peer (P2P) encrypted messaging application built in Go. It operates exclusively over the **Tor network using v3 Onion Services**, ensuring complete IP anonymity, NAT traversal, and a zero-server infrastructure.

### Core Philosophy
* **Zero Persistence**: Messages and session keys exist solely in memory (RAM). Nothing is stored on disk or logged.
* **Zero Identity**: No phone numbers, emails, or central registries. Identity is defined by an Ed25519 keypair and derived 56-character `.onion` address.
* **Zero Infrastructure**: Direct peer-to-peer communication over Tor onion services.
* **Synchronous Only**: Both peers must be online at the same time to communicate.

---

## 📂 File & Directory Structure

```
Veil/
├── Veil_Obsidian_Vault/       # Internal documentation & Obsidian vault
│   ├── App Overview.md         # This overview note
│   └── Benvenuto.md           # Welcome note
├── contacts.go                 # Contact management & JSON disk storage
├── crypto.go                   # Encryption, Argon2id key derivation & SAS generation
├── go.mod                      # Go module definition & dependency map
├── go.sum                      # Go module dependency checksums
├── main.go                     # Main entrypoint, TUI (Bubbletea), Tor daemon & P2P engine
├── tor.exe                     # Embedded Tor binary for Windows (go:embed resource)
├── rsrc_windows_386.syso       # Windows resource compilation (32-bit icon/manifest)
├── rsrc_windows_amd64.syso     # Windows resource compilation (64-bit icon/manifest)
├── VEIL_PROJECT.md             # Project vision, architecture & roadmap specification
├── README.md                   # Repository README
├── LICENSE.md                  # GPLv3 License
└── TRADEMARK.md                # Trademark guidelines
```

---

## 🏗️ Architectural Components

### 1. Main Application & UI (`main.go`)
* **TUI Engine**: Built using [Charm Bubble Tea](https://github.com/charmbracelet/bubbletea), [Lipgloss](https://github.com/charmbracelet/lipgloss), and [Bubbles](https://github.com/charmbracelet/bubbles).
* **App State Machine**: Manages flows across `StateSplash`, `StateMainMenu`, `StateInputAddress`, `StateLoading`, `StatePrompt`, `StateChat`, `StateCreatePassphrase`, `StateEnterPassphrase`, `StateChangePassphrase`, and `StateKeyMismatchWarning`.
* **Tor Integration**: Uses [`bine`](https://github.com/cretz/bine) to launch and control an embedded Tor daemon instance using the embedded `tor.exe`.
* **Networking & Protocol**: Manages inbound onion service listeners and outbound SOCKS5 connections over Tor, performing length-prefixed encrypted frame streaming.
* **Command Dispatch**: Handles slash commands (`/send`, `/clip`, `/clear`, `/whoami`, `/whois`, `/disconnect`, `/help`).

### 2. Cryptographic Subsystem (`crypto.go`)
* **Identity Encryption**: Encrypts the local Ed25519 identity key (`~/.veil/identity.key`) using **Argon2id** (3 iterations, 64MB memory, 4 threads) and **XChaCha20-Poly1305**.
* **Short Authentication String (SAS)**: Computes a deterministic 4-word NATO alphabet verification code (`generateSAS`) and an 8-character hex fingerprint derived from both public keys and the shared secret via SHA-256.

### 3. Contact Book Manager (`contacts.go`)
* **Storage**: Atomic JSON persistence at `~/.veil/contacts.json` (permissions `0600`).
* **Pinning & Verification**: Tracks contact nicknames, onion addresses, base64-encoded Ed25519 public key pinning (`PubKey`), and manual verification status (`Verified`).
* **Backward Compatibility**: Automatically migrates legacy string-map format contacts.

---

## 🛠️ Technology Stack & Dependencies

| Layer | Technology | Function |
| :--- | :--- | :--- |
| **Language** | Go 1.26.5 | Core codebase |
| **TUI** | `charmbracelet/bubbletea` & `lipgloss` | Interactive terminal UI & styling |
| **Tor Controller** | `cretz/bine` | Programmatic control of embedded Tor daemon |
| **Cryptography** | `golang.org/x/crypto` | Argon2id, ChaCha20-Poly1305, X25519 ECDH, Ed25519 |
| **Target OS** | Windows (x86/x64) / Cross-platform Go | Primary binary build target with embedded `tor.exe` |

---

## 🔐 Security & Connection Workflow

```
[Peer A]                                                    [Peer B]
  │                                                            │
  ├────── Tor Onion Service Connection Setup (Bine) ───────────┤
  │                                                            │
  ├────── X25519 ECDH Ephemeral Session Key Exchange  ─────────┤
  │                                                            │
  ├────── SAS Verification (4 NATO Words & Hex Fingerprint) ───┤
  │                                                            │
  └────── E2EE Frame Streaming (ChaCha20-Poly1305 in RAM) ─────┘
```

1. **Identity**: Ed25519 keypair loaded or generated at startup. The onion address is derived directly from the public key.
2. **Dialing / Listening**: Peer A dials Peer B's 56-character `.onion` address over Tor SOCKS5.
3. **Session Handshake**: Peers execute an X25519 key exchange to establish an in-memory ChaCha20-Poly1305 key.
4. **Key Pinning & SAS**: Peers can compare the SAS code and pin public keys in contacts for anti-MITM protection.
5. **Session Termination**: When disconnected, RAM memory is freed; zero data remains.

[[VEIL_PROJECT]]