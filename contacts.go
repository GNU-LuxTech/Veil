package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Contact holds details about a saved contact, including verification status and pinned identity public key.
type Contact struct {
	Name     string `json:"name"`
	Address  string `json:"address"`
	PubKey   string `json:"pubkey,omitempty"` // base64 encoded Ed25519 public key
	Verified bool   `json:"verified"`
}

// veilDirOverride lets unit tests redirect ~/.veil/ storage into a temp directory.
var veilDirOverride string

// veilConfigDir returns the active Veil configuration directory (~/.veil or test override).
func veilConfigDir() (string, error) {
	if veilDirOverride != "" {
		return veilDirOverride, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".veil"), nil
}

// atomicWriteFile writes data to path via a temp file in the same directory,
// syncing and enforcing permissions before renaming into place.
func atomicWriteFile(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fmt.Errorf("failed to create directory: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".veil-tmp-*")
	if err != nil {
		return fmt.Errorf("failed to create temp file: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := func() { _ = os.Remove(tmpPath) }

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		cleanup()
		return fmt.Errorf("failed to write temp file: %w", err)
	}
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		cleanup()
		return fmt.Errorf("failed to set permissions on temp file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		cleanup()
		return fmt.Errorf("failed to sync temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return fmt.Errorf("failed to close temp file: %w", err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		cleanup()
		return fmt.Errorf("failed to replace %s atomically: %w", path, err)
	}
	return nil
}

// contactsFilePath returns the path to the encrypted contacts file (~/.veil/contacts.json).
func contactsFilePath() string {
	dir, err := veilConfigDir()
	if err != nil {
		return ".veil-contacts.json"
	}
	return filepath.Join(dir, "contacts.json")
}

// LoadContacts reads and decrypts contacts.json using HKDF(rootKey, "VEIL-CONTACTS-v1").
// When rootKey is empty (--burner-mode), it returns an empty map without touching disk.
func LoadContacts(rootKey []byte) (map[string]Contact, error) {
	if len(rootKey) == 0 {
		return map[string]Contact{}, nil
	}
	blob, err := os.ReadFile(contactsFilePath())
	if os.IsNotExist(err) {
		return map[string]Contact{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to read contacts: %w", err)
	}

	cKey, err := deriveSubkey(rootKey, hkdfInfoContacts)
	if err != nil {
		return nil, err
	}
	defer wipeBytes(cKey)

	plaintext, err := openWithKey(cKey, blob)
	if err != nil {
		return nil, fmt.Errorf("failed to decrypt contacts.json: %w", err)
	}
	defer wipeBytes(plaintext)

	var contacts map[string]Contact
	if err := json.Unmarshal(plaintext, &contacts); err != nil {
		return nil, fmt.Errorf("failed to parse decrypted contacts: %w", err)
	}
	if contacts == nil {
		contacts = map[string]Contact{}
	}
	return contacts, nil
}

// SaveContacts encrypts the contacts map with HKDF(rootKey, "VEIL-CONTACTS-v1") and writes it atomically (0600).
// When rootKey is empty (--burner-mode), nothing is written to disk.
func SaveContacts(rootKey []byte, contacts map[string]Contact) error {
	if len(rootKey) == 0 {
		return nil
	}
	data, err := json.MarshalIndent(contacts, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to serialize contacts: %w", err)
	}
	defer wipeBytes(data)

	cKey, err := deriveSubkey(rootKey, hkdfInfoContacts)
	if err != nil {
		return err
	}
	defer wipeBytes(cKey)

	sealed, err := sealWithKey(cKey, data)
	if err != nil {
		return err
	}
	return atomicWriteFile(contactsFilePath(), sealed, 0600)
}

// AddContact saves a contact into the encrypted contacts.json.
// When rootKey is empty (--burner-mode), it is a no-op on disk.
func AddContact(rootKey []byte, name, address string, pubKeyB64 string, verified bool) error {
	if len(rootKey) == 0 {
		return nil
	}
	contacts, err := LoadContacts(rootKey)
	if err != nil {
		return err
	}
	key := strings.ToLower(strings.TrimSpace(name))
	contacts[key] = Contact{
		Name:     strings.TrimSpace(name),
		Address:  strings.TrimSuffix(strings.TrimSpace(address), ".onion"),
		PubKey:   pubKeyB64,
		Verified: verified,
	}
	return SaveContacts(rootKey, contacts)
}

// RemoveContact deletes a contact by nickname from the encrypted contacts.json.
// When rootKey is empty (--burner-mode), it is a no-op on disk.
func RemoveContact(rootKey []byte, name string) error {
	if len(rootKey) == 0 {
		return nil
	}
	contacts, err := LoadContacts(rootKey)
	if err != nil {
		return err
	}
	key := strings.ToLower(strings.TrimSpace(name))
	if _, exists := contacts[key]; !exists {
		return fmt.Errorf("contact %q not found", key)
	}
	delete(contacts, key)
	return SaveContacts(rootKey, contacts)
}

// LookupContact returns the contact for a given onion address, or nil if not found.
func LookupContact(contacts map[string]Contact, address string) *Contact {
	address = strings.TrimSuffix(address, ".onion")
	for _, c := range contacts {
		if strings.EqualFold(c.Address, address) {
			return &c
		}
	}
	return nil
}
