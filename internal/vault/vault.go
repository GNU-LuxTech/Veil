// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

package vault

import (
	"crypto/ed25519"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/GNU-LuxTech/Veil/internal/crypto"
	"golang.org/x/crypto/chacha20poly1305"
)

const (
	KeySize          = 32
	hkdfInfoIdentity = "VEIL-IDENTITY-v1"
	hkdfInfoContacts = "VEIL-CONTACTS-v1"

	// FileSize: [16B salt] | [24B nonce] | [32B rootKey + 16B Poly1305 tag] = 88 bytes
	FileSize = crypto.SaltSize + crypto.NonceSize + KeySize + chacha20poly1305.Overhead

	// IdentityFileSize: [24B nonce] | [64B Ed25519 privkey + 16B Poly1305 tag] = 104 bytes
	IdentityFileSize = crypto.NonceSize + ed25519.PrivateKeySize + chacha20poly1305.Overhead
)

// ErrLegacyVaultDetected is returned when pre-envelope ~/.veil/ files exist without vault.key.
// Per Veil's pre-v1.0.0 compatibility policy, alpha users reset ~/.veil/ before initializing the envelope vault.
var ErrLegacyVaultDetected = errors.New("pre-envelope ~/.veil/ files detected without vault.key; back up and remove legacy identity.key / contacts.json to initialize the new encrypted vault")

// VaultKeyPath returns the path to ~/.veil/vault.key (or test override).
func VaultKeyPath() string {
	dir, err := ConfigDir()
	if err != nil {
		return ".veil-vault.key"
	}
	return filepath.Join(dir, "vault.key")
}

// IdentityKeyPath returns the path to ~/.veil/identity.key (or test override).
func IdentityKeyPath() string {
	dir, err := ConfigDir()
	if err != nil {
		return ".veil-identity.key"
	}
	return filepath.Join(dir, "identity.key")
}

// HasLegacyPreEnvelopeFiles reports whether standalone identity.key or contacts.json exist without vault.key.
func HasLegacyPreEnvelopeFiles() bool {
	if _, err := os.Stat(VaultKeyPath()); err == nil {
		return false
	}
	if _, err := os.Stat(IdentityKeyPath()); err == nil {
		return true
	}
	if _, err := os.Stat(ContactsFilePath()); err == nil {
		return true
	}
	return false
}

// sealWithKey encrypts plaintext with XChaCha20-Poly1305 and a fresh random 24-byte nonce.
// Output format: [24B nonce] | [ciphertext + 16B Poly1305 tag].
func sealWithKey(key, plaintext []byte) ([]byte, error) {
	if len(key) != KeySize {
		return nil, fmt.Errorf("invalid key size: got %d, want %d", len(key), KeySize)
	}
	nonce := make([]byte, crypto.NonceSize)
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, fmt.Errorf("failed to generate nonce: %w", err)
	}
	aead, err := chacha20poly1305.NewX(key)
	if err != nil {
		return nil, fmt.Errorf("failed to initialize XChaCha20-Poly1305: %w", err)
	}
	ct := aead.Seal(nil, nonce, plaintext, nil)
	out := make([]byte, crypto.NonceSize+len(ct))
	copy(out[:crypto.NonceSize], nonce)
	copy(out[crypto.NonceSize:], ct)
	return out, nil
}

// openWithKey authenticates and decrypts a [24B nonce][ciphertext + 16B tag] blob.
func openWithKey(key, blob []byte) ([]byte, error) {
	if len(key) != KeySize {
		return nil, fmt.Errorf("invalid key size: got %d, want %d", len(key), KeySize)
	}
	if len(blob) < crypto.NonceSize+chacha20poly1305.Overhead {
		return nil, errors.New("invalid or corrupted encrypted file size")
	}
	aead, err := chacha20poly1305.NewX(key)
	if err != nil {
		return nil, fmt.Errorf("failed to initialize XChaCha20-Poly1305: %w", err)
	}
	pt, err := aead.Open(nil, blob[:crypto.NonceSize], blob[crypto.NonceSize:], nil)
	if err != nil {
		return nil, errors.New("decryption failed: wrong key or corrupted/tampered file")
	}
	return pt, nil
}

// deriveSubkey derives a domain-separated 32-byte subkey from rootKey using HKDF-SHA256.
func deriveSubkey(rootKey []byte, info string) ([]byte, error) {
	if len(rootKey) != KeySize {
		return nil, fmt.Errorf("invalid root key size: got %d, want %d", len(rootKey), KeySize)
	}
	return hkdf.Key(sha256.New, rootKey, nil, info, KeySize)
}

// wrapRootKey protects rootKey with a master passphrase via Argon2id + XChaCha20-Poly1305.
// Output format: [16B salt] | [24B nonce] | [32B ct + 16B Poly1305 tag] (88 bytes).
func wrapRootKey(rootKey, passphrase []byte) ([]byte, error) {
	if len(rootKey) != KeySize {
		return nil, fmt.Errorf("invalid root key size: got %d, want %d", len(rootKey), KeySize)
	}
	salt := make([]byte, crypto.SaltSize)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return nil, fmt.Errorf("failed to generate salt: %w", err)
	}
	kek := crypto.DeriveKeyBytes(passphrase, salt)
	defer crypto.WipeBytes(kek)

	sealed, err := sealWithKey(kek, rootKey)
	if err != nil {
		return nil, err
	}
	out := make([]byte, crypto.SaltSize+len(sealed))
	copy(out[:crypto.SaltSize], salt)
	copy(out[crypto.SaltSize:], sealed)
	return out, nil
}

// unwrapRootKey recovers the 32-byte rootKey from vault.key using the master passphrase.
func unwrapRootKey(blob, passphrase []byte) ([]byte, error) {
	if len(blob) != FileSize {
		return nil, errors.New("invalid or corrupted vault.key size")
	}
	salt := blob[:crypto.SaltSize]
	kek := crypto.DeriveKeyBytes(passphrase, salt)
	defer crypto.WipeBytes(kek)

	rootKey, err := openWithKey(kek, blob[crypto.SaltSize:])
	if err != nil {
		return nil, errors.New("incorrect passphrase or corrupted vault.key")
	}
	if len(rootKey) != KeySize {
		crypto.WipeBytes(rootKey)
		return nil, errors.New("decrypted root key size is invalid")
	}
	return rootKey, nil
}

// Create generates a fresh random 32-byte rootKey, wraps it into ~/.veil/vault.key (0600),
// wipes passphrase from RAM, and returns the unlocked rootKey.
func Create(passphrase []byte) ([]byte, error) {
	defer crypto.WipeBytes(passphrase)
	if HasLegacyPreEnvelopeFiles() {
		return nil, ErrLegacyVaultDetected
	}
	rootKey := make([]byte, KeySize)
	if _, err := io.ReadFull(rand.Reader, rootKey); err != nil {
		return nil, fmt.Errorf("failed to generate root key: %w", err)
	}
	wrapped, err := wrapRootKey(rootKey, passphrase)
	if err != nil {
		crypto.WipeBytes(rootKey)
		return nil, err
	}
	if err := AtomicWriteFile(VaultKeyPath(), wrapped, 0600); err != nil {
		crypto.WipeBytes(rootKey)
		return nil, err
	}
	return rootKey, nil
}

// Unlock decrypts ~/.veil/vault.key using passphrase, wipes passphrase from RAM,
// and returns the unlocked 32-byte rootKey.
func Unlock(passphrase []byte) ([]byte, error) {
	defer crypto.WipeBytes(passphrase)
	blob, err := os.ReadFile(VaultKeyPath())
	if err != nil {
		return nil, fmt.Errorf("failed to read vault.key: %w", err)
	}
	return unwrapRootKey(blob, passphrase)
}

// Rewrap verifies currentPass against vault.key and atomically re-wraps the same rootKey
// under newPass with a fresh salt and nonce. Both passphrase slices are wiped.
// identity.key and contacts.json remain completely untouched on disk.
func Rewrap(currentPass, newPass []byte) ([]byte, error) {
	defer crypto.WipeBytes(newPass)
	rootKey, err := Unlock(currentPass) // wipes currentPass
	if err != nil {
		return nil, err
	}
	wrapped, err := wrapRootKey(rootKey, newPass)
	if err != nil {
		crypto.WipeBytes(rootKey)
		return nil, err
	}
	if err := AtomicWriteFile(VaultKeyPath(), wrapped, 0600); err != nil {
		crypto.WipeBytes(rootKey)
		return nil, err
	}
	return rootKey, nil
}

// SaveEncryptedIdentity encrypts priv under HKDF(rootKey, "VEIL-IDENTITY-v1") and writes identity.key atomically.
func SaveEncryptedIdentity(rootKey []byte, priv ed25519.PrivateKey) error {
	if len(priv) != ed25519.PrivateKeySize {
		return fmt.Errorf("invalid Ed25519 private key size: %d", len(priv))
	}
	idKey, err := deriveSubkey(rootKey, hkdfInfoIdentity)
	if err != nil {
		return err
	}
	defer crypto.WipeBytes(idKey)

	sealed, err := sealWithKey(idKey, priv)
	if err != nil {
		return err
	}
	return AtomicWriteFile(IdentityKeyPath(), sealed, 0600)
}

// LoadOrCreateEncryptedIdentity loads ~/.veil/identity.key using HKDF(rootKey, "VEIL-IDENTITY-v1").
// If identity.key is missing (e.g., first run or user deleted it to rotate .onion), a new keypair
// is generated and saved without affecting encrypted contacts.json.
func LoadOrCreateEncryptedIdentity(rootKey []byte) (ed25519.PrivateKey, bool, error) {
	idKey, err := deriveSubkey(rootKey, hkdfInfoIdentity)
	if err != nil {
		return nil, false, err
	}
	defer crypto.WipeBytes(idKey)

	blob, err := os.ReadFile(IdentityKeyPath())
	if os.IsNotExist(err) {
		_, priv, genErr := ed25519.GenerateKey(rand.Reader)
		if genErr != nil {
			return nil, false, fmt.Errorf("failed to generate identity: %w", genErr)
		}
		if saveErr := SaveEncryptedIdentity(rootKey, priv); saveErr != nil {
			crypto.WipeBytes(priv)
			return nil, false, saveErr
		}
		return priv, true, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("failed to read identity.key: %w", err)
	}
	if len(blob) != IdentityFileSize {
		return nil, false, errors.New("invalid or corrupted identity.key size")
	}
	privBytes, err := openWithKey(idKey, blob)
	if err != nil {
		return nil, false, fmt.Errorf("failed to decrypt identity.key: %w", err)
	}
	if len(privBytes) != ed25519.PrivateKeySize {
		crypto.WipeBytes(privBytes)
		return nil, false, errors.New("decrypted identity key size is invalid")
	}
	return ed25519.PrivateKey(privBytes), false, nil
}
