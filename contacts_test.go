package main

import (
	"os"
	"path/filepath"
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

func TestContactsSaveLoadAddRemoveLookup(t *testing.T) {
	dir := withTempVeilDir(t)

	if err := AddContact("Alice", "abc123.onion", "cHViS2V5", true); err != nil {
		t.Fatalf("AddContact failed: %v", err)
	}
	if err := AddContact("Bob", "def456", "", false); err != nil {
		t.Fatalf("AddContact Bob failed: %v", err)
	}

	contacts, err := LoadContacts()
	if err != nil {
		t.Fatalf("LoadContacts failed: %v", err)
	}
	if len(contacts) != 2 {
		t.Fatalf("got %d contacts, want 2", len(contacts))
	}

	alice := LookupContact(contacts, "ABC123.onion")
	if alice == nil || alice.Name != "Alice" || alice.Address != "abc123" || alice.PubKey != "cHViS2V5" || !alice.Verified {
		t.Fatalf("unexpected Alice lookup result: %+v", alice)
	}

	if err := RemoveContact("ALICE"); err != nil {
		t.Fatalf("RemoveContact failed: %v", err)
	}
	if err := RemoveContact("nonexistent"); err == nil {
		t.Fatalf("expected error removing nonexistent contact")
	}

	after, err := LoadContacts()
	if err != nil {
		t.Fatalf("LoadContacts after remove failed: %v", err)
	}
	if len(after) != 1 || LookupContact(after, "abc123") != nil {
		t.Fatalf("Alice was not removed properly: %+v", after)
	}

	// Ensure atomicWriteFile cleaned up temporary files.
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

func TestLoadContactsLegacyMapMigration(t *testing.T) {
	dir := withTempVeilDir(t)
	legacy := []byte(`{"alice":"legacyonion123"}`)
	if err := os.WriteFile(filepath.Join(dir, "contacts.json"), legacy, 0600); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}

	contacts, err := LoadContacts()
	if err != nil {
		t.Fatalf("LoadContacts legacy failed: %v", err)
	}
	c := LookupContact(contacts, "legacyonion123")
	if c == nil || c.Name != "alice" || c.Verified || c.PubKey != "" {
		t.Fatalf("unexpected migrated contact: %+v", c)
	}
}
