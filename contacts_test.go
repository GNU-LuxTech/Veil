package main

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func withTempVeilDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	prev := veilDirOverride
	veilDirOverride = dir
	t.Cleanup(func() { veilDirOverride = prev })
	return dir
}

func TestContactsEncryptedCRUDAndNoPlaintextOnDisk(t *testing.T) {
	dir := withTempVeilDir(t)
	rootKey := bytes.Repeat([]byte{0x77}, vaultKeySize)

	if err := AddContact(rootKey, "Alice", "abc123onion.onion", "cHViS2V5", true); err != nil {
		t.Fatalf("AddContact Alice failed: %v", err)
	}
	if err := AddContact(rootKey, "Bob", "def456onion", "", false); err != nil {
		t.Fatalf("AddContact Bob failed: %v", err)
	}

	// Verify encrypted contacts.json contains zero plaintext identifiers.
	raw, err := os.ReadFile(contactsFilePath())
	if err != nil {
		t.Fatalf("ReadFile encrypted contacts.json failed: %v", err)
	}
	for _, secret := range []string{"Alice", "abc123onion", "cHViS2V5", "Bob", "def456onion"} {
		if bytes.Contains(raw, []byte(secret)) {
			t.Fatalf("encrypted contacts.json leaked plaintext %q", secret)
		}
	}

	contacts, err := LoadContacts(rootKey)
	if err != nil {
		t.Fatalf("LoadContacts failed: %v", err)
	}
	if len(contacts) != 2 {
		t.Fatalf("got %d contacts, want 2", len(contacts))
	}
	alice := LookupContact(contacts, "ABC123ONION.onion")
	if alice == nil || alice.Name != "Alice" || alice.Address != "abc123onion" || alice.PubKey != "cHViS2V5" || !alice.Verified {
		t.Fatalf("unexpected Alice lookup result: %+v", alice)
	}

	if err := RemoveContact(rootKey, "ALICE"); err != nil {
		t.Fatalf("RemoveContact failed: %v", err)
	}
	if err := RemoveContact(rootKey, "nonexistent"); err == nil {
		t.Fatalf("expected error removing nonexistent contact")
	}

	after, err := LoadContacts(rootKey)
	if err != nil {
		t.Fatalf("LoadContacts after remove failed: %v", err)
	}
	if len(after) != 1 || LookupContact(after, "abc123onion") != nil {
		t.Fatalf("Alice was not removed properly: %+v", after)
	}

	// Wrong rootKey must fail decryption.
	wrongKey := bytes.Repeat([]byte{0x88}, vaultKeySize)
	if _, err := LoadContacts(wrongKey); err == nil {
		t.Fatalf("expected error decrypting contacts.json with wrong rootKey")
	}

	// Tampered ciphertext must fail decryption.
	tampered := append([]byte(nil), raw...)
	tampered[len(tampered)-1] ^= 0x01
	if err := os.WriteFile(contactsFilePath(), tampered, 0600); err != nil {
		t.Fatalf("WriteFile tampered contacts.json failed: %v", err)
	}
	if _, err := LoadContacts(rootKey); err == nil {
		t.Fatalf("expected error decrypting tampered contacts.json")
	}

	// Ensure atomicWriteFile left zero temp files behind.
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir failed: %v", err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".veil-tmp-") {
			t.Fatalf("leftover temp file found: %s", e.Name())
		}
	}
}

func TestContactsBurnerModeZeroDiskWrites(t *testing.T) {
	dir := withTempVeilDir(t)

	contacts, err := LoadContacts(nil)
	if err != nil || len(contacts) != 0 {
		t.Fatalf("expected empty map in burner mode, got %+v (err=%v)", contacts, err)
	}
	if err := AddContact(nil, "Ghost", "ghost.onion", "pk", true); err != nil {
		t.Fatalf("AddContact burner mode failed: %v", err)
	}
	if err := RemoveContact(nil, "Ghost"); err != nil {
		t.Fatalf("RemoveContact burner mode failed: %v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir failed: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("burner mode wrote files to disk: %v", entries)
	}
}
