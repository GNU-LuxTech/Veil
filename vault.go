package main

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
	"runtime"

	"golang.org/x/crypto/chacha20poly1305"
)

const (
	vaultKeySize     = 32
	hkdfInfoIdentity = "VEIL-IDENTITY-v1"
	hkdfInfoContacts = "VEIL-CONTACTS-v1"

	// vault.key: [16B salt] | [24B nonce] | [32B rootKey + 16B Poly1305 tag] = 88 bytes
	vaultFileSize = saltSize + nonceSize + vaultKeySize + chacha20poly1305.Overhead

	// identity.key: [24B nonce] | [64B Ed25519 privkey + 16B Poly1305 tag] = 104 bytes
	identityFileSize = nonceSize + ed25519.PrivateKeySize + chacha20poly1305.Overhead
)

// ErrLegacyVaultDetected is returned when pre-envelope ~/.veil/ files exist without vault.key.
// Per Veil's pre-v1.0.0 compatibility policy, alpha users reset ~/.veil/ before initializing the envelope vault.
var ErrLegacyVaultDetected = errors.New("pre-envelope ~/.veil/ files detected without vault.key; back up and remove legacy identity.key / contacts.json to initialize the new encrypted vault")

// wipeBytes overwrites a mutable byte slice in place and keeps it live so the compiler cannot elide the wipe.
func wipeBytes(b []byte) {
	if len(b) == 0 {
		return
	}
	clear(b)
	runtime.KeepAlive(b)
}

// vaultKeyPath returns the path to ~/.veil/vault.key (or test override).
func vaultKeyPath() string {
	dir, err := veilConfigDir()
	if err != nil {
		return ".veil-vault.key"
	}
	return filepath.Join(dir, "vault.key")
}

// identityKeyPath returns the path to ~/.veil/identity.key (or test override).
func identityKeyPath() string {
	dir, err := veilConfigDir()
	if err != nil {
		return ".veil-identity.key"
	}
	return filepath.Join(dir, "identity.key")
}

// hasLegacyPreEnvelopeFiles reports whether standalone identity.key or contacts.json exist without vault.key.
func hasLegacyPreEnvelopeFiles() bool {
	if _, err := os.Stat(vaultKeyPath()); err == nil {
		return false
	}
	if _, err := os.Stat(identityKeyPath()); err == nil {
		return true
	}
	if _, err := os.Stat(contactsFilePath()); err == nil {
		return true
	}
	return false
}

// sealWithKey encrypts plaintext with XChaCha20-Poly1305 and a fresh random 24-byte nonce.
// Output format: [24B nonce] | [ciphertext + 16B Poly1305 tag].
func sealWithKey(key, plaintext []byte) ([]byte, error) {
	if len(key) != vaultKeySize {
		return nil, fmt.Errorf("invalid key size: got %d, want %d", len(key), vaultKeySize)
	}
	nonce := make([]byte, nonceSize)
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, fmt.Errorf("failed to generate nonce: %w", err)
	}
	aead, err := chacha20poly1305.NewX(key)
	if err != nil {
		return nil, fmt.Errorf("failed to initialize XChaCha20-Poly1305: %w", err)
	}
	ct := aead.Seal(nil, nonce, plaintext, nil)
	out := make([]byte, nonceSize+len(ct))
	copy(out[:nonceSize], nonce)
	copy(out[nonceSize:], ct)
	return out, nil
}

// openWithKey authenticates and decrypts a [24B nonce][ciphertext + 16B tag] blob.
func openWithKey(key, blob []byte) ([]byte, error) {
	if len(key) != vaultKeySize {
		return nil, fmt.Errorf("invalid key size: got %d, want %d", len(key), vaultKeySize)
	}
	if len(blob) < nonceSize+chacha20poly1305.Overhead {
		return nil, errors.New("invalid or corrupted encrypted file size")
	}
	aead, err := chacha20poly1305.NewX(key)
	if err != nil {
		return nil, fmt.Errorf("failed to initialize XChaCha20-Poly1305: %w", err)
	}
	pt, err := aead.Open(nil, blob[:nonceSize], blob[nonceSize:], nil)
	if err != nil {
		return nil, errors.New("decryption failed: wrong key or corrupted/tampered file")
	}
	return pt, nil
}

// deriveSubkey derives a domain-separated 32-byte subkey from rootKey using HKDF-SHA256.
func deriveSubkey(rootKey []byte, info string) ([]byte, error) {
	if len(rootKey) != vaultKeySize {
		return nil, fmt.Errorf("invalid root key size: got %d, want %d", len(rootKey), vaultKeySize)
	}
	return hkdf.Key(sha256.New, rootKey, nil, info, vaultKeySize)
}

// wrapRootKey protects rootKey with a master passphrase via Argon2id + XChaCha20-Poly1305.
// Output format: [16B salt] | [24B nonce] | [32B ct + 16B Poly1305 tag] (88 bytes).
func wrapRootKey(rootKey, passphrase []byte) ([]byte, error) {
	if len(rootKey) != vaultKeySize {
		return nil, fmt.Errorf("invalid root key size: got %d, want %d", len(rootKey), vaultKeySize)
	}
	salt := make([]byte, saltSize)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return nil, fmt.Errorf("failed to generate salt: %w", err)
	}
	kek := deriveKeyBytes(passphrase, salt)
	defer wipeBytes(kek)

	sealed, err := sealWithKey(kek, rootKey)
	if err != nil {
		return nil, err
	}
	out := make([]byte, saltSize+len(sealed))
	copy(out[:saltSize], salt)
	copy(out[saltSize:], sealed)
	return out, nil
}

// unwrapRootKey recovers the 32-byte rootKey from vault.key using the master passphrase.
func unwrapRootKey(blob, passphrase []byte) ([]byte, error) {
	if len(blob) != vaultFileSize {
		return nil, errors.New("invalid or corrupted vault.key size")
	}
	salt := blob[:saltSize]
	kek := deriveKeyBytes(passphrase, salt)
	defer wipeBytes(kek)

	rootKey, err := openWithKey(kek, blob[saltSize:])
	if err != nil {
		return nil, errors.New("incorrect passphrase or corrupted vault.key")
	}
	if len(rootKey) != vaultKeySize {
		wipeBytes(rootKey)
		return nil, errors.New("decrypted root key size is invalid")
	}
	return rootKey, nil
}

// createVault generates a fresh random 32-byte rootKey, wraps it into ~/.veil/vault.key (0600),
// wipes passphrase from RAM, and returns the unlocked rootKey.
func createVault(passphrase []byte) ([]byte, error) {
	defer wipeBytes(passphrase)
	if hasLegacyPreEnvelopeFiles() {
		return nil, ErrLegacyVaultDetected
	}
	rootKey := make([]byte, vaultKeySize)
	if _, err := io.ReadFull(rand.Reader, rootKey); err != nil {
		return nil, fmt.Errorf("failed to generate root key: %w", err)
	}
	wrapped, err := wrapRootKey(rootKey, passphrase)
	if err != nil {
		wipeBytes(rootKey)
		return nil, err
	}
	if err := atomicWriteFile(vaultKeyPath(), wrapped, 0600); err != nil {
		wipeBytes(rootKey)
		return nil, err
	}
	return rootKey, nil
}

// unlockVault decrypts ~/.veil/vault.key using passphrase, wipes passphrase from RAM,
// and returns the unlocked 32-byte rootKey.
func unlockVault(passphrase []byte) ([]byte, error) {
	defer wipeBytes(passphrase)
	blob, err := os.ReadFile(vaultKeyPath())
	if err != nil {
		return nil, fmt.Errorf("failed to read vault.key: %w", err)
	}
	return unwrapRootKey(blob, passphrase)
}

// rewrapVault verifies currentPass against vault.key and atomically re-wraps the same rootKey
// under newPass with a fresh salt and nonce. Both passphrase slices are wiped.
// identity.key and contacts.json remain completely untouched on disk.
func rewrapVault(currentPass, newPass []byte) ([]byte, error) {
	defer wipeBytes(newPass)
	rootKey, err := unlockVault(currentPass) // wipes currentPass
	if err != nil {
		return nil, err
	}
	wrapped, err := wrapRootKey(rootKey, newPass)
	if err != nil {
		wipeBytes(rootKey)
		return nil, err
	}
	if err := atomicWriteFile(vaultKeyPath(), wrapped, 0600); err != nil {
		wipeBytes(rootKey)
		return nil, err
	}
	return rootKey, nil
}

// saveEncryptedIdentity encrypts priv under HKDF(rootKey, "VEIL-IDENTITY-v1") and writes identity.key atomically.
func saveEncryptedIdentity(rootKey []byte, priv ed25519.PrivateKey) error {
	if len(priv) != ed25519.PrivateKeySize {
		return fmt.Errorf("invalid Ed25519 private key size: %d", len(priv))
	}
	idKey, err := deriveSubkey(rootKey, hkdfInfoIdentity)
	if err != nil {
		return err
	}
	defer wipeBytes(idKey)

	sealed, err := sealWithKey(idKey, priv)
	if err != nil {
		return err
	}
	return atomicWriteFile(identityKeyPath(), sealed, 0600)
}

// loadOrCreateEncryptedIdentity loads ~/.veil/identity.key using HKDF(rootKey, "VEIL-IDENTITY-v1").
// If identity.key is missing (e.g., first run or user deleted it to rotate .onion), a new keypair
// is generated and saved without affecting encrypted contacts.json.
func loadOrCreateEncryptedIdentity(rootKey []byte) (ed25519.PrivateKey, bool, error) {
	idKey, err := deriveSubkey(rootKey, hkdfInfoIdentity)
	if err != nil {
		return nil, false, err
	}
	defer wipeBytes(idKey)

	blob, err := os.ReadFile(identityKeyPath())
	if os.IsNotExist(err) {
		_, priv, genErr := ed25519.GenerateKey(rand.Reader)
		if genErr != nil {
			return nil, false, fmt.Errorf("failed to generate identity: %w", genErr)
		}
		if saveErr := saveEncryptedIdentity(rootKey, priv); saveErr != nil {
			wipeBytes(priv)
			return nil, false, saveErr
		}
		return priv, true, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("failed to read identity.key: %w", err)
	}
	if len(blob) != identityFileSize {
		return nil, false, errors.New("invalid or corrupted identity.key size")
	}
	privBytes, err := openWithKey(idKey, blob)
	if err != nil {
		return nil, false, fmt.Errorf("failed to decrypt identity.key: %w", err)
	}
	if len(privBytes) != ed25519.PrivateKeySize {
		wipeBytes(privBytes)
		return nil, false, errors.New("decrypted identity key size is invalid")
	}
	return ed25519.PrivateKey(privBytes), false, nil
}
