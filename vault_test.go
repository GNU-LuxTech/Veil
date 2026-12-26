package main

import (
	"bytes"
	"errors"
	"os"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestVaultCreateUnlockAndWrongPassphrase(t *testing.T) {
	withTempVeilDir(t)

	pass := []byte("my-strong-passphrase")
	rootKey, err := createVault(pass)
	if err != nil {
		t.Fatalf("createVault failed: %v", err)
	}
	if len(rootKey) != vaultKeySize {
		t.Fatalf("rootKey len = %d, want %d", len(rootKey), vaultKeySize)
	}
	for _, b := range pass {
		if b != 0 {
			t.Fatalf("expected createVault to wipe passphrase slice")
		}
	}

	blob, err := os.ReadFile(vaultKeyPath())
	if err != nil {
		t.Fatalf("ReadFile vault.key failed: %v", err)
	}
	if len(blob) != vaultFileSize {
		t.Fatalf("vault.key size = %d, want %d", len(blob), vaultFileSize)
	}

	got, err := unlockVault([]byte("my-strong-passphrase"))
	if err != nil {
		t.Fatalf("unlockVault failed: %v", err)
	}
	if !bytes.Equal(got, rootKey) {
		t.Fatalf("unlocked rootKey mismatch")
	}

	if _, err := unlockVault([]byte("wrong-passphrase")); err == nil {
		t.Fatalf("expected error for wrong passphrase")
	}

	// Tamper with a byte in vault.key
	tampered := append([]byte(nil), blob...)
	tampered[len(tampered)-1] ^= 0x01
	if err := os.WriteFile(vaultKeyPath(), tampered, 0600); err != nil {
		t.Fatalf("WriteFile tampered vault.key failed: %v", err)
	}
	if _, err := unlockVault([]byte("my-strong-passphrase")); err == nil {
		t.Fatalf("expected error for tampered vault.key")
	}
}

func TestVaultRewrapPreservesIdentityAndContacts(t *testing.T) {
	withTempVeilDir(t)

	rootKey, err := createVault([]byte("old-pass"))
	if err != nil {
		t.Fatalf("createVault failed: %v", err)
	}
	priv, created, err := loadOrCreateEncryptedIdentity(rootKey)
	if err != nil || !created {
		t.Fatalf("loadOrCreateEncryptedIdentity failed: created=%v err=%v", created, err)
	}
	if err := AddContact(rootKey, "Alice", "alice123.onion", "pk1", true); err != nil {
		t.Fatalf("AddContact failed: %v", err)
	}

	idBytesBefore, err := os.ReadFile(identityKeyPath())
	if err != nil {
		t.Fatalf("read identity.key failed: %v", err)
	}
	if len(idBytesBefore) != identityFileSize {
		t.Fatalf("identity.key size = %d, want %d", len(idBytesBefore), identityFileSize)
	}
	contactsBytesBefore, err := os.ReadFile(contactsFilePath())
	if err != nil {
		t.Fatalf("read contacts.json failed: %v", err)
	}

	rewrappedKey, err := rewrapVault([]byte("old-pass"), []byte("new-pass"))
	if err != nil {
		t.Fatalf("rewrapVault failed: %v", err)
	}
	if !bytes.Equal(rewrappedKey, rootKey) {
		t.Fatalf("rewrapVault changed rootKey")
	}

	// Old passphrase fails, new passphrase works.
	if _, err := unlockVault([]byte("old-pass")); err == nil {
		t.Fatalf("old passphrase should no longer unlock vault.key")
	}
	newUnlocked, err := unlockVault([]byte("new-pass"))
	if err != nil {
		t.Fatalf("new passphrase failed to unlock vault.key: %v", err)
	}

	// Identity and contacts files on disk were untouched and still decrypt cleanly.
	idBytesAfter, _ := os.ReadFile(identityKeyPath())
	contactsBytesAfter, _ := os.ReadFile(contactsFilePath())
	if !bytes.Equal(idBytesBefore, idBytesAfter) {
		t.Fatalf("identity.key should not be rewritten during passphrase change")
	}
	if !bytes.Equal(contactsBytesBefore, contactsBytesAfter) {
		t.Fatalf("contacts.json should not be rewritten during passphrase change")
	}

	gotPriv, createdAgain, err := loadOrCreateEncryptedIdentity(newUnlocked)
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
	withTempVeilDir(t)

	rootKey, err := createVault([]byte("rotate-pass"))
	if err != nil {
		t.Fatalf("createVault failed: %v", err)
	}
	oldPriv, _, err := loadOrCreateEncryptedIdentity(rootKey)
	if err != nil {
		t.Fatalf("initial identity failed: %v", err)
	}
	if err := AddContact(rootKey, "Marco", "marco999.onion", "pkM", true); err != nil {
		t.Fatalf("AddContact failed: %v", err)
	}

	// Delete only identity.key to rotate .onion identity.
	if err := os.Remove(identityKeyPath()); err != nil {
		t.Fatalf("remove identity.key failed: %v", err)
	}

	newPriv, rotated, err := loadOrCreateEncryptedIdentity(rootKey)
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
	withTempVeilDir(t)

	if err := os.WriteFile(identityKeyPath(), []byte("legacy-standalone-key"), 0600); err != nil {
		t.Fatalf("WriteFile legacy identity failed: %v", err)
	}
	if !hasLegacyPreEnvelopeFiles() {
		t.Fatalf("expected hasLegacyPreEnvelopeFiles to return true")
	}
	if _, err := createVault([]byte("pass")); !errors.Is(err, ErrLegacyVaultDetected) {
		t.Fatalf("expected ErrLegacyVaultDetected, got %v", err)
	}
}

func TestChangePassphraseStateFlow(t *testing.T) {
	withTempVeilDir(t)

	rk, err := createVault([]byte("alpha-pass"))
	if err != nil {
		t.Fatalf("createVault failed: %v", err)
	}

	m := initialModel(map[string]Contact{}, false)
	m.rootKey = rk
	m.state = StateChangePassphrase
	m.changePassFromMenu = true
	m.changePassStep = 0

	submit := func(model tea.Model, text string) uiModel {
		um := model.(uiModel)
		um.passphraseInput.SetValue(text)
		next, _ := um.Update(tea.KeyMsg{Type: tea.KeyEnter})
		return next.(uiModel)
	}

	// Wrong current passphrase stays at step 0 with error.
	m = submit(m, "wrong-cur")
	if m.changePassStep != 0 || m.passphraseErr == "" {
		t.Fatalf("expected step 0 error on wrong current pass, got step=%d err=%q", m.changePassStep, m.passphraseErr)
	}

	// Valid current passphrase advances to step 1.
	m = submit(m, "alpha-pass")
	if m.changePassStep != 1 {
		t.Fatalf("expected step 1, got %d", m.changePassStep)
	}

	// Mismatched confirm resets to step 1.
	m = submit(m, "beta-pass")
	m = submit(m, "gamma-pass")
	if m.changePassStep != 1 || m.passphraseErr == "" {
		t.Fatalf("expected step 1 mismatch error, got step=%d err=%q", m.changePassStep, m.passphraseErr)
	}

	// Matching new passphrase re-wraps vault.key and returns to StateMainMenu.
	m = submit(m, "beta-pass")
	m = submit(m, "beta-pass")
	if m.state != StateMainMenu || m.passphraseErr != "" {
		t.Fatalf("expected StateMainMenu after rewrap, got state=%v err=%q", m.state, m.passphraseErr)
	}

	if _, err := unlockVault([]byte("alpha-pass")); err == nil {
		t.Fatalf("old passphrase still unlocked vault.key")
	}
	if _, err := unlockVault([]byte("beta-pass")); err != nil {
		t.Fatalf("new passphrase failed to unlock vault.key: %v", err)
	}
}
