// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

package vault

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func withTempDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Cleanup(SetDirOverrideForTest(dir))
	return dir
}

func TestVaultCreateUnlockAndWrongPassphrase(t *testing.T) {
	withTempDir(t)

	pass := []byte("my-strong-passphrase")
	rootKey, err := Create(pass)
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	if len(rootKey) != KeySize {
		t.Fatalf("rootKey len = %d, want %d", len(rootKey), KeySize)
	}
	for _, b := range pass {
		if b != 0 {
			t.Fatalf("expected Create to wipe passphrase slice")
		}
	}

	blob, err := os.ReadFile(VaultKeyPath())
	if err != nil {
		t.Fatalf("ReadFile vault.key failed: %v", err)
	}
	if len(blob) != FileSize {
		t.Fatalf("vault.key size = %d, want %d", len(blob), FileSize)
	}

	got, err := Unlock([]byte("my-strong-passphrase"))
	if err != nil {
		t.Fatalf("Unlock failed: %v", err)
	}
	if !bytes.Equal(got, rootKey) {
		t.Fatalf("unlocked rootKey mismatch")
	}

	if _, err := Unlock([]byte("wrong-passphrase")); err == nil {
		t.Fatalf("expected error for wrong passphrase")
	}

	// Tamper with a byte in vault.key
	tampered := append([]byte(nil), blob...)
	tampered[len(tampered)-1] ^= 0x01
	if err := os.WriteFile(VaultKeyPath(), tampered, 0600); err != nil {
		t.Fatalf("WriteFile tampered vault.key failed: %v", err)
	}
	if _, err := Unlock([]byte("my-strong-passphrase")); err == nil {
		t.Fatalf("expected error for tampered vault.key")
	}
}

func TestVaultRewrapPreservesIdentityAndContacts(t *testing.T) {
	withTempDir(t)

	rootKey, err := Create([]byte("old-pass"))
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	priv, created, err := LoadOrCreateEncryptedIdentity(rootKey)
	if err != nil || !created {
		t.Fatalf("LoadOrCreateEncryptedIdentity failed: created=%v err=%v", created, err)
	}
	if err := AddContact(rootKey, "Alice", "alice123.onion", "pk1", true); err != nil {
		t.Fatalf("AddContact failed: %v", err)
	}

	idBytesBefore, err := os.ReadFile(IdentityKeyPath())
	if err != nil {
		t.Fatalf("read identity.key failed: %v", err)
	}
	if len(idBytesBefore) != IdentityFileSize {
		t.Fatalf("identity.key size = %d, want %d", len(idBytesBefore), IdentityFileSize)
	}
	contactsBytesBefore, err := os.ReadFile(ContactsFilePath())
	if err != nil {
		t.Fatalf("read contacts.json failed: %v", err)
	}

	rewrappedKey, err := Rewrap([]byte("old-pass"), []byte("new-pass"))
	if err != nil {
		t.Fatalf("Rewrap failed: %v", err)
	}
	if !bytes.Equal(rewrappedKey, rootKey) {
		t.Fatalf("Rewrap changed rootKey")
	}

	// Old passphrase fails, new passphrase works.
	if _, err := Unlock([]byte("old-pass")); err == nil {
		t.Fatalf("old passphrase should no longer unlock vault.key")
	}
	newUnlocked, err := Unlock([]byte("new-pass"))
	if err != nil {
		t.Fatalf("new passphrase failed to unlock vault.key: %v", err)
	}

	// Identity and contacts files on disk were untouched and still decrypt cleanly.
	idBytesAfter, _ := os.ReadFile(IdentityKeyPath())
	contactsBytesAfter, _ := os.ReadFile(ContactsFilePath())
	if !bytes.Equal(idBytesBefore, idBytesAfter) {
		t.Fatalf("identity.key should not be rewritten during passphrase change")
	}
	if !bytes.Equal(contactsBytesBefore, contactsBytesAfter) {
		t.Fatalf("contacts.json should not be rewritten during passphrase change")
	}

	gotPriv, createdAgain, err := LoadOrCreateEncryptedIdentity(newUnlocked)
	if err != nil || createdAgain || !bytes.Equal(gotPriv, priv) {
		t.Fatalf("failed recovering identity after rewrap: created=%v err=%v", createdAgain, err)
	}
	contacts, err := LoadContacts(newUnlocked)
	if err != nil {
		t.Fatalf("LoadContacts after rewrap failed: %v", err)
	}
	if c := LookupContact(contacts, "alice123"); c == nil || !c.Verified {
		t.Fatalf("Alice missing or unverified after rewrap: %+v", c)
	}
}

func TestIdentityRotationWithoutLosingContacts(t *testing.T) {
	withTempDir(t)

	rootKey, err := Create([]byte("rotate-pass"))
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	oldPriv, _, err := LoadOrCreateEncryptedIdentity(rootKey)
	if err != nil {
		t.Fatalf("initial identity failed: %v", err)
	}
	if err := AddContact(rootKey, "Marco", "marco999.onion", "pkM", true); err != nil {
		t.Fatalf("AddContact failed: %v", err)
	}

	// Delete only identity.key to rotate .onion identity.
	if err := os.Remove(IdentityKeyPath()); err != nil {
		t.Fatalf("remove identity.key failed: %v", err)
	}

	newPriv, rotated, err := LoadOrCreateEncryptedIdentity(rootKey)
	if err != nil || !rotated {
		t.Fatalf("expected new rotated identity, got rotated=%v err=%v", rotated, err)
	}
	if bytes.Equal(oldPriv, newPriv) {
		t.Fatalf("expected distinct Ed25519 identity after deleting identity.key")
	}

	contacts, err := LoadContacts(rootKey)
	if err != nil {
		t.Fatalf("LoadContacts failed after identity rotation: %v", err)
	}
	if c := LookupContact(contacts, "marco999"); c == nil || c.Name != "Marco" || !c.Verified {
		t.Fatalf("contacts should survive identity.key rotation: %+v", c)
	}
}

func TestLegacyVaultGuard(t *testing.T) {
	withTempDir(t)

	if err := os.WriteFile(IdentityKeyPath(), []byte("legacy-standalone-key"), 0600); err != nil {
		t.Fatalf("WriteFile legacy identity failed: %v", err)
	}
	if !HasLegacyPreEnvelopeFiles() {
		t.Fatalf("expected HasLegacyPreEnvelopeFiles to return true")
	}
	if _, err := Create([]byte("pass")); !errors.Is(err, ErrLegacyVaultDetected) {
		t.Fatalf("expected ErrLegacyVaultDetected, got %v", err)
	}
}

func TestIsVeilManagedTorPathScope(t *testing.T) {
	veilDir := filepath.Join(t.TempDir(), ".veil")
	if !isVeilManagedTorPath(filepath.Join(veilDir, "tor-connect", "tor.exe"), veilDir) {
		t.Fatalf("expected tor-connect/tor.exe inside veilDir to match")
	}
	if !isVeilManagedTorPath(filepath.Join(veilDir, "tor-listen", "tor"), veilDir) {
		t.Fatalf("expected tor-listen/tor inside veilDir to match")
	}
	for _, outside := range []string{
		filepath.Join(filepath.Dir(veilDir), "Tor Browser", "tor.exe"),
		filepath.Join(veilDir, "veil.exe"),
		filepath.Join(veilDir, "..", "tor.exe"),
		"",
	} {
		if isVeilManagedTorPath(outside, veilDir) {
			t.Fatalf("expected %q to be excluded from Veil-managed Tor termination", outside)
		}
	}
}
