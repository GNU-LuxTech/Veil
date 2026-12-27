// Veil is the official P2P messaging application.
// Official source: https://github.com/GNU-LuxTech/Veil

/*
Veil is an E2EE P2P messaging application built for privacy-conscious users who value security and simplicity.

Copyright (c) 2026 GNU-LuxTech. All rights reserved.

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU General Public License as published by
the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU General Public License for more details.

You should have received a copy of the GNU General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

*/

package main

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/ed25519"
	"crypto/rand"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/cretz/bine/tor"
	"github.com/cretz/bine/torutil"
	torutil_ed25519 "github.com/cretz/bine/torutil/ed25519"
)

//go:embed tor.exe
var torBinary []byte

// -------------------------------------------------------------------------------------
// STYLES
// -------------------------------------------------------------------------------------

var (
	titleStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("#FFFDF5")).Background(lipgloss.Color("#6124DF")).Padding(0, 1).Bold(true)
	peerMsgStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("205")).Bold(true)
	myMsgStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("86")).Bold(true)
	infoStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("241")).Italic(true)
	errorStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("196")).Bold(true)
	promptStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("220")).Bold(true)
	cmdStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("75")).Italic(true)
	focusedStyle        = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("205"))
	dimStyle            = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("241"))
	focusedBoxStyle     = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("#6124DF"))
	chatBoxStyle        = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("#4A3A7A"))
	alertBoxStyle       = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("196"))
	dividerStyle        = lipgloss.NewStyle().Foreground(lipgloss.Color("238"))
	verboseStyle        = lipgloss.NewStyle().Foreground(lipgloss.Color("51")).Faint(true)  // dim cyan for [DEBUG]
	verboseInfoStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("255"))              // white for [INFO]
	verboseCircuitStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("220"))              // yellow for [CIRCUIT]
	verboseWarnStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("196")).Bold(true)   // bold red for [WARN]
	drawerTitleStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("51")).Bold(true)
)

// -------------------------------------------------------------------------------------
// APP STATES
// -------------------------------------------------------------------------------------

type appState int

const (
	StateSplash appState = iota
	StateMainMenu
	StateInputAddress
	StateLoading
	StatePrompt
	StateChat
	StateFatalError
	StateCreatePassphrase
	StateEnterPassphrase
	StateChangePassphrase
	StateKeyMismatchWarning
)

// chatFocus tracks which framed container in StateChat currently owns keyboard input/scrolling.
type chatFocus int

const (
	FocusInput chatFocus = iota
	FocusChat
	FocusDiagnostics
)

// -------------------------------------------------------------------------------------
// LIST ITEM TYPES
// -------------------------------------------------------------------------------------

// List Item
type menuItem string

func (i menuItem) Title() string       { return string(i) }
func (i menuItem) Description() string { return "" }
func (i menuItem) FilterValue() string { return string(i) }

// contactItem is used for the contacts list in the join screen.
type contactItem struct {
	name     string
	address  string
	verified bool
}

func (i contactItem) Title() string {
	if i.verified {
		return "✓ " + i.name
	}
	return i.name
}

func (i contactItem) Description() string {
	if i.verified {
		return i.address + ".onion  (verified)"
	}
	return i.address + ".onion  (unverified)"
}

func (i contactItem) FilterValue() string { return i.name }

type FileOfferPayload struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
}

type TransferState struct {
	FileName       string
	TotalSize      int64
	Transferred    int64
	StartTime      time.Time
	IsSending      bool
	OutputFile     *os.File
	ProgressMsgIdx int
}

type fileProgressMsg struct {
	transferred int64
	total       int64
	isSending   bool
	done        bool
	err         error
}

// -------------------------------------------------------------------------------------
// ASYNC MESSAGES
// -------------------------------------------------------------------------------------

type splashTickMsg struct{}
type torStartedMsg struct{ tor *tor.Tor }
type onionCreatedMsg struct{ onion *tor.OnionService }
type incomingConnectionMsg struct {
	conn           net.Conn
	sess           *sessionConn
	peerAddress    string
	sasCode        string
	hexFingerprint string
	peerPubB64     string
}
type connectedMsg struct {
	conn           net.Conn
	sess           *sessionConn
	peerAddress    string
	sasCode        string
	hexFingerprint string
	peerPubB64     string
}
type fatalErrorMsg struct {
	err     error
	context string
}
type chatMsg struct {
	content      string
	system       bool
	dropped      bool
	fileOffer    *FileOfferPayload
	fileResponse *bool
	fileChunk    []byte
}
type chatStream struct {
	ch <-chan chatMsg
}
type circuitSnapshotMsg struct {
	lines []string
}

// -------------------------------------------------------------------------------------
// CORE UI MODEL
// -------------------------------------------------------------------------------------

type uiModel struct {
	state appState

	// Cryptography & Network
	isServer             bool
	rootKey              []byte // 32B vault root key (RAM only; nil in --burner-mode)
	myIdentity           ed25519.PrivateKey
	t                    *tor.Tor
	onion                *tor.OnionService
	conn                 net.Conn
	sess                 *sessionConn
	peerAddress          string
	peerNick             string // nickname if peer is a saved contact
	peerPubB64           string // base64 Ed25519 pubkey from current session handshake
	peerVerified         bool   // whether current peer identity is verified against pinned pubkey
	keyMismatchDetected  bool   // true if peer pubkey differs from pinned contact key
	sasCode              string // 4-token NATO SAS (e.g. ALPHA - BRAVO - 7 - FOXTROT)
	hexFingerprint       string // 8-char hex fingerprint (e.g. 4A8F-9C12)
	showSASModal         bool   // true when interactive SAS modal overlay is active
	sasPromptSaveContact bool   // true when prompting for nickname after SAS confirmation
	sasNickInput         textinput.Model
	chatSub              chatStream

	// Contacts
	contacts          map[string]Contact // name → Contact
	joinFocusList     bool               // true = navigating contacts, false = typing address
	joinSavingContact bool
	joinNickInput     textinput.Model
	joinStatusMsg     string

	// Passphrase state
	passphraseInput    textinput.Model
	confirmMode        bool
	tempPassBuf        []byte
	passphraseErr      string
	changePassStep     int
	changePassCurBuf   []byte
	changePassNewBuf   []byte
	changePassFromMenu bool
	menuStatusMsg      string
	// Flags & Configuration
	burnerMode    bool
	autoAccept    bool
	quietMode     bool
	copyStatusMsg string
	nextState     appState // State to transition to after splash screen finishes

	// File transfer state
	pendingOffer    *FileOfferPayload
	sendingFilePath string
	activeTransfer  *TransferState
	progressSub     chan fileProgressMsg

	// UI Components
	list         list.Model
	contactsList list.Model
	spinner      spinner.Model
	textinput    textinput.Model
	viewport     viewport.Model
	textarea     textarea.Model
	loadingMsg   string
	fatalError   string
	messages     []string
	windowWidth  int
	windowHeight int

	// Diagnostics Drawer (-v / Ctrl+L) & 3-Box Focus
	showVerboseDrawer bool
	chatFocus         chatFocus
	chatAutoTail      bool
	verboseAutoTail   bool
	verboseViewport   viewport.Model
	verboseDummyTx    uint64
	verboseDummyRx    uint64
}

func initialModel(contacts map[string]Contact, burner bool) uiModel {
	// Main Menu
	items := []list.Item{menuItem("Host a Chat (Listen)"), menuItem("Join a Chat (Connect)")}
	if !burner {
		items = append(items, menuItem("Change Master Passphrase"))
	}
	l := list.New(items, list.NewDefaultDelegate(), 0, 0)
	l.Title = "Veil — Ephemeral Encrypted Chat"
	l.SetShowStatusBar(false)
	l.SetFilteringEnabled(false)

	// Contacts list (pre-initialized as empty so WindowSizeMsg never hits a zero-value model)
	cl := list.New([]list.Item{}, list.NewDefaultDelegate(), 0, 0)
	cl.Title = "Saved Contacts"
	cl.SetShowStatusBar(false)
	cl.SetFilteringEnabled(false)

	// Address Input
	ti := textinput.New()
	ti.Placeholder = "Paste .onion address here..."
	ti.Focus()
	ti.CharLimit = 156
	ti.Width = 60

	// Passphrase Input
	pi := textinput.New()
	pi.Placeholder = "Password"
	pi.Focus()
	pi.EchoMode = textinput.EchoPassword
	pi.EchoCharacter = '*'
	pi.Width = 40

	// Spinner
	s := spinner.New()
	s.Spinner = spinner.Dot
	s.Style = lipgloss.NewStyle().Foreground(lipgloss.Color("205"))

	// Chat UI (compact 1-row inner input box; Enter submits immediately)
	ta := textarea.New()
	ta.Placeholder = "Type a message... (/help for commands, Tab to switch boxes)"
	ta.Focus()
	ta.Prompt = "> "
	ta.CharLimit = 4096
	ta.SetHeight(1)
	ta.FocusedStyle.CursorLine = lipgloss.NewStyle()
	ta.ShowLineNumbers = false
	ta.KeyMap.InsertNewline.SetEnabled(false)

	vp := viewport.New(80, 20)
	vvp := viewport.New(76, 6)

	// Nickname Input (for saving contacts from Join screen)
	ni := textinput.New()
	ni.Placeholder = "Enter nickname..."
	ni.CharLimit = 32
	ni.Width = 40

	// Nickname Input (for SAS verification flow)
	sni := textinput.New()
	sni.Placeholder = "Enter contact nickname..."
	sni.CharLimit = 32
	sni.Width = 35

	return uiModel{
		state:           StateMainMenu,
		contacts:        contacts,
		passphraseInput: pi,
		list:            l,
		contactsList:    cl,
		spinner:         s,
		textinput:       ti,
		joinNickInput:   ni,
		sasNickInput:    sni,
		textarea:        ta,
		viewport:        vp,
		verboseViewport: vvp,
		chatFocus:       FocusInput,
		chatAutoTail:    true,
		verboseAutoTail: true,
		messages:        []string{},
		windowWidth:     80,
		windowHeight:    24,
	}
}

// buildContactsList creates a list.Model from the current contacts map for the join screen.
func buildContactsList(contacts map[string]Contact, w, h int) list.Model {
	names := make([]string, 0, len(contacts))
	for name := range contacts {
		names = append(names, name)
	}
	sort.Strings(names)

	items := make([]list.Item, 0, len(names))
	for _, name := range names {
		c := contacts[name]
		items = append(items, contactItem{name: c.Name, address: c.Address, verified: c.Verified})
	}

	cl := list.New(items, list.NewDefaultDelegate(), w, h)
	cl.Title = "Saved Contacts"
	cl.SetShowStatusBar(false)
	cl.SetFilteringEnabled(false)
	return cl
}

func (m uiModel) Init() tea.Cmd {
	if m.state == StateSplash {
		return tea.Tick(750*time.Millisecond, func(t time.Time) tea.Msg {
			return splashTickMsg{}
		})
	}
	if m.state == StateLoading {
		return tea.Batch(m.spinner.Tick, startTorCmd(m.isServer))
	}
	if m.state == StateCreatePassphrase || m.state == StateEnterPassphrase || m.state == StateChangePassphrase {
		return textinput.Blink
	}
	return nil
}

func (m uiModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	// Global keybinds & window resize
	switch msg := msg.(type) {
	case verboseUpdateMsg:
		m.syncVerboseViewport()
		return m, nil

	case splashTickMsg:
		if m.state == StateSplash {
			m.state = m.nextState
			m.recalcLayout()
			if m.state == StateLoading {
				m.syncVerboseViewport()
				return m, tea.Batch(m.spinner.Tick, startTorCmd(m.isServer))
			}
			if m.state == StateCreatePassphrase || m.state == StateEnterPassphrase || m.state == StateChangePassphrase {
				return m, textinput.Blink
			}
			return m, nil
		}

	case tea.KeyMsg:
		if msg.Type == tea.KeyF12 {
			executePanic(&m, false)
			return m, tea.Quit
		}
		if msg.Type == tea.KeyCtrlC {
			if m.sess != nil {
				m.sess.StopCoverTraffic()
			}
			wipeBytes(m.rootKey)
			wipeBytes(m.myIdentity)
			wipeBytes(m.tempPassBuf)
			wipeBytes(m.changePassCurBuf)
			wipeBytes(m.changePassNewBuf)
			vHub.Wipe()
			if m.t != nil {
				m.t.Close()
			}
			return m, tea.Quit
		}
		if msg.Type == tea.KeyCtrlL {
			cmd := m.toggleVerboseDrawerVisibility()
			return m, cmd
		}
	case tea.WindowSizeMsg:
		m.windowWidth = msg.Width
		m.windowHeight = msg.Height
		m.recalcLayout()
		m.refreshChatViewport()
		m.syncVerboseViewport()
	}

	// State-machine updates
	switch m.state {

	case StateCreatePassphrase:
		var cmd tea.Cmd
		m.passphraseInput, cmd = m.passphraseInput.Update(msg)
		switch msg := msg.(type) {
		case tea.KeyMsg:
			if msg.Type == tea.KeyEnter {
				val := m.passphraseInput.Value()
				m.passphraseInput.SetValue("")
				if val == "" {
					return m, nil
				}
				passBytes := []byte(val)
				if !m.confirmMode {
					wipeBytes(m.tempPassBuf)
					m.tempPassBuf = passBytes
					m.confirmMode = true
					m.passphraseInput.Placeholder = "Confirm Password"
					m.passphraseErr = ""
					return m, nil
				}
				matched := bytes.Equal(passBytes, m.tempPassBuf)
				wipeBytes(passBytes)
				if !matched {
					wipeBytes(m.tempPassBuf)
					m.tempPassBuf = nil
					m.passphraseErr = "Passwords do not match. Try again."
					m.confirmMode = false
					m.passphraseInput.Placeholder = "Password"
					return m, nil
				}
				rootKey, err := createVault(m.tempPassBuf) // wipes m.tempPassBuf
				m.tempPassBuf = nil
				if err != nil {
					m.state = StateFatalError
					m.fatalError = "Failed to initialize encrypted vault: " + err.Error()
					return m, nil
				}
				priv, _, err := loadOrCreateEncryptedIdentity(rootKey)
				if err != nil {
					wipeBytes(rootKey)
					m.state = StateFatalError
					m.fatalError = "Failed to create encrypted identity: " + err.Error()
					return m, nil
				}
				contacts, err := LoadContacts(rootKey)
				if err != nil {
					wipeBytes(rootKey)
					wipeBytes(priv)
					m.state = StateFatalError
					m.fatalError = "Failed to initialize encrypted contacts: " + err.Error()
					return m, nil
				}
				m.rootKey = rootKey
				m.myIdentity = priv
				m.contacts = contacts
				m.confirmMode = false
				m.passphraseErr = ""
				vlogInfo("vault.key created and identity/contacts encrypted via HKDF-SHA256")
				if m.isServer || m.peerAddress != "" {
					m.state = StateLoading
					m.recalcLayout()
					m.syncVerboseViewport()
					return m, tea.Batch(m.spinner.Tick, startTorCmd(m.isServer))
				}
				m.state = StateMainMenu
				return m, nil
			}
		}
		return m, cmd

	case StateEnterPassphrase:
		var cmd tea.Cmd
		m.passphraseInput, cmd = m.passphraseInput.Update(msg)
		switch msg := msg.(type) {
		case tea.KeyMsg:
			if msg.Type == tea.KeyEnter {
				val := m.passphraseInput.Value()
				m.passphraseInput.SetValue("")
				if val == "" {
					return m, nil
				}
				rootKey, err := unlockVault([]byte(val)) // wipes copy
				if err != nil {
					m.passphraseErr = "Incorrect passphrase. Please try again."
					return m, nil
				}
				priv, rotated, err := loadOrCreateEncryptedIdentity(rootKey)
				if err != nil {
					wipeBytes(rootKey)
					m.state = StateFatalError
					m.fatalError = "Failed to unlock identity.key: " + err.Error()
					return m, nil
				}
				contacts, err := LoadContacts(rootKey)
				if err != nil {
					wipeBytes(rootKey)
					wipeBytes(priv)
					m.state = StateFatalError
					m.fatalError = "Failed to decrypt contacts.json: " + err.Error()
					return m, nil
				}
				m.rootKey = rootKey
				m.myIdentity = priv
				m.contacts = contacts
				m.passphraseErr = ""
				vlogInfo("vault.key unlocked (%d contacts loaded)", len(contacts))
				if rotated {
					vlogInfo("identity.key rotated — generated new Ed25519 .onion keypair")
					m.menuStatusMsg = cmdStyle.Render("✓ identity.key was missing — generated a new .onion identity (contacts preserved).")
				}
				if m.isServer || m.peerAddress != "" {
					m.state = StateLoading
					m.recalcLayout()
					m.syncVerboseViewport()
					return m, tea.Batch(m.spinner.Tick, startTorCmd(m.isServer))
				}
				m.state = StateMainMenu
				return m, nil
			}
		}
		return m, cmd

	case StateChangePassphrase:
		var cmd tea.Cmd
		m.passphraseInput, cmd = m.passphraseInput.Update(msg)
		switch msg := msg.(type) {
		case tea.KeyMsg:
			if msg.Type == tea.KeyEsc {
				wipeBytes(m.changePassCurBuf)
				wipeBytes(m.changePassNewBuf)
				m.changePassCurBuf = nil
				m.changePassNewBuf = nil
				m.changePassStep = 0
				m.passphraseErr = ""
				m.passphraseInput.SetValue("")
				m.passphraseInput.Placeholder = "Password"
				if m.changePassFromMenu {
					m.state = StateMainMenu
					return m, nil
				}
				wipeBytes(m.rootKey)
				return m, tea.Quit
			}
			if msg.Type == tea.KeyEnter {
				val := m.passphraseInput.Value()
				m.passphraseInput.SetValue("")
				if val == "" {
					return m, nil
				}
				passBuf := []byte(val)
				switch m.changePassStep {
				case 0:
					checkBuf := append([]byte(nil), passBuf...)
					rk, err := unlockVault(checkBuf) // wipes checkBuf
					if err != nil {
						wipeBytes(passBuf)
						m.passphraseErr = "Current passphrase is incorrect."
						return m, nil
					}
					wipeBytes(rk)
					wipeBytes(m.changePassCurBuf)
					m.changePassCurBuf = passBuf
					m.changePassStep = 1
					m.passphraseErr = ""
					m.passphraseInput.Placeholder = "New Passphrase"
					return m, nil
				case 1:
					wipeBytes(m.changePassNewBuf)
					m.changePassNewBuf = passBuf
					m.changePassStep = 2
					m.passphraseErr = ""
					m.passphraseInput.Placeholder = "Confirm New Passphrase"
					return m, nil
				case 2:
					matched := bytes.Equal(passBuf, m.changePassNewBuf)
					wipeBytes(passBuf)
					if !matched {
						wipeBytes(m.changePassNewBuf)
						m.changePassNewBuf = nil
						m.changePassStep = 1
						m.passphraseErr = "New passphrases do not match. Try again."
						m.passphraseInput.Placeholder = "New Passphrase"
						return m, nil
					}
					rk, err := rewrapVault(m.changePassCurBuf, m.changePassNewBuf) // wipes both
					m.changePassCurBuf = nil
					m.changePassNewBuf = nil
					m.changePassStep = 0
					m.passphraseInput.Placeholder = "Password"
					if err != nil {
						m.passphraseErr = "Failed to update passphrase: " + err.Error()
						return m, nil
					}
					m.passphraseErr = ""
					if m.changePassFromMenu {
						wipeBytes(m.rootKey)
						m.rootKey = rk
						m.menuStatusMsg = cmdStyle.Render("✓ Master passphrase updated (vault.key re-wrapped; identity & contacts untouched).")
						m.state = StateMainMenu
						return m, nil
					}
					wipeBytes(rk)
					fmt.Println("Master passphrase updated successfully (vault.key re-wrapped).")
					return m, tea.Quit
				}
			}
		}
		return m, cmd

	case StateMainMenu:
		switch msg := msg.(type) {
		case tea.KeyMsg:
			if msg.Type == tea.KeyEnter {
				i, ok := m.list.SelectedItem().(menuItem)
				if ok && i == "Host a Chat (Listen)" {
					m.menuStatusMsg = ""
					m.isServer = true
					m.state = StateLoading
					m.recalcLayout()
					m.syncVerboseViewport()
					m.loadingMsg = "Starting Tor daemon (may take 30-60s)..."
					return m, tea.Batch(m.spinner.Tick, startTorCmd(true))
				} else if ok && i == "Join a Chat (Connect)" {
					m.menuStatusMsg = ""
					m.isServer = false
					m.state = StateInputAddress
					// Rebuild contacts list with current window size
					contactsH := m.windowHeight/2 - 4
					if contactsH < 3 {
						contactsH = 3
					}
					m.contactsList = buildContactsList(m.contacts, m.windowWidth-4, contactsH)
					// Default focus: list if contacts exist, input otherwise
					m.joinFocusList = len(m.contacts) > 0
					m.textinput.SetValue("")
					return m, nil
				} else if ok && i == "Change Master Passphrase" && !m.burnerMode {
					m.menuStatusMsg = ""
					m.changePassFromMenu = true
					m.changePassStep = 0
					m.passphraseErr = ""
					m.passphraseInput.SetValue("")
					m.passphraseInput.Placeholder = "Current Passphrase"
					m.passphraseInput.Focus()
					m.state = StateChangePassphrase
					return m, textinput.Blink
				}
			}
		}
		var cmd tea.Cmd
		m.list, cmd = m.list.Update(msg)
		return m, cmd

	// ── ADDRESS / CONTACTS INPUT ────────────────────────────────────────────────
	case StateInputAddress:
		switch msg := msg.(type) {
		case tea.KeyMsg:
			// ── Nickname sub-prompt (Ctrl+S flow) ─────────────────────────
			if m.joinSavingContact {
				switch msg.Type {
				case tea.KeyEsc:
					m.joinSavingContact = false
					m.joinNickInput.SetValue("")
					m.joinStatusMsg = ""
					return m, nil
				case tea.KeyEnter:
					nick := strings.TrimSpace(m.joinNickInput.Value())
					addr := strings.TrimSuffix(strings.TrimSpace(m.textinput.Value()), ".onion")
					if nick == "" {
						m.joinStatusMsg = "Nickname cannot be empty."
					} else if addr == "" {
						m.joinStatusMsg = "Address cannot be empty."
					} else if err := AddContact(m.rootKey, nick, addr, "", false); err != nil {
						m.joinStatusMsg = "Error: " + err.Error()
					} else {
						m.contacts[strings.ToLower(nick)] = Contact{Name: nick, Address: addr, Verified: false}
						contactsH := m.windowHeight/2 - 4
						if contactsH < 3 {
							contactsH = 3
						}
						m.contactsList = buildContactsList(m.contacts, m.windowWidth-4, contactsH)
						m.joinSavingContact = false
						m.joinNickInput.SetValue("")
						m.textinput.SetValue("")
						m.joinFocusList = true
						suffix := ""
						if m.burnerMode {
							suffix = " (RAM only — burner mode)"
						}
						m.joinStatusMsg = cmdStyle.Render("✓ Saved contact: \"" + nick + "\" → " + addr + ".onion" + suffix)
					}
					return m, nil
				default:
					var cmd tea.Cmd
					m.joinNickInput, cmd = m.joinNickInput.Update(msg)
					return m, cmd
				}
			}

			switch msg.Type {
			case tea.KeyEsc:
				m.state = StateMainMenu
				m.joinStatusMsg = ""
				return m, nil

			case tea.KeyTab:
				if len(m.contacts) > 0 {
					m.joinFocusList = !m.joinFocusList
					m.joinStatusMsg = ""
					return m, nil
				}

			case tea.KeyEnter:
				var targetAddress string
				if m.joinFocusList {
					if item, ok := m.contactsList.SelectedItem().(contactItem); ok {
						targetAddress = item.address
					}
				} else {
					targetAddress = strings.TrimSuffix(strings.TrimSpace(m.textinput.Value()), ".onion")
				}
				if targetAddress != "" {
					m.peerAddress = targetAddress
					m.state = StateLoading
					m.recalcLayout()
					m.syncVerboseViewport()
					m.loadingMsg = "Starting Tor daemon (may take 30-60s)..."
					return m, tea.Batch(m.spinner.Tick, startTorCmd(false))
				}

			default:
				// Ctrl+D — delete selected contact (list must be focused)
				if msg.String() == "ctrl+d" && m.joinFocusList {
					if item, ok := m.contactsList.SelectedItem().(contactItem); ok {
						if err := RemoveContact(m.rootKey, item.name); err != nil {
							m.joinStatusMsg = "Error: " + err.Error()
						} else {
							delete(m.contacts, strings.ToLower(item.name))
							contactsH := m.windowHeight/2 - 4
							if contactsH < 3 {
								contactsH = 3
							}
							m.contactsList = buildContactsList(m.contacts, m.windowWidth-4, contactsH)
							if len(m.contacts) == 0 {
								m.joinFocusList = false
							}
							m.joinStatusMsg = cmdStyle.Render("✓ Deleted contact \"" + item.name + "\"")
						}
					}
					return m, nil
				}
				// Ctrl+S — save address as contact (input must be focused)
				if msg.String() == "ctrl+s" && !m.joinFocusList {
					addr := strings.TrimSuffix(strings.TrimSpace(m.textinput.Value()), ".onion")
					if addr == "" {
						m.joinStatusMsg = "Paste an address first."
					} else {
						m.joinSavingContact = true
						m.joinNickInput.SetValue("")
						m.joinNickInput.Focus()
						m.joinStatusMsg = ""
					}
					return m, textinput.Blink
				}
			}
		}
		// Route key events to the focused widget
		if m.joinFocusList {
			var cmd tea.Cmd
			m.contactsList, cmd = m.contactsList.Update(msg)
			return m, cmd
		}
		var cmd tea.Cmd
		m.textinput, cmd = m.textinput.Update(msg)
		return m, cmd

	// ── LOADING ─────────────────────────────────────────────────────────────────
	case StateLoading:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)

		switch msg := msg.(type) {
		case tea.KeyMsg:
			if m.showVerboseDrawer && m.handleVerboseScroll(msg) {
				return m, cmd
			}
			if m.isServer && m.onion != nil && strings.ToLower(msg.String()) == "c" {
				if err := copyClipboardFunc(m.onion.ID + ".onion"); err != nil {
					m.copyStatusMsg = errorStyle.Render("Clipboard copy failed: " + err.Error())
				} else {
					m.copyStatusMsg = cmdStyle.Render("✓ Copied .onion safely (excluded from Win+V & Cloud Clipboard)")
					vlogInfo("copied own .onion address safely to clipboard (Win+V & Cloud Clipboard excluded)")
				}
				return m, cmd
			}

		case torStartedMsg:
			m.t = msg.tor
			if m.isServer {
				m.loadingMsg = "Creating Onion Service..."
				return m, tea.Batch(cmd, createOnionCmd(m.t, m.myIdentity))
			}
			m.loadingMsg = "Connecting to " + m.peerAddress + ".onion..."
			return m, tea.Batch(cmd, dialPeerCmd(m.t, m.peerAddress, m.myIdentity))

		case onionCreatedMsg:
			m.onion = msg.onion
			m.copyStatusMsg = ""
			m.loadingMsg = "Listening at " + msg.onion.ID + ".onion\nWaiting for connections..."
			cmds := []tea.Cmd{cmd, acceptConnectionCmd(msg.onion, m.myIdentity)}
			if isVerboseEnabled() && m.t != nil {
				cmds = append(cmds, fetchTorCircuitCmd(m.t, false))
			}
			return m, tea.Batch(cmds...)

		case incomingConnectionMsg:
			m.conn = msg.conn
			m.sess = msg.sess
			m.peerAddress = msg.peerAddress
			m.sasCode = msg.sasCode
			m.hexFingerprint = msg.hexFingerprint
			m.peerPubB64 = msg.peerPubB64
			m.keyMismatchDetected = false
			m.peerVerified = false
			m.copyStatusMsg = ""

			// Check if incoming peer matches a contact
			if c := LookupContact(m.contacts, m.peerAddress); c != nil {
				m.peerNick = c.Name
				if c.PubKey != "" && c.PubKey != m.peerPubB64 {
					m.keyMismatchDetected = true
					m.state = StateKeyMismatchWarning
					m.recalcLayout()
					vlogWarn("SECURITY WARNING: peer Ed25519 key does not match pinned contact %q", c.Name)
					return m, nil
				}
				if c.Verified && (c.PubKey == "" || c.PubKey == m.peerPubB64) {
					m.peerVerified = true
				}
			}

			if m.autoAccept && m.peerNick != "" {
				if _, err := m.conn.Write([]byte{0x01}); err != nil {
					m.conn.Close()
					m.conn = nil
					m.sess = nil
					m.state = StateFatalError
					m.fatalError = "Failed to send acceptance signal: " + err.Error()
					return m, nil
				}
				m.enterChatReset()
				m.appendSystem(fmt.Sprintf("Auto-accepted connection from %s (%s.onion)", m.peerNick, m.peerAddress))
				if m.peerVerified {
					m.appendSystem(cmdStyle.Render("✓ Peer identity: VERIFIED"))
				} else {
					m.appendSystem(fmt.Sprintf("NATO SAS Code: %s | Fingerprint: %s", m.sasCode, m.hexFingerprint))
				}
				m.refreshChatViewport()
				if m.sess != nil {
					m.sess.StartCoverTraffic(3*time.Second, 12*time.Second)
				}
				m.chatSub = startReader(m.sess)
				cmds := []tea.Cmd{cmd, waitForChatMsg(m.chatSub), textarea.Blink}
				if isVerboseEnabled() && m.t != nil {
					cmds = append(cmds, fetchTorCircuitCmd(m.t, false))
				}
				return m, tea.Batch(cmds...)
			}
			m.state = StatePrompt
			m.recalcLayout()
			return m, nil

		case connectedMsg:
			m.conn = msg.conn
			m.sess = msg.sess
			m.peerAddress = msg.peerAddress
			m.sasCode = msg.sasCode
			m.hexFingerprint = msg.hexFingerprint
			m.peerPubB64 = msg.peerPubB64
			m.keyMismatchDetected = false
			m.peerVerified = false
			m.copyStatusMsg = ""

			// Check if connected peer is in contacts
			if c := LookupContact(m.contacts, m.peerAddress); c != nil {
				m.peerNick = c.Name
				if c.PubKey != "" && c.PubKey != m.peerPubB64 {
					m.keyMismatchDetected = true
					m.state = StateKeyMismatchWarning
					m.recalcLayout()
					vlogWarn("SECURITY WARNING: peer Ed25519 key does not match pinned contact %q", c.Name)
					return m, nil
				}
				if c.Verified && (c.PubKey == "" || c.PubKey == m.peerPubB64) {
					m.peerVerified = true
				}
			}

			m.enterChatReset()
			m.appendSystem("Connected to " + m.peerAddress + ".onion")
			if m.peerVerified {
				m.appendSystem(cmdStyle.Render("✓ Session established. Peer identity: VERIFIED"))
			} else {
				m.appendSystem(fmt.Sprintf("NATO SAS Code: %s | Fingerprint: %s", m.sasCode, m.hexFingerprint))
			}
			m.refreshChatViewport()
			if m.sess != nil {
				m.sess.StartCoverTraffic(3*time.Second, 12*time.Second)
			}
			m.chatSub = startReader(m.sess)
			cmds := []tea.Cmd{cmd, waitForChatMsg(m.chatSub), textarea.Blink}
			if isVerboseEnabled() && m.t != nil {
				cmds = append(cmds, fetchTorCircuitCmd(m.t, false))
			}
			return m, tea.Batch(cmds...)

		case fatalErrorMsg:
			m.state = StateFatalError
			m.fatalError = fmt.Sprintf("%s\n%v", msg.context, msg.err)
			return m, nil
		}
		return m, cmd

	// ── ACCEPT / REJECT PROMPT ──────────────────────────────────────────────────
	case StatePrompt:
		switch msg := msg.(type) {
		case tea.KeyMsg:
			if m.showVerboseDrawer && m.handleVerboseScroll(msg) {
				return m, nil
			}
			val := strings.ToLower(msg.String())
			if val == "y" {
				m.conn.Write([]byte{0x01})
				m.messages = []string{}
				m.enterChatReset()
				m.appendSystem("E2EE session established with " + m.peerDisplayName() + ". Type /add <name> to save this contact.")
				m.refreshChatViewport()
				vlogInfo("incoming connection accepted → session active")
				if m.sess != nil {
					m.sess.StartCoverTraffic(3*time.Second, 12*time.Second)
				}
				m.chatSub = startReader(m.sess)
				cmds := []tea.Cmd{waitForChatMsg(m.chatSub), textarea.Blink}
				if isVerboseEnabled() && m.t != nil {
					cmds = append(cmds, fetchTorCircuitCmd(m.t, false))
				}
				return m, tea.Batch(cmds...)
			} else if val == "n" || msg.Type == tea.KeyEsc {
				m.conn.Write([]byte{0x00})
				if m.sess != nil {
					m.sess.StopCoverTraffic()
					m.sess = nil
				}
				m.conn.Close()
				m.state = StateLoading
				m.recalcLayout()
				vlogInfo("incoming connection rejected")
				m.loadingMsg = "Connection rejected.\nListening at " + m.onion.ID + ".onion\nWaiting for connections..."
				return m, tea.Batch(m.spinner.Tick, acceptConnectionCmd(m.onion, m.myIdentity))
			}
		}
		return m, nil

	// ── CHAT ────────────────────────────────────────────────────────────────────
	case StateChat:
		// ── Interactive SAS Modal Overlay Controls ────────────────────
		if m.showSASModal {
			if m.sasPromptSaveContact {
				m.sasNickInput, _ = m.sasNickInput.Update(msg)
				if msg, ok := msg.(tea.KeyMsg); ok {
					switch msg.Type {
					case tea.KeyEsc:
						m.showSASModal = false
						m.sasPromptSaveContact = false
						m.sasNickInput.SetValue("")
						m.appendSystem(cmdStyle.Render("✓ SAS Identity Verified! Session is secure against MitM attacks."))
						m.refreshChatViewport()
						return m, nil

					case tea.KeyEnter:
						nick := strings.TrimSpace(m.sasNickInput.Value())
						if nick != "" {
							if err := AddContact(m.rootKey, nick, m.peerAddress, m.peerPubB64, true); err != nil {
								m.appendSystem("Error saving contact: " + err.Error())
							} else {
								m.contacts[strings.ToLower(nick)] = Contact{Name: nick, Address: m.peerAddress, PubKey: m.peerPubB64, Verified: true}
								m.peerNick = nick
								m.peerVerified = true
								suffix := ""
								if m.burnerMode {
									suffix = " (RAM only — burner mode)"
								}
								m.appendSystem(cmdStyle.Render("✓ Verified contact saved: \"" + nick + "\" → " + m.peerAddress + ".onion" + suffix))
							}
						}
						m.showSASModal = false
						m.sasPromptSaveContact = false
						m.sasNickInput.SetValue("")
						m.appendSystem(cmdStyle.Render("✓ SAS Identity Verified! Session is secure against MitM attacks."))
						m.refreshChatViewport()
						return m, nil
					}
				}
				return m, nil
			}

			if msg, ok := msg.(tea.KeyMsg); ok {
				switch msg.String() {
				case "esc", "q", "n", "N":
					m.showSASModal = false
					m.sasPromptSaveContact = false
					m.appendSystem(infoStyle.Render("SAS verification modal dismissed."))
					m.refreshChatViewport()
					return m, nil
				case "enter", "y", "Y":
					// Pin key and update contact if existing contact
					if m.peerNick != "" {
						_ = AddContact(m.rootKey, m.peerNick, m.peerAddress, m.peerPubB64, true)
						m.contacts[strings.ToLower(m.peerNick)] = Contact{Name: m.peerNick, Address: m.peerAddress, PubKey: m.peerPubB64, Verified: true}
						m.peerVerified = true
					}
					// If peer is not already a saved contact, prompt for a nickname
					if m.peerNick == "" {
						m.sasPromptSaveContact = true
						m.sasNickInput.SetValue("")
						m.sasNickInput.Focus()
						return m, textinput.Blink
					}
					m.showSASModal = false
					vlogInfo("SAS identity verified for %s.onion (key pinned=%v)", m.peerAddress, m.peerNick != "")
					m.appendSystem(cmdStyle.Render("✓ SAS Identity Verified! Session is secure against MitM attacks."))
					m.refreshChatViewport()
					return m, nil
				}
			}
			return m, nil
		}

		// ── 3-Box Focus Cycle (Tab / Shift+Tab / Esc) ──────────────────
		// Focus order: Input -> Chat -> Diagnostics (when visible) -> Input.
		if keyMsg, ok := msg.(tea.KeyMsg); ok {
			switch keyMsg.Type {
			case tea.KeyTab:
				cmd := m.cycleChatFocus(true)
				return m, cmd
			case tea.KeyShiftTab:
				cmd := m.cycleChatFocus(false)
				return m, cmd
			}
			if m.chatFocus != FocusInput {
				if keyMsg.Type == tea.KeyEsc {
					cmd := m.setChatFocus(FocusInput)
					return m, cmd
				}
				if m.chatFocus == FocusChat {
					m.handleChatScroll(keyMsg)
				} else if m.chatFocus == FocusDiagnostics {
					m.handleVerboseScroll(keyMsg)
				}
				return m, nil
			}
		}

		var tiCmd tea.Cmd
		m.textarea, tiCmd = m.textarea.Update(msg)

		switch msg := msg.(type) {
		case tea.KeyMsg:
			if msg.Type == tea.KeyEnter {
				content := strings.TrimSpace(m.textarea.Value())
				m.textarea.Reset()
				if content == "" {
					return m, tiCmd
				}

				// ── Slash commands ─────────────────────────────────────────────
				if content == "/help" {
					helpText := "Available Chat Commands:\n" +
						"  /help              Show this help message\n" +
						"  /sas               Display NATO Short Authentication String (SAS)\n" +
						"  /verify            Display NATO SAS & fingerprint verification instructions\n" +
						"  /verbose on | off  Turn live diagnostics drawer on or off (Ctrl+L hides/shows; Tab scrolls)\n" +
						"  /circuit [all]     Print active Tor circuit hops (use 'all' for every built circuit)\n" +
						"  /copy              Copy your .onion safely (excluded from Win+V & Cloud Clipboard)\n" +
						"  /copy peer         Copy peer's .onion safely (excluded from Win+V & Cloud Clipboard)\n" +
						"  /add <name>        Save current peer to contacts\n" +
						"  /remove <name>     Remove a contact by nickname\n" +
						"  /send <path>       Transfer a file to active peer\n" +
						"  /accept            Accept an incoming file offer\n" +
						"  /reject            Reject an incoming file offer\n" +
						"  /panic             Emergency RAM + clipboard/Win+V wipe, kill Tor, clear scrollback & exit (F12)\n" +
						"  /panic --shred     Emergency wipe AND shred/delete ~/.veil/ (incl. Tor logs/state) on disk"
					m.appendSystem(helpText)
					m.refreshChatViewport()
					return m, tiCmd
				}

				if content == "/verbose" || strings.HasPrefix(content, "/verbose ") {
					arg := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(content, "/verbose")))
					switch arg {
					case "on":
						cmd := m.setVerboseModeUI(true)
						m.appendSystem(cmdStyle.Render("✓ Verbose diagnostics ON (Ctrl+L hides/shows drawer, Tab focuses drawer, /verbose off disables)."))
						m.refreshChatViewport()
						return m, tea.Batch(tiCmd, cmd)
					case "off":
						cmd := m.setVerboseModeUI(false)
						m.appendSystem(infoStyle.Render("Verbose diagnostics OFF (/verbose on to re-enable)."))
						m.refreshChatViewport()
						return m, tea.Batch(tiCmd, cmd)
					default:
						m.appendSystem("Usage: /verbose on | off")
						m.refreshChatViewport()
						return m, tiCmd
					}
				}

				if content == "/circuit" || strings.HasPrefix(content, "/circuit ") {
					arg := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(content, "/circuit")))
					if arg != "" && arg != "all" {
						m.appendSystem("Usage: /circuit [all]")
						m.refreshChatViewport()
						return m, tiCmd
					}
					if m.t == nil || m.t.Control == nil {
						m.appendSystem(infoStyle.Render("Tor control port is not active in this session."))
						m.refreshChatViewport()
						return m, tiCmd
					}
					showAll := arg == "all"
					if showAll {
						m.appendSystem(infoStyle.Render("Querying Tor control port for all built circuits..."))
					} else {
						m.appendSystem(infoStyle.Render("Querying Tor control port for active session circuits..."))
					}
					m.refreshChatViewport()
					return m, tea.Batch(tiCmd, fetchCircuitReportCmd(m.t, showAll))
				}

				if content == "/copy" {
					addr := m.ownOnionAddress()
					if addr == "" {
						m.appendSystem(errorStyle.Render("No .onion address available to copy."))
					} else if err := copyClipboardFunc(addr); err != nil {
						m.appendSystem(errorStyle.Render("Clipboard copy failed: " + err.Error()))
					} else {
						m.appendSystem(cmdStyle.Render("✓ Copied your .onion address safely (Win+V & Cloud Clipboard excluded)."))
						vlogInfo("copied own .onion address safely to clipboard (Win+V & Cloud Clipboard excluded)")
					}
					m.refreshChatViewport()
					return m, tiCmd
				}

				if content == "/copy peer" {
					if m.peerAddress == "" {
						m.appendSystem(errorStyle.Render("No peer .onion address available to copy."))
					} else if err := copyClipboardFunc(m.peerAddress + ".onion"); err != nil {
						m.appendSystem(errorStyle.Render("Clipboard copy failed: " + err.Error()))
					} else {
						m.appendSystem(cmdStyle.Render("✓ Copied peer .onion address safely (Win+V & Cloud Clipboard excluded)."))
						vlogInfo("copied peer .onion address safely to clipboard (Win+V & Cloud Clipboard excluded)")
					}
					m.refreshChatViewport()
					return m, tiCmd
				}

				if content == "/panic" {
					executePanic(&m, false)
					return m, tea.Quit
				}

				if content == "/panic --shred" {
					executePanic(&m, true)
					return m, tea.Quit
				}

				if content == "/sas" || content == "/verify" {
					m.showSASModal = true
					return m, tiCmd
				}

				if strings.HasPrefix(content, "/add ") {
					nickname := strings.TrimSpace(strings.TrimPrefix(content, "/add "))
					if nickname == "" {
						m.appendSystem("Usage: /add <nickname>")
					} else if err := AddContact(m.rootKey, nickname, m.peerAddress, m.peerPubB64, m.peerVerified); err != nil {
						m.appendSystem("Error saving contact: " + err.Error())
					} else {
						m.contacts[strings.ToLower(nickname)] = Contact{Name: nickname, Address: m.peerAddress, PubKey: m.peerPubB64, Verified: m.peerVerified}
						m.peerNick = nickname
						suffix := ""
						if m.burnerMode {
							suffix = " (RAM only — burner mode)"
						}
						m.appendSystem(cmdStyle.Render("✓ Contact saved: \"" + nickname + "\" → " + m.peerAddress + ".onion" + suffix))
					}
					m.refreshChatViewport()
					return m, tiCmd
				}

				if strings.HasPrefix(content, "/remove ") {
					nickname := strings.TrimSpace(strings.TrimPrefix(content, "/remove "))
					if nickname == "" {
						m.appendSystem("Usage: /remove <nickname>")
					} else if err := RemoveContact(m.rootKey, nickname); err != nil {
						m.appendSystem("Error: " + err.Error())
					} else {
						delete(m.contacts, strings.ToLower(nickname))
						if strings.EqualFold(m.peerNick, nickname) {
							m.peerNick = ""
						}
						m.appendSystem(cmdStyle.Render("✓ Contact removed: \"" + nickname + "\""))
					}
					m.refreshChatViewport()
					return m, tiCmd
				}

				if strings.HasPrefix(content, "/send ") {
					filePath := strings.TrimSpace(strings.TrimPrefix(content, "/send "))
					filePath = strings.Trim(filePath, "\"'")
					if filePath == "" {
						m.appendSystem("Usage: /send <file_path>")
					} else if info, err := os.Stat(filePath); err != nil {
						m.appendSystem("Error: file not found or inaccessible: " + err.Error())
					} else if info.IsDir() {
						m.appendSystem("Error: specified path is a directory, not a file.")
					} else {
						m.sendingFilePath = filePath
						offer := FileOfferPayload{
							Name: filepath.Base(filePath),
							Size: info.Size(),
						}
						payload, _ := json.Marshal(offer)
						if err := m.sess.SendFrame(MsgTypeFileOffer, payload); err != nil {
							m.appendSystem("Failed to send file offer: " + err.Error())
						} else {
							m.appendSystem(cmdStyle.Render(fmt.Sprintf("Sent file offer: \"%s\" (%s). Waiting for peer...", offer.Name, formatSize(offer.Size))))
						}
					}
					m.refreshChatViewport()
					return m, tiCmd
				}

				if content == "/accept" {
					if m.pendingOffer == nil {
						m.appendSystem("No pending file offer to accept.")
					} else if safeName, err := sanitizeDownloadName(m.pendingOffer.Name); err != nil {
						m.sess.SendFrame(MsgTypeFileResponse, []byte{0x00})
						m.appendSystem(errorStyle.Render("Blocked unsafe file offer filename: " + err.Error()))
						m.pendingOffer = nil
					} else {
						home, _ := os.UserHomeDir()
						destDir := filepath.Join(home, "Downloads")
						os.MkdirAll(destDir, 0755)
						destPath := filepath.Join(destDir, safeName)

						f, err := os.Create(destPath)
						if err != nil {
							m.appendSystem("Error creating destination file: " + err.Error())
						} else {
							m.activeTransfer = &TransferState{
								FileName:    safeName,
								TotalSize:   m.pendingOffer.Size,
								Transferred: 0,
								StartTime:   time.Now(),
								IsSending:   false,
								OutputFile:  f,
							}
							m.sess.SendFrame(MsgTypeFileResponse, []byte{0x01})
							m.appendSystem(cmdStyle.Render(fmt.Sprintf("Accepted file \"%s\". Receiving...", safeName)))
							progressLine := renderProgressBar(0, m.pendingOffer.Size, time.Now(), false)
							m.messages = append(m.messages, progressLine)
							m.activeTransfer.ProgressMsgIdx = len(m.messages) - 1
							m.pendingOffer = nil
						}
					}
					m.refreshChatViewport()
					return m, tiCmd
				}

				if content == "/reject" {
					if m.pendingOffer == nil {
						m.appendSystem("No pending file offer to reject.")
					} else {
						m.sess.SendFrame(MsgTypeFileResponse, []byte{0x00})
						m.appendSystem(cmdStyle.Render(fmt.Sprintf("Rejected file offer for \"%s\".", m.pendingOffer.Name)))
						m.pendingOffer = nil
					}
					m.refreshChatViewport()
					return m, tiCmd
				}

				// ── Regular message — pad, encrypt & send ───────────────────────
				if err := m.sess.SendFrame(MsgTypeChat, []byte(content)); err != nil {
					m.appendSystem("Failed to send message: " + err.Error())
				} else {
					m.messages = append(m.messages, myMsgStyle.Render("YOU: ")+content)
				}
				m.refreshChatViewport()
			}

		case circuitSnapshotMsg:
			if len(msg.lines) == 0 {
				m.appendSystem(infoStyle.Render("No Tor circuit details available."))
			} else {
				var b strings.Builder
				b.WriteString("Tor Circuit Snapshot:")
				for _, l := range msg.lines {
					b.WriteString("\n  " + l)
				}
				m.appendSystem(verboseCircuitStyle.Render(b.String()))
			}
			m.refreshChatViewport()
			return m, tiCmd

		case fileProgressMsg:
			if m.activeTransfer != nil && m.activeTransfer.IsSending {
				if msg.err != nil {
					m.appendSystem("File upload error: " + msg.err.Error())
					m.activeTransfer = nil
				} else {
					m.activeTransfer.Transferred = msg.transferred
					pLine := renderProgressBar(msg.transferred, msg.total, m.activeTransfer.StartTime, true)
					if m.activeTransfer.ProgressMsgIdx < len(m.messages) {
						m.messages[m.activeTransfer.ProgressMsgIdx] = pLine
					}
					if msg.done {
						vlogInfo("file upload complete: %q (%s, fixed 32 KiB AEAD chunks)", m.activeTransfer.FileName, formatSize(msg.total))
						m.messages[m.activeTransfer.ProgressMsgIdx] = cmdStyle.Render(fmt.Sprintf("✓ File transfer complete: \"%s\" sent successfully.", m.activeTransfer.FileName))
						m.activeTransfer = nil
					} else {
						m.refreshChatViewport()
						return m, tea.Batch(tiCmd, waitForProgressMsg(m.progressSub))
					}
				}
			}
			m.refreshChatViewport()
			return m, tiCmd

		case chatMsg:
			if msg.fileOffer != nil {
				if m.autoAccept && m.peerNick != "" {
					if safeName, err := sanitizeDownloadName(msg.fileOffer.Name); err != nil {
						m.sess.SendFrame(MsgTypeFileResponse, []byte{0x00})
						m.appendSystem(errorStyle.Render("Blocked unsafe auto-accept file offer filename: " + err.Error()))
					} else {
						home, _ := os.UserHomeDir()
						destDir := filepath.Join(home, "Downloads")
						os.MkdirAll(destDir, 0755)
						destPath := filepath.Join(destDir, safeName)

						f, err := os.Create(destPath)
						if err == nil {
							m.activeTransfer = &TransferState{
								FileName:    safeName,
								TotalSize:   msg.fileOffer.Size,
								Transferred: 0,
								StartTime:   time.Now(),
								IsSending:   false,
								OutputFile:  f,
							}
							m.sess.SendFrame(MsgTypeFileResponse, []byte{0x01})
							m.appendSystem(cmdStyle.Render(fmt.Sprintf("Auto-accepted file \"%s\". Receiving...", safeName)))
							progressLine := renderProgressBar(0, msg.fileOffer.Size, time.Now(), false)
							m.messages = append(m.messages, progressLine)
							m.activeTransfer.ProgressMsgIdx = len(m.messages) - 1
						} else {
							m.appendSystem("Error creating file: " + err.Error())
						}
					}
				} else {
					m.pendingOffer = msg.fileOffer
					m.appendSystem(promptStyle.Render(fmt.Sprintf("Incoming file offer: \"%s\" (%s). Type /accept or /reject.", msg.fileOffer.Name, formatSize(msg.fileOffer.Size))))
				}
			} else if msg.fileResponse != nil {
				if *msg.fileResponse {
					if m.sendingFilePath != "" {
						info, err := os.Stat(m.sendingFilePath)
						if err == nil {
							m.activeTransfer = &TransferState{
								FileName:    filepath.Base(m.sendingFilePath),
								TotalSize:   info.Size(),
								Transferred: 0,
								StartTime:   time.Now(),
								IsSending:   true,
							}
							m.appendSystem(cmdStyle.Render(fmt.Sprintf("Peer accepted \"%s\". Starting upload...", m.activeTransfer.FileName)))
							pLine := renderProgressBar(0, info.Size(), time.Now(), true)
							m.messages = append(m.messages, pLine)
							m.activeTransfer.ProgressMsgIdx = len(m.messages) - 1
							m.progressSub = make(chan fileProgressMsg, 100)
							sendCmd := sendFileChunksCmd(m.sess, m.sendingFilePath, m.progressSub)
							m.refreshChatViewport()
							return m, tea.Batch(tiCmd, sendCmd, waitForChatMsg(m.chatSub))
						}
					}
				} else {
					m.appendSystem(infoStyle.Render("Peer rejected file offer."))
					m.sendingFilePath = ""
				}
			} else if msg.fileChunk != nil {
				if m.activeTransfer != nil && !m.activeTransfer.IsSending && m.activeTransfer.OutputFile != nil {
					n, err := m.activeTransfer.OutputFile.Write(msg.fileChunk)
					if err != nil {
						m.appendSystem("File write error: " + err.Error())
						m.activeTransfer.OutputFile.Close()
						m.activeTransfer = nil
					} else {
						m.activeTransfer.Transferred += int64(n)
						pLine := renderProgressBar(m.activeTransfer.Transferred, m.activeTransfer.TotalSize, m.activeTransfer.StartTime, false)
						if m.activeTransfer.ProgressMsgIdx < len(m.messages) {
							m.messages[m.activeTransfer.ProgressMsgIdx] = pLine
						}
						if m.activeTransfer.Transferred >= m.activeTransfer.TotalSize {
							destPath := m.activeTransfer.OutputFile.Name()
							m.activeTransfer.OutputFile.Close()
							vlogInfo("file download complete: %q (%s, fixed 32 KiB AEAD chunks)", m.activeTransfer.FileName, formatSize(m.activeTransfer.TotalSize))
							m.messages[m.activeTransfer.ProgressMsgIdx] = cmdStyle.Render(fmt.Sprintf("✓ File received: \"%s\" saved to %s", m.activeTransfer.FileName, destPath))
							m.activeTransfer = nil
						}
					}
				}
			} else if msg.system {
				m.appendSystem(msg.content)
			} else {
				m.messages = append(m.messages, peerMsgStyle.Render(m.peerDisplayName()+": ")+msg.content)
			}
			m.refreshChatViewport()
			if !msg.dropped {
				return m, tea.Batch(tiCmd, waitForChatMsg(m.chatSub))
			}
			return m, tiCmd
		}
		return m, tiCmd

	// ── KEY MISMATCH WARNING ──────────────────────────────────────────────────
	case StateKeyMismatchWarning:
		if msg, ok := msg.(tea.KeyMsg); ok {
			if m.showVerboseDrawer && m.handleVerboseScroll(msg) {
				return m, nil
			}
			switch msg.String() {
			case "n", "N", "esc":
				if m.sess != nil {
					m.sess.StopCoverTraffic()
					m.sess = nil
				}
				if m.conn != nil {
					if m.isServer {
						_, _ = m.conn.Write([]byte{0x00})
					}
					m.conn.Close()
					m.conn = nil
				}
				m.state = StateMainMenu
				m.chatFocus = FocusInput
				m.recalcLayout()
				vlogWarn("aborted session after key mismatch warning")
				return m, nil
			case "y", "Y", "enter":
				if m.isServer && m.conn != nil {
					if _, err := m.conn.Write([]byte{0x01}); err != nil {
						m.conn.Close()
						m.conn = nil
						m.sess = nil
						m.state = StateFatalError
						m.fatalError = "Failed to send acceptance signal: " + err.Error()
						return m, nil
					}
				}
				m.peerVerified = false
				m.enterChatReset()
				vlogWarn("user proceeded UNVERIFIED after key mismatch warning")
				m.appendSystem(errorStyle.Render("⚠ CONTINUED UNVERIFIED AFTER KEY MISMATCH WARNING!"))
				m.appendSystem(fmt.Sprintf("NATO SAS Code: %s | Fingerprint: %s", m.sasCode, m.hexFingerprint))
				m.refreshChatViewport()
				if m.sess != nil {
					m.sess.StartCoverTraffic(3*time.Second, 12*time.Second)
				}
				m.chatSub = startReader(m.sess)
				cmds := []tea.Cmd{waitForChatMsg(m.chatSub), textarea.Blink}
				if isVerboseEnabled() && m.t != nil {
					cmds = append(cmds, fetchTorCircuitCmd(m.t, false))
				}
				return m, tea.Batch(cmds...)
			}
		}
		return m, nil

	// ── FATAL ERROR ─────────────────────────────────────────────────────────────
	case StateFatalError:
		if msg, ok := msg.(tea.KeyMsg); ok {
			if m.showVerboseDrawer && m.handleVerboseScroll(msg) {
				return m, nil
			}
			if msg.Type == tea.KeyEsc {
				if m.t != nil {
					m.t.Close()
					m.t = nil
				}
				m.state = StateMainMenu
				m.chatFocus = FocusInput
				m.recalcLayout()
				return m, nil
			}
		}
	}

	return m, nil
}

// Swappable hook so unit tests can verify safe clipboard copies without touching the OS clipboard.
var copyClipboardFunc = copySensitiveClipboard

// ownOnionAddress returns this node's v3 .onion address if an onion service or identity key is loaded.
func (m *uiModel) ownOnionAddress() string {
	if m.onion != nil && m.onion.ID != "" {
		return m.onion.ID + ".onion"
	}
	if len(m.myIdentity) == ed25519.PrivateKeySize {
		pub := m.myIdentity.Public().(ed25519.PublicKey)
		return torutil.OnionServiceIDFromV3PublicKey(torutil_ed25519.PublicKey(pub)) + ".onion"
	}
	return ""
}

// supportsVerboseDrawer reports whether the current screen displays the Split Diagnostics Drawer.
// Pre-session setup screens (Splash, Passphrase, Main Menu, Contacts) stay uncluttered.
func (m uiModel) supportsVerboseDrawer() bool {
	switch m.state {
	case StateLoading, StatePrompt, StateKeyMismatchWarning, StateChat, StateFatalError:
		return true
	default:
		return false
	}
}

// enterChatReset transitions cleanly into StateChat with FocusInput active and auto-tail enabled.
func (m *uiModel) enterChatReset() {
	m.state = StateChat
	m.chatFocus = FocusInput
	m.chatAutoTail = true
	m.textarea.Focus()
	m.recalcLayout()
}

// setChatFocus switches keyboard focus among FocusInput, FocusChat, and FocusDiagnostics.
func (m *uiModel) setChatFocus(target chatFocus) tea.Cmd {
	if target == FocusDiagnostics && !m.showVerboseDrawer {
		target = FocusInput
	}
	m.chatFocus = target
	if target == FocusInput && !m.showSASModal {
		m.textarea.Focus()
		return textarea.Blink
	}
	m.textarea.Blur()
	return nil
}

// cycleChatFocus cycles forward (Tab) or backward (Shift+Tab) across the active framed panes:
// Input -> Chat -> Diagnostics (if visible) -> Input.
func (m *uiModel) cycleChatFocus(forward bool) tea.Cmd {
	order := []chatFocus{FocusInput, FocusChat}
	if m.showVerboseDrawer {
		order = append(order, FocusDiagnostics)
	}
	idx := 0
	for i, f := range order {
		if f == m.chatFocus {
			idx = i
			break
		}
	}
	if forward {
		idx = (idx + 1) % len(order)
	} else {
		idx = (idx - 1 + len(order)) % len(order)
	}
	return m.setChatFocus(order[idx])
}

// refreshChatViewport soft-wraps all chat messages to m.viewport.Width so long lines never
// clip the Chat Box border, and auto-tails only when m.chatAutoTail is active.
func (m *uiModel) refreshChatViewport() {
	wrapW := m.viewport.Width
	if wrapW < 20 {
		wrapW = 76
	}
	if len(m.messages) == 0 {
		m.viewport.SetContent("")
		return
	}
	wrapStyle := lipgloss.NewStyle().Width(wrapW)
	rendered := make([]string, len(m.messages))
	for i, msg := range m.messages {
		rendered[i] = wrapStyle.Render(msg)
	}
	m.viewport.SetContent(strings.Join(rendered, "\n"))
	if m.chatAutoTail {
		m.viewport.GotoBottom()
	}
}

// handleChatScroll processes scrolling keys when FocusChat owns keyboard focus.
func (m *uiModel) handleChatScroll(msg tea.KeyMsg) bool {
	switch msg.Type {
	case tea.KeyUp:
		m.viewport.LineUp(1)
		m.chatAutoTail = m.viewport.AtBottom()
		return true
	case tea.KeyDown:
		m.viewport.LineDown(1)
		m.chatAutoTail = m.viewport.AtBottom()
		return true
	case tea.KeyPgUp:
		m.viewport.HalfViewUp()
		m.chatAutoTail = m.viewport.AtBottom()
		return true
	case tea.KeyPgDown:
		m.viewport.HalfViewDown()
		m.chatAutoTail = m.viewport.AtBottom()
		return true
	case tea.KeyHome:
		m.viewport.GotoTop()
		m.chatAutoTail = m.viewport.AtBottom()
		return true
	case tea.KeyEnd:
		m.viewport.GotoBottom()
		m.chatAutoTail = true
		return true
	default:
		switch msg.String() {
		case "k":
			m.viewport.LineUp(1)
			m.chatAutoTail = m.viewport.AtBottom()
			return true
		case "j":
			m.viewport.LineDown(1)
			m.chatAutoTail = m.viewport.AtBottom()
			return true
		}
		return false
	}
}

// verboseDrawerOuterHeight returns the total terminal rows reserved for the bottom drawer
// (including rounded border and header line), ~30% of window height clamped to [5, 12].
func (m uiModel) verboseDrawerOuterHeight() int {
	if !m.showVerboseDrawer || !m.supportsVerboseDrawer() {
		return 0
	}
	h := m.windowHeight
	if h <= 0 {
		h = 24
	}
	outer := h * 30 / 100
	if outer < 5 {
		outer = 5
	}
	if outer > 12 {
		outer = 12
	}
	minAbove := 7
	if m.state == StateChat {
		minAbove = 9 // 6-row min Chat Box + 3-row Input Box
	}
	if h-outer < minAbove {
		outer = h - minAbove
		if outer < 4 {
			outer = 4
		}
	}
	return outer
}

// recalcLayout sizes all framed TUI containers, viewports, and inputs with exact row budgeting.
func (m *uiModel) recalcLayout() {
	w := m.windowWidth
	h := m.windowHeight
	if w <= 0 {
		w = 80
	}
	if h <= 0 {
		h = 24
	}

	m.list.SetSize(w, h)
	m.textinput.Width = max(10, w-4)

	drawerOuterH := m.verboseDrawerOuterHeight()
	// Chat Box (top) + Input Box (3 rows outer: 1 typing line + 2 borders) + Diagnostics Box (bottom).
	const inputOuterH = 3
	chatOuterH := h - inputOuterH - drawerOuterH
	if chatOuterH < 6 {
		chatOuterH = 6
	}
	innerW := max(20, w-4) // 2 rounded border cols + 2 horizontal padding cols
	// Chat Box inner chrome: 2 border rows + 1 header row + 1 divider row = 4 rows.
	m.viewport.Width = innerW
	m.viewport.Height = max(2, chatOuterH-4)
	m.textarea.SetWidth(innerW)

	if drawerOuterH > 0 {
		m.verboseViewport.Width = innerW
		m.verboseViewport.Height = max(1, drawerOuterH-3) // 2 border rows + 1 header row
	}

	contactsH := h/2 - 4
	if contactsH < 3 {
		contactsH = 3
	}
	m.contactsList.SetSize(max(10, w-4), contactsH)
}

// formatVerboseEntries renders structured diagnostic entries with per-level color styling
// and inserts 1 blank separator line whenever the log category changes for readability.
func formatVerboseEntries(entries []verboseEntry, wrapW int) string {
	if len(entries) == 0 {
		return infoStyle.Render("No diagnostic events yet. Waiting for Tor / session activity...")
	}
	if wrapW < 20 {
		wrapW = 76
	}
	rendered := make([]string, 0, len(entries)+8)
	for i, e := range entries {
		if i > 0 && e.level != entries[i-1].level {
			rendered = append(rendered, "")
		}
		rendered = append(rendered, e.level.Style().Copy().Width(wrapW).Render(e.Plain()))
	}
	return strings.Join(rendered, "\n")
}

// syncVerboseViewport pulls the latest RAM ring buffer and cover counters into verboseViewport.
func (m *uiModel) syncVerboseViewport() {
	entries, dTx, dRx := vHub.Snapshot()
	m.verboseDummyTx = dTx
	m.verboseDummyRx = dRx
	m.verboseViewport.SetContent(formatVerboseEntries(entries, m.verboseViewport.Width))
	if m.verboseAutoTail {
		m.verboseViewport.GotoBottom()
	}
}

// toggleVerboseDrawerVisibility strictly hides or re-opens the diagnostics drawer container
// when verbose mode is already active (launched with -v or enabled via /verbose).
// It never activates or disables verbose capture itself.
func (m *uiModel) toggleVerboseDrawerVisibility() tea.Cmd {
	if !isVerboseEnabled() {
		return nil
	}
	m.showVerboseDrawer = !m.showVerboseDrawer
	if !m.showVerboseDrawer {
		var focusCmd tea.Cmd
		if m.chatFocus == FocusDiagnostics {
			focusCmd = m.setChatFocus(FocusInput)
		}
		m.recalcLayout()
		m.refreshChatViewport()
		return focusCmd
	}

	m.verboseAutoTail = true
	m.recalcLayout()
	m.refreshChatViewport()
	m.syncVerboseViewport()
	return nil
}

// setVerboseModeUI explicitly turns live verbose capture ON (/verbose on) or OFF (/verbose off).
// Turning ON always opens the drawer (never closes it) and refreshes Tor circuit hops asynchronously.
func (m *uiModel) setVerboseModeUI(enable bool) tea.Cmd {
	wasEnabled := isVerboseEnabled()
	setVerboseEnabled(enable)
	m.showVerboseDrawer = enable

	if !enable {
		var focusCmd tea.Cmd
		if m.chatFocus == FocusDiagnostics {
			focusCmd = m.setChatFocus(FocusInput)
		}
		m.recalcLayout()
		m.refreshChatViewport()
		return focusCmd
	}

	m.verboseAutoTail = true
	m.recalcLayout()
	m.refreshChatViewport()
	if !wasEnabled {
		vlogInfo("verbose mode enabled via /verbose on (RAM-only, Ctrl+L hides/shows drawer)")
	}
	m.syncVerboseViewport()
	if m.t != nil {
		return fetchTorCircuitCmd(m.t, true)
	}
	return nil
}

// handleVerboseScroll processes navigation keys for the diagnostics drawer viewport.
// Returns true if the key was consumed.
func (m *uiModel) handleVerboseScroll(msg tea.KeyMsg) bool {
	switch msg.Type {
	case tea.KeyUp:
		m.verboseViewport.LineUp(1)
		m.verboseAutoTail = m.verboseViewport.AtBottom()
		return true
	case tea.KeyDown:
		m.verboseViewport.LineDown(1)
		m.verboseAutoTail = m.verboseViewport.AtBottom()
		return true
	case tea.KeyPgUp:
		m.verboseViewport.HalfViewUp()
		m.verboseAutoTail = m.verboseViewport.AtBottom()
		return true
	case tea.KeyPgDown:
		m.verboseViewport.HalfViewDown()
		m.verboseAutoTail = m.verboseViewport.AtBottom()
		return true
	case tea.KeyHome:
		m.verboseViewport.GotoTop()
		m.verboseAutoTail = m.verboseViewport.AtBottom()
		return true
	case tea.KeyEnd:
		m.verboseViewport.GotoBottom()
		m.verboseAutoTail = true
		return true
	default:
		switch msg.String() {
		case "k":
			if m.chatFocus == FocusDiagnostics {
				m.verboseViewport.LineUp(1)
				m.verboseAutoTail = m.verboseViewport.AtBottom()
				return true
			}
		case "j":
			if m.chatFocus == FocusDiagnostics {
				m.verboseViewport.LineDown(1)
				m.verboseAutoTail = m.verboseViewport.AtBottom()
				return true
			}
		}
		return false
	}
}

// renderBoxHeader formats a single-line box header with left title/status and right-aligned hints.
func renderBoxHeader(left, right string, innerW int) string {
	if innerW < 20 {
		innerW = 20
	}
	lw := lipgloss.Width(left)
	rw := lipgloss.Width(right)
	if rw > 0 && lw+rw+2 <= innerW {
		gap := strings.Repeat(" ", innerW-lw-rw)
		return left + gap + right
	}
	return lipgloss.NewStyle().MaxWidth(innerW).Render(left)
}

// shortOnion abbreviates a 56-char Tor v3 onion ID for tight single-line headers
// (e.g., "xergprunqc...n57a.onion") while leaving short test IDs intact.
func shortOnion(id string) string {
	id = strings.TrimSuffix(id, ".onion")
	if len(id) > 18 {
		return id[:10] + "..." + id[len(id)-4:] + ".onion"
	}
	return id + ".onion"
}

// renderChatBox renders the top framed Chat container with internal header, divider, and messages.
func (m uiModel) renderChatBox() string {
	w, h := m.windowWidth, m.windowHeight
	if w <= 0 {
		w = 80
	}
	if h <= 0 {
		h = 24
	}
	const inputOuterH = 3
	chatOuterH := max(6, h-inputOuterH-m.verboseDrawerOuterHeight())
	innerW := max(20, w-4)

	onionDisplay := shortOnion(m.peerAddress)
	peerLabel := onionDisplay
	if m.peerNick != "" {
		badge := " (unverified)"
		if m.peerVerified {
			badge = " [✓ VERIFIED]"
		}
		peerLabel = m.peerNick + badge + " (" + onionDisplay + ")"
	}
	tailBadge := ""
	if !m.chatAutoTail {
		tailBadge = " " + promptStyle.Render("[PAUSED — End]")
	}
	left := titleStyle.Render("Veil") + " " + verboseInfoStyle.Render(peerLabel) + tailBadge
	var right string
	if m.chatFocus == FocusChat {
		right = infoStyle.Render("[↑↓/PgUp/PgDn] [Tab] [Esc] input")
	} else {
		right = infoStyle.Render("[/help]  [F12] panic")
	}

	header := renderBoxHeader(left, right, innerW)
	divider := dividerStyle.Render(strings.Repeat("─", innerW))
	body := header + "\n" + divider + "\n" + m.viewport.View()

	border := chatBoxStyle
	if m.chatFocus == FocusChat {
		border = focusedBoxStyle
	}
	return border.Copy().
		Width(max(20, w-2)).
		Height(max(4, chatOuterH-2)).
		Padding(0, 1).
		Render(body)
}

// renderInputBox renders the compact 3-row framed Input container around m.textarea.
func (m uiModel) renderInputBox() string {
	w := m.windowWidth
	if w <= 0 {
		w = 80
	}
	border := dimStyle
	if m.chatFocus == FocusInput {
		border = focusedBoxStyle
	}
	return border.Copy().
		Width(max(20, w-2)).
		Height(1).
		Padding(0, 1).
		Render(m.textarea.View())
}

// renderVerboseDrawer renders the bottom framed Diagnostics container.
func (m uiModel) renderVerboseDrawer() string {
	outerH := m.verboseDrawerOuterHeight()
	if outerH <= 0 {
		return ""
	}
	w := m.windowWidth
	if w <= 0 {
		w = 80
	}
	innerW := max(20, w-4)

	coverBadge := fmt.Sprintf("cover TX:%d RX:%d", m.verboseDummyTx, m.verboseDummyRx)
	var controls string
	if m.state == StateChat {
		if m.chatFocus == FocusDiagnostics {
			controls = "[↑↓/PgUp/PgDn] [Tab/Esc] input [Ctrl+L] hide"
		} else {
			controls = "[Tab] focus [Ctrl+L] hide"
		}
	} else {
		controls = "[↑↓/PgUp/PgDn] [Ctrl+L] hide"
	}
	tailNote := ""
	if !m.verboseAutoTail {
		tailNote = " " + promptStyle.Render("[PAUSED — End]")
	}

	header := drawerTitleStyle.Render("DIAGNOSTICS (-v)") +
		tailNote +
		infoStyle.Render("  │  "+coverBadge+"  │  "+controls)
	header = lipgloss.NewStyle().MaxWidth(innerW).Render(header)

	body := header + "\n" + m.verboseViewport.View()
	borderStyle := dimStyle
	if m.chatFocus == FocusDiagnostics {
		borderStyle = focusedBoxStyle
	}
	return borderStyle.Copy().
		Width(max(20, w-2)).
		Height(max(2, outerH-2)).
		Padding(0, 1).
		Render(body)
}

// renderSessionBox wraps pre-chat session screens (Loading, Prompt, KeyMismatch, FatalError)
// in a matching rounded top container anchored seamlessly above the Diagnostics drawer.
func (m uiModel) renderSessionBox(title, rightHint, content string, border lipgloss.Style) string {
	w, h := m.windowWidth, m.windowHeight
	if w <= 0 {
		w = 80
	}
	if h <= 0 {
		h = 24
	}
	outerH := m.verboseDrawerOuterHeight()
	topOuterH := max(6, h-outerH)
	innerW := max(20, w-4)

	left := titleStyle.Render("Veil") + "  " + verboseInfoStyle.Render(title)
	right := infoStyle.Render(rightHint)
	header := renderBoxHeader(left, right, innerW)
	divider := dividerStyle.Render(strings.Repeat("─", innerW))
	body := header + "\n" + divider + "\n" + content

	topBox := border.Copy().
		Width(max(20, w-2)).
		Height(max(4, topOuterH-2)).
		Padding(0, 1).
		Render(body)

	if outerH > 0 {
		return lipgloss.JoinVertical(lipgloss.Left, topBox, m.renderVerboseDrawer())
	}
	return topBox
}

// peerDisplayName returns the peer's nickname if known, otherwise their address.
func (m *uiModel) peerDisplayName() string {
	if m.peerNick != "" {
		return m.peerNick
	}
	return "PEER"
}

// appendSystem appends a styled system message to the chat log.
func (m *uiModel) appendSystem(msg string) {
	m.messages = append(m.messages, infoStyle.Render(msg))
}

func (m uiModel) View() string {
	switch m.state {

	case StateSplash:
		logoASCII := `
 ██╗   ██╗███████╗██╗██╗     
 ██║   ██║██╔════╝██║██║     
 ██║   ██║█████╗  ██║██║     
 ╚██╗ ██╔╝██╔══╝  ██║██║     
  ╚████╔╝ ███████╗██║███████╗
   ╚═══╝  ╚══════╝╚═╝╚══════╝`

		logoStyle := lipgloss.NewStyle().
			Foreground(lipgloss.Color("#6124DF")).
			Bold(true)

		subtitleStyle := lipgloss.NewStyle().
			Foreground(lipgloss.Color("241")).
			Italic(true)

		splashBox := lipgloss.JoinVertical(
			lipgloss.Center,
			logoStyle.Render(logoASCII),
			"",
			subtitleStyle.Render("Ephemeral • Encrypted • Untraced"),
		)

		return lipgloss.Place(
			m.windowWidth,
			m.windowHeight,
			lipgloss.Center,
			lipgloss.Center,
			splashBox,
		)

	case StateCreatePassphrase:
		prompt := "Create a master passphrase to secure your local identity:"
		if m.confirmMode {
			prompt = "Confirm master passphrase:"
		}
		errStr := ""
		if m.passphraseErr != "" {
			errStr = "\n  " + errorStyle.Render(m.passphraseErr) + "\n"
		}
		return fmt.Sprintf("\n  %s\n\n  %s\n%s", prompt, m.passphraseInput.View(), errStr)

	case StateEnterPassphrase:
		errStr := ""
		if m.passphraseErr != "" {
			errStr = "\n  " + errorStyle.Render(m.passphraseErr) + "\n"
		}
		return fmt.Sprintf("\n  Enter master passphrase to unlock your identity:\n\n  %s\n%s", m.passphraseInput.View(), errStr)

	case StateChangePassphrase:
		var prompt string
		switch m.changePassStep {
		case 0:
			prompt = "Change Master Passphrase (1/3) — Enter current passphrase:"
		case 1:
			prompt = "Change Master Passphrase (2/3) — Enter new passphrase:"
		default:
			prompt = "Change Master Passphrase (3/3) — Confirm new passphrase:"
		}
		errStr := ""
		if m.passphraseErr != "" {
			errStr = "\n  " + errorStyle.Render(m.passphraseErr) + "\n"
		}
		return fmt.Sprintf("\n  %s\n\n  %s\n%s\n  %s", prompt, m.passphraseInput.View(), errStr, infoStyle.Render("[Enter] continue  •  [Esc] cancel"))

	case StateMainMenu:
		if m.menuStatusMsg != "" {
			return m.list.View() + "\n  " + m.menuStatusMsg + "\n"
		}
		return m.list.View()

	case StateInputAddress:
		statusLine := ""
		if m.joinStatusMsg != "" {
			statusLine = "\n  " + m.joinStatusMsg
		}

		// Nickname sub-prompt overlay
		if m.joinSavingContact {
			addr := strings.TrimSuffix(strings.TrimSpace(m.textinput.Value()), ".onion")
			return fmt.Sprintf(
				"  Save contact\n  Address: %s.onion\n\n  Nickname: %s\n\n  [Enter] save  •  [Esc] cancel",
				addr, m.joinNickInput.View(),
			)
		}

		if len(m.contacts) > 0 {
			contactsBox := m.contactsList.View()
			inputBox := m.textinput.View()

			var cStyle, iStyle lipgloss.Style
			var footer string
			if m.joinFocusList {
				cStyle = focusedStyle
				iStyle = dimStyle
				footer = "[Tab] switch  •  [Enter] connect  •  [Ctrl+D] delete contact  •  [Esc] back"
			} else {
				cStyle = dimStyle
				iStyle = focusedStyle
				footer = "[Tab] switch  •  [Enter] connect  •  [Ctrl+S] save as contact  •  [Esc] back"
			}

			return fmt.Sprintf(
				"%s\n\n%s\n\n%s%s",
				cStyle.Render(contactsBox),
				iStyle.Render(inputBox),
				footer,
				statusLine,
			)
		}
		return fmt.Sprintf(
			"  Enter Target Onion Address\n\n  %s\n\n  [Enter] connect  •  [Ctrl+S] save as contact  •  [Esc] back%s",
			m.textinput.View(),
			statusLine,
		)

	case StateLoading:
		modeTitle := "Connecting"
		if m.isServer {
			modeTitle = "Hosting"
		}
		view := fmt.Sprintf("\n%s %s\n", m.spinner.View(), m.loadingMsg)
		if m.isServer && m.onion != nil {
			view += "\n" + infoStyle.Render("[c] Copy .onion safely (excluded from Win+V & Cloud Clipboard)") + "\n"
			if m.copyStatusMsg != "" {
				view += m.copyStatusMsg + "\n"
			}
		}
		if isVerboseEnabled() && !m.showVerboseDrawer {
			view += "\n" + infoStyle.Render("[Ctrl+L] Show diagnostics drawer") + "\n"
		}
		return m.renderSessionBox(modeTitle, "[F12] panic", view, chatBoxStyle)

	case StatePrompt:
		peerLabel := m.peerAddress + ".onion"
		if m.peerNick != "" {
			peerLabel = m.peerNick + " (" + m.peerAddress + ".onion)"
		}
		promptView := fmt.Sprintf(
			"\n%s\n\nAccept? [y/n]",
			promptStyle.Render("INCOMING CONNECTION FROM: "+peerLabel),
		)
		return m.renderSessionBox("Incoming Connection", "[y/n] respond  [F12] panic", promptView, focusedBoxStyle)

	case StateChat:
		parts := []string{m.renderChatBox(), m.renderInputBox()}
		if m.showVerboseDrawer {
			parts = append(parts, m.renderVerboseDrawer())
		}
		chatView := lipgloss.JoinVertical(lipgloss.Left, parts...)

		if m.showSASModal {
			var modalContent string
			if m.sasPromptSaveContact {
				modalContent = fmt.Sprintf(
					"%s\n\n"+
						"  ✓ Address Verified Successfully!\n\n"+
						"  Address:  %s.onion\n"+
						"  Nickname: %s\n\n"+
						"  [Enter] Save to Contacts   •   [Esc] Skip",
					titleStyle.Render(" SAVE VERIFIED CONTACT "),
					m.peerAddress,
					m.sasNickInput.View(),
				)
			} else {
				modalContent = fmt.Sprintf(
					"%s\n\n"+
						"  NATO Code:   %s\n"+
						"  Fingerprint: %s\n\n"+
						"%s\n\n"+
						"  [Enter / Y] Confirm Verified   •   [Esc / N] Dismiss",
					titleStyle.Render(" PEER IDENTITY VERIFICATION (SAS) "),
					promptStyle.Render(m.sasCode),
					cmdStyle.Render(m.hexFingerprint),
					infoStyle.Render("Compare these words out-of-band (voice call / in person).\nIf they match on both devices, your session is secure."),
				)
			}

			modalBox := focusedStyle.Copy().
				Width(58).
				Padding(1, 2).
				Render(modalContent)

			return lipgloss.Place(
				m.windowWidth,
				m.windowHeight,
				lipgloss.Center,
				lipgloss.Center,
				modalBox,
				lipgloss.WithWhitespaceChars(" "),
				lipgloss.WithWhitespaceForeground(lipgloss.Color("236")),
			)
		}

		return chatView

	case StateKeyMismatchWarning:
		name := m.peerNick
		if name == "" {
			name = m.peerAddress + ".onion"
		}
		warningText := fmt.Sprintf(
			"\nConnecting to %s (%s.onion)...\n"+
				"Performing key handshake...\n\n"+
				"%s\n"+
				"This could mean %s reinstalled Veil or lost their key —\n"+
				"or someone else is impersonating their onion address.\n\n"+
				"New NATO Code:  %s\n"+
				"Fingerprint:    %s\n\n"+
				"Proceed anyway? [y/N] (Session will be UNVERIFIED)",
			name, m.peerAddress,
			errorStyle.Render("⚠⚠⚠ WARNING: Peer identity does NOT match previously pinned key!"),
			name,
			promptStyle.Render(m.sasCode),
			cmdStyle.Render(m.hexFingerprint),
		)
		return m.renderSessionBox("SECURITY WARNING", "[y/N] confirm  [F12] panic", warningText, alertBoxStyle)

	case StateFatalError:
		errView := fmt.Sprintf(
			"\n%s\n\n%s\n\n%s",
			errorStyle.Render("FATAL ERROR"),
			m.fatalError,
			infoStyle.Render("[Esc] Return to Main Menu"),
		)
		return m.renderSessionBox("Error", "[Esc] menu", errView, alertBoxStyle)
	}
	return ""
}

// -------------------------------------------------------------------------------------
// BACKGROUND COMMANDS
// -------------------------------------------------------------------------------------

type parsedTorCircuit struct {
	id        string
	purpose   string
	sig       string
	formatted string
}

// formatCompactHop formats a single Tor relay spec ("$FP~Nick" or "$FP=Nick" or "$FP")
// into a compact readable label like "MyGuard (11112222)".
func formatCompactHop(raw string) string {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "$")
	fp, nick := s, ""
	if idx := strings.IndexAny(s, "~="); idx >= 0 {
		fp = s[:idx]
		nick = s[idx+1:]
	}
	if len(fp) > 8 {
		fp = fp[:8]
	}
	if nick != "" && fp != "" {
		return fmt.Sprintf("%s (%s)", nick, fp)
	}
	if nick != "" {
		return nick
	}
	return fp
}

// parseTorCircuitStatus parses Tor control protocol circuit-status text into compact 1-line
// entries. By default (showAll == false), it filters to session-relevant circuits
// (HS_SERVICE_REND / HS_CLIENT_REND, falling back to HS_SERVICE_INTRO or 1 GENERAL circuit
// during early bootstrap) and summarizes all background Tor housekeeping circuits in 1 line.
// When dedup is true, already-logged session circuits (tracked by vHub) are skipped.
func parseTorCircuitStatus(raw string, dedup bool, showAll bool) []string {
	var built []parsedTorCircuit
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || !strings.Contains(line, "BUILT") {
			continue
		}
		parts := strings.Fields(line)
		if len(parts) < 3 || parts[1] != "BUILT" {
			continue
		}
		purpose := "OTHER"
		for _, field := range parts[3:] {
			if strings.HasPrefix(field, "PURPOSE=") {
				purpose = strings.TrimPrefix(field, "PURPOSE=")
				break
			}
		}
		rawHops := strings.Split(parts[2], ",")
		compactHops := make([]string, len(rawHops))
		for i, h := range rawHops {
			compactHops[i] = formatCompactHop(h)
		}
		formatted := fmt.Sprintf("#%s [%s]  %s", parts[0], purpose, strings.Join(compactHops, " → "))
		built = append(built, parsedTorCircuit{
			id:        parts[0],
			purpose:   purpose,
			sig:       parts[0] + "|" + purpose + "|" + parts[2],
			formatted: formatted,
		})
	}

	if len(built) == 0 {
		return []string{"no BUILT Tor circuits yet — run /circuit once connected"}
	}

	if showAll {
		out := make([]string, 0, len(built)+1)
		for _, c := range built {
			out = append(out, c.formatted)
		}
		out = append(out, "(peer's circuit is not visible to you — by design)")
		return out
	}

	// Prioritize circuits relevant to Veil's onion session:
	// Tier 1: active peer rendezvous (HS_SERVICE_REND, HS_CLIENT_REND)
	// Tier 2: onion service introduction points (HS_SERVICE_INTRO, max 3)
	// Tier 3: single primary GENERAL circuit during initial Tor bootstrap
	var tier1, tier2, tier3 []parsedTorCircuit
	for _, c := range built {
		switch c.purpose {
		case "HS_SERVICE_REND", "HS_CLIENT_REND":
			tier1 = append(tier1, c)
		case "HS_SERVICE_INTRO":
			if len(tier2) < 3 {
				tier2 = append(tier2, c)
			}
		case "GENERAL":
			if len(tier3) < 1 {
				tier3 = append(tier3, c)
			}
		}
	}

	var selected []parsedTorCircuit
	switch {
	case len(tier1) > 0:
		selected = tier1
	case len(tier2) > 0:
		selected = tier2
	case len(tier3) > 0:
		selected = tier3
	default:
		selected = built[:1]
	}

	selectedIDs := make(map[string]bool, len(selected))
	for _, c := range selected {
		selectedIDs[c.sig] = true
	}

	var out []string
	emitted := 0
	for _, c := range selected {
		if dedup && !vHub.MarkCircuitSeen(c.sig) {
			continue
		}
		emitted++
		out = append(out, c.formatted)
	}
	if emitted == 0 {
		return nil
	}

	bgCounts := make(map[string]int)
	bgTotal := 0
	for _, c := range built {
		if selectedIDs[c.sig] {
			continue
		}
		bgCounts[c.purpose]++
		bgTotal++
	}
	if bgTotal > 0 {
		keys := make([]string, 0, len(bgCounts))
		for k := range bgCounts {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		parts := make([]string, len(keys))
		for i, k := range keys {
			parts[i] = fmt.Sprintf("%s: %d", k, bgCounts[k])
		}
		out = append(out, fmt.Sprintf("+ %d background Tor circuits (%s) — /circuit all for full list", bgTotal, strings.Join(parts, ", ")))
	}
	out = append(out, "(peer's circuit is not visible to you — by design)")
	return out
}

// queryTorCircuitLines queries the local Tor control port for apparent IP and BUILT circuit hops.
// Tor's anonymity hides your path from outside observers, never from your own Tor client.
func queryTorCircuitLines(t *tor.Tor, dedup bool, showAll bool) (circuitLines []string, errLine string) {
	if t == nil || t.Control == nil {
		return nil, "Tor control port is not connected yet."
	}
	// Apparent IP as seen by Tor (often unavailable behind local NAT, so only include if non-empty).
	if !dedup {
		if vals, err := t.Control.GetInfo("address"); err == nil && len(vals) > 0 && strings.TrimSpace(vals[0].Val) != "" {
			circuitLines = append(circuitLines, fmt.Sprintf("apparent IP (as seen by Tor network): %s", strings.TrimSpace(vals[0].Val)))
		}
	}

	// Circuit status: relay fingerprints for your built circuits.
	// Note: The Guard relay will appear identical across many sessions by Tor design
	// (sticky Guard defends against Guard-discovery attacks — NOT a bug).
	vals, err := t.Control.GetInfo("circuit-status")
	if err != nil {
		return circuitLines, fmt.Sprintf("Tor circuit-status unavailable: %v", err)
	}
	if len(vals) == 0 {
		return append(circuitLines, "no BUILT Tor circuits yet — run /circuit once connected"), ""
	}
	circuitLines = append(circuitLines, parseTorCircuitStatus(vals[0].Val, dedup, showAll)...)
	return circuitLines, ""
}

// logTorCircuitInfo logs the current Tor circuit snapshot into verboseHub as [CIRCUIT] entries.
// When forceAll is false, already-logged session circuits are deduplicated to keep the drawer tidy.
func logTorCircuitInfo(t *tor.Tor, forceAll bool) {
	if !isVerboseEnabled() || t == nil || t.Control == nil {
		return
	}
	lines, errLine := queryTorCircuitLines(t, !forceAll, false)
	if errLine != "" {
		vlogWarn("%s", errLine)
	}
	for _, line := range lines {
		vlogCircuit("%s", line)
	}
}

// fetchTorCircuitCmd runs logTorCircuitInfo asynchronously when verbose is active.
func fetchTorCircuitCmd(t *tor.Tor, forceAll bool) tea.Cmd {
	return func() tea.Msg {
		logTorCircuitInfo(t, forceAll)
		return verboseUpdateMsg{}
	}
}

// fetchCircuitReportCmd runs a read-only Tor circuit query for /circuit [all] without changing verbose state.
func fetchCircuitReportCmd(t *tor.Tor, showAll bool) tea.Cmd {
	return func() tea.Msg {
		lines, errLine := queryTorCircuitLines(t, false, showAll)
		if errLine != "" {
			lines = append(lines, errLine)
			if isVerboseEnabled() {
				vlogWarn("%s", errLine)
			}
		}
		// Only mirror compact /circuit snapshots into the drawer so /circuit all never floods it.
		if isVerboseEnabled() && !showAll {
			for _, l := range lines {
				if l == errLine {
					continue
				}
				vlogCircuit("%s", l)
			}
		}
		return circuitSnapshotMsg{lines: lines}
	}
}

func startTorCmd(isServer bool) tea.Cmd {
	return func() tea.Msg {
		vlogDebug("starting embedded Tor daemon (isServer=%v)", isServer)
		extractedExe, err := extractTor(isServer)
		if err != nil {
			return fatalErrorMsg{err: err, context: "Embedded Tor integrity check failed"}
		}
		vlogDebug("extracted tor.exe SHA-256 verified against embedded binary")
		torConf := &tor.StartConf{
			DataDir: torDataDir(isServer),
			ExePath: extractedExe,
			ExtraArgs: []string{
				"--quiet",
				"--Log", "notice file " + filepath.Join(torDataDir(isServer), "tor.log"),
			},
		}
		ctx := context.Background()
		t, err := tor.Start(ctx, torConf)
		if err != nil {
			return fatalErrorMsg{err: err, context: "Failed to start Tor daemon"}
		}
		vlogInfo("Tor daemon ready")
		logTorCircuitInfo(t, false)

		return torStartedMsg{tor: t}
	}
}

func createOnionCmd(t *tor.Tor, privateKey ed25519.PrivateKey) tea.Cmd {
	return func() tea.Msg {
		vlogDebug("requesting Tor v3 Onion Service creation (Ed25519 key)")
		listenCtx, listenCancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer listenCancel()
		onion, err := t.Listen(listenCtx, &tor.ListenConf{
			RemotePorts: []int{7777},
			Key:         privateKey,
			Version3:    true,
		})
		if err != nil {
			return fatalErrorMsg{err: err, context: "Failed to create Onion Service"}
		}
		vlogInfo("onion service live: %s.onion", onion.ID)
		vlogInfo("waiting for incoming connection on port 7777")
		return onionCreatedMsg{onion: onion}
	}
}

func acceptConnectionCmd(onion *tor.OnionService, privateKey ed25519.PrivateKey) tea.Cmd {
	return func() tea.Msg {
		conn, err := onion.Accept()
		if err != nil {
			return fatalErrorMsg{err: err, context: "Failed to accept connection"}
		}
		peerAddress, sess, sasCode, hexFingerprint, peerPubB64, err := performHandshake(conn, true, privateKey)
		if err != nil {
			conn.Close()
			return fatalErrorMsg{err: err, context: "Handshake failed"}
		}
		return incomingConnectionMsg{conn: conn, sess: sess, peerAddress: peerAddress, sasCode: sasCode, hexFingerprint: hexFingerprint, peerPubB64: peerPubB64}
	}
}

func dialPeerCmd(t *tor.Tor, targetAddress string, privateKey ed25519.PrivateKey) tea.Cmd {
	return func() tea.Msg {
		vlog("dialing %s.onion through Tor SOCKS proxy", targetAddress)
		dialCtx, dialCancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer dialCancel()
		dialer, err := t.Dialer(dialCtx, nil)
		if err != nil {
			return fatalErrorMsg{err: err, context: "Failed to get tor dialer"}
		}
		conn, err := dialer.DialContext(dialCtx, "tcp", targetAddress+".onion:7777")
		if err != nil {
			return fatalErrorMsg{err: err, context: "Connection failed"}
		}
		vlog("TCP stream established through Tor circuit → beginning handshake")
		peerAddress, sess, sasCode, hexFingerprint, peerPubB64, err := performHandshake(conn, false, privateKey)
		if err != nil {
			conn.Close()
			return fatalErrorMsg{err: err, context: "Handshake failed"}
		}
		if peerAddress != targetAddress {
			conn.Close()
			return fatalErrorMsg{
				err:     fmt.Errorf("expected %s, got %s", targetAddress, peerAddress),
				context: "MITM DETECTED!",
			}
		}
		vlog("waiting for peer acceptance signal...")
		status := make([]byte, 1)
		if _, err := io.ReadFull(conn, status); err != nil {
			conn.Close()
			return fatalErrorMsg{err: err, context: "Dropped while waiting for peer acceptance"}
		}
		if status[0] == 0x00 {
			conn.Close()
			return fatalErrorMsg{err: fmt.Errorf("connection rejected by peer"), context: "Peer rejected connection"}
		}
		vlogInfo("peer accepted → session active")
		return connectedMsg{conn: conn, sess: sess, peerAddress: peerAddress, sasCode: sasCode, hexFingerprint: hexFingerprint, peerPubB64: peerPubB64}
	}
}

// sanitizeDownloadName validates an incoming file-offer name so it cannot escape ~/Downloads/.
func sanitizeDownloadName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", fmt.Errorf("empty filename")
	}
	if strings.ContainsRune(name, '\x00') {
		return "", fmt.Errorf("filename contains null byte")
	}
	if strings.ContainsAny(name, `/\:`) {
		return "", fmt.Errorf("filename must not contain path separators or drive letters")
	}
	if name == "." || name == ".." {
		return "", fmt.Errorf("invalid relative filename %q", name)
	}
	base := filepath.Base(name)
	if base != name || base == "." || base == ".." {
		return "", fmt.Errorf("unsafe filename %q", name)
	}
	return base, nil
}

func formatSize(bytes int64) string {
	const (
		KB = 1024
		MB = 1024 * KB
		GB = 1024 * MB
	)
	switch {
	case bytes >= GB:
		return fmt.Sprintf("%.2f GB", float64(bytes)/float64(GB))
	case bytes >= MB:
		return fmt.Sprintf("%.2f MB", float64(bytes)/float64(MB))
	case bytes >= KB:
		return fmt.Sprintf("%.1f KB", float64(bytes)/float64(KB))
	default:
		return fmt.Sprintf("%d B", bytes)
	}
}

func renderProgressBar(transferred, total int64, startTime time.Time, isSending bool) string {
	if total <= 0 {
		total = 1
	}
	if transferred < 0 {
		transferred = 0
	}

	pct := float64(transferred) / float64(total) * 100.0
	if math.IsNaN(pct) || pct < 0.0 {
		pct = 0.0
	}
	if pct > 100.0 {
		pct = 100.0
	}

	barLen := 20
	filled := int(pct / 100.0 * float64(barLen))
	if filled < 0 {
		filled = 0
	}
	if filled > barLen {
		filled = barLen
	}

	unfilled := barLen - filled
	if unfilled < 0 {
		unfilled = 0
	}

	bar := strings.Repeat("█", filled) + strings.Repeat("░", unfilled)

	elapsed := time.Since(startTime).Seconds()
	var speed float64
	if elapsed > 0 {
		speed = float64(transferred) / elapsed
	}

	remainingBytes := total - transferred
	if remainingBytes < 0 {
		remainingBytes = 0
	}

	var etaSec int
	if speed > 0 && remainingBytes > 0 {
		etaSec = int(float64(remainingBytes) / speed)
	}

	direction := "Downloading"
	if isSending {
		direction = "Uploading"
	}

	return fmt.Sprintf("┃ [%s] %5.1f%% | %s / %s | %s/s | ETA %02d:%02d (%s)",
		bar, pct, formatSize(transferred), formatSize(total), formatSize(int64(speed)), etaSec/60, etaSec%60, direction)
}

func sendFileChunksCmd(sess *sessionConn, filePath string, ch chan fileProgressMsg) tea.Cmd {
	go func() {
		f, err := os.Open(filePath)
		if err != nil {
			ch <- fileProgressMsg{err: err}
			return
		}
		defer f.Close()

		info, err := f.Stat()
		if err != nil {
			ch <- fileProgressMsg{err: err}
			return
		}

		total := info.Size()
		buf := make([]byte, fileChunkSize)
		var sent int64

		for {
			n, readErr := f.Read(buf)
			if n > 0 {
				if err := sess.SendFrame(MsgTypeFileChunk, buf[:n]); err != nil {
					ch <- fileProgressMsg{err: err}
					return
				}
				sent += int64(n)
				ch <- fileProgressMsg{transferred: sent, total: total, isSending: true, done: sent >= total}
			}
			if readErr != nil {
				if readErr == io.EOF {
					if sent < total {
						ch <- fileProgressMsg{transferred: total, total: total, isSending: true, done: true}
					}
				} else {
					ch <- fileProgressMsg{err: readErr}
				}
				break
			}
		}
	}()
	return waitForProgressMsg(ch)
}

func waitForProgressMsg(ch chan fileProgressMsg) tea.Cmd {
	return func() tea.Msg {
		return <-ch
	}
}

func startReader(sess *sessionConn) chatStream {
	ch := make(chan chatMsg)
	if sess == nil {
		return chatStream{ch: ch}
	}
	go func() {
		for {
			msgType, payload, err := sess.ReadFrame()
			if err != nil {
				if errors.Is(err, ErrFrameTampered) {
					ch <- chatMsg{content: "[Decryption failed — tampering detected?]", system: true}
					continue
				}
				sess.StopCoverTraffic()
				ch <- chatMsg{content: "[Connection dropped by peer]", system: true, dropped: true}
				return
			}

			switch msgType {
			case MsgTypeDummy:
				// Cover traffic — silently discard.
				continue

			case MsgTypeChat:
				ch <- chatMsg{content: string(payload), system: false}

			case MsgTypeFileOffer:
				var offer FileOfferPayload
				if err := json.Unmarshal(payload, &offer); err == nil {
					ch <- chatMsg{fileOffer: &offer}
				}

			case MsgTypeFileResponse:
				if len(payload) > 0 {
					accepted := payload[0] == 0x01
					ch <- chatMsg{fileResponse: &accepted}
				}

			case MsgTypeFileChunk:
				ch <- chatMsg{fileChunk: payload}
			}
		}
	}()
	return chatStream{ch: ch}
}

func waitForChatMsg(sub chatStream) tea.Cmd {
	return func() tea.Msg {
		return <-sub.ch
	}
}

// -------------------------------------------------------------------------------------
// CORE LOGIC
// -------------------------------------------------------------------------------------

func main() {
	listenFlag := flag.Bool("listen", false, "Listen for incoming connections")
	connectFlag := flag.String("connect", "", "Connect to a peer's onion address")
	burnerMode := flag.Bool("burner-mode", false, "Run in burner mode (random temporary identity)")
	autoAccept := flag.Bool("auto-accept", false, "Auto-accept connections and file transfers from saved contacts")
	changePass := flag.Bool("change-passphrase", false, "Change the master passphrase protecting your vault.key")
	quietFlag := flag.Bool("quiet", false, "Suppress ASCII splash screen on launch")
	verboseFlag := flag.Bool("v", false, "Enable verbose diagnostic output (crypto steps, Tor circuit info)")
	canaryVerify := flag.Bool("canary-verify", false, "Verify veil.exe and embedded tor.exe SHA-256 against ~/.veil/canary.sha256")
	canaryUpdate := flag.Bool("canary-update", false, "Update ~/.veil/canary.sha256 pin after verifying an upgraded release")

	flag.Usage = func() {
		banner := titleStyle.Render(" Veil — Ephemeral Encrypted P2P Messenger ")
		fmt.Printf("\n%s\n\n", banner)
		fmt.Println(promptStyle.Render("USAGE:"))
		fmt.Println("  veil [FLAGS]")
		fmt.Println()
		fmt.Println(promptStyle.Render("FLAGS:"))
		fmt.Println("  --listen               Start Veil in host/listener mode")
		fmt.Println("  --connect <address>    Connect directly to a peer's .onion address")
		fmt.Println("  --burner-mode          Run with a throwaway keypair (no disk persistence)")
		fmt.Println("  --auto-accept          Auto-accept connections & files from contacts")
		fmt.Println("  --change-passphrase    Change the master passphrase on your vault.key")
		fmt.Println("  --canary-verify        Verify veil.exe & embedded tor.exe against canary.sha256")
		fmt.Println("  --canary-update        Update ~/.veil/canary.sha256 pin after upgrading Veil")
		fmt.Println("  --quiet                Suppress ASCII splash screen on launch")
		fmt.Println("  -v                     Open split diagnostics drawer on launch (RAM-only; Ctrl+L hides/shows)")
		fmt.Println("  --help, -h             Show this help menu")
		fmt.Println()
		fmt.Println(infoStyle.Render("IN-CHAT COMMANDS:"))
		fmt.Println("  /help                  Show in-session help menu")
		fmt.Println("  /sas, /verify          Display NATO SAS verification code & fingerprint")
		fmt.Println("  /verbose on | off      Turn live diagnostics drawer on or off (Ctrl+L hides/shows; Tab scrolls)")
		fmt.Println("  /circuit [all]         Print active Tor circuit hops (use 'all' for every built circuit)")
		fmt.Println("  /copy                  Copy your .onion safely (excluded from Win+V & Cloud Clipboard)")
		fmt.Println("  /copy peer             Copy peer's .onion safely (excluded from Win+V & Cloud Clipboard)")
		fmt.Println("  /add <name>            Save current peer to contacts")
		fmt.Println("  /remove <name>         Remove a contact by nickname")
		fmt.Println("  /send <path>           Transfer a file to the active peer")
		fmt.Println("  /accept                Accept an incoming file transfer")
		fmt.Println("  /reject                Reject an incoming file transfer")
		fmt.Println("  /panic                 Emergency RAM + clipboard/Win+V wipe, kill Tor, clear scrollback & exit (F12)")
		fmt.Println("  /panic --shred         Emergency wipe AND shred/delete ~/.veil/ (incl. Tor logs/state) on disk")
		fmt.Println()
	}

	flag.Parse()

	// Canary CLI commands run before initializing the TUI or unlocking the vault.
	if *canaryVerify {
		report, err := checkCanaryStatus()
		fmt.Printf("Executable: %s\n", report.ExecPath)
		fmt.Printf("veil.exe SHA-256: %s\n", report.VeilSHA256)
		fmt.Printf("tor.exe  SHA-256: %s\n", report.TorSHA256)
		fmt.Printf("Canary Status:    %s\n", report.Status)
		if err != nil {
			fmt.Printf("ERROR: %v\n", err)
			fmt.Println("Verify release artifacts against PGP-signed SHA256SUMS.asc before running --canary-update.")
			os.Exit(1)
		}
		os.Exit(0)
	}
	if *canaryUpdate {
		report, err := verifyOrPinCanary(true, false)
		if err != nil {
			fmt.Printf("ERROR: failed to update canary pin: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("Updated canary pin at %s\n", canaryPinPath())
		fmt.Printf("veil.exe SHA-256: %s\n", report.VeilSHA256)
		fmt.Printf("tor.exe  SHA-256: %s\n", report.TorSHA256)
		os.Exit(0)
	}

	// Startup canary check (skipped in --burner-mode so zero disk files are touched).
	if !*burnerMode {
		if report, err := verifyOrPinCanary(false, false); err != nil {
			fmt.Println(errorStyle.Render("⚠⚠⚠ CANARY ALERT: Veil executable or embedded tor.exe changed unexpectedly!"))
			fmt.Printf("  Executable:     %s\n", report.ExecPath)
			fmt.Printf("  Pinned veil:    %s\n", report.PinnedVeil)
			fmt.Printf("  Current veil:   %s\n", report.VeilSHA256)
			fmt.Printf("  Pinned tor.exe: %s\n", report.PinnedTor)
			fmt.Printf("  Current tor:    %s\n", report.TorSHA256)
			fmt.Println("  If you just upgraded Veil, verify SHA256SUMS against PGP-signed SHA256SUMS.asc,")
			fmt.Println("  then run: veil --canary-update")
			os.Exit(1)
		}
	}

	// Apply verbose mode before anything else runs so all subsequent vlog* calls are captured in RAM.
	if *verboseFlag {
		setVerboseEnabled(true)
		vlogInfo("verbose mode enabled — RAM-only split diagnostics drawer (Ctrl+L hides/shows, Tab scrolls)")
	}

	// Contacts are loaded after vault.key is unlocked (empty in --burner-mode).
	m := initialModel(map[string]Contact{}, *burnerMode)
	m.autoAccept = *autoAccept
	m.quietMode = *quietFlag
	m.showVerboseDrawer = *verboseFlag
	if m.showVerboseDrawer {
		m.syncVerboseViewport()
	}

	// Determine destination state
	var destState appState = StateMainMenu
	if *listenFlag {
		m.isServer = true
		destState = StateLoading
		m.loadingMsg = "Starting Tor daemon (may take 30-60s)..."
	} else if *connectFlag != "" {
		if strings.HasPrefix(*connectFlag, "-") {
			fmt.Println("Error: --connect requires a target .onion address.")
			fmt.Println("Correct order: veil --auto-accept --connect <address>  OR  veil --connect <address> --auto-accept")
			os.Exit(1)
		}
		m.isServer = false
		m.peerAddress = strings.TrimSuffix(*connectFlag, ".onion")
		destState = StateLoading
		m.loadingMsg = "Starting Tor daemon (may take 30-60s)..."
	}

	if *burnerMode {
		m.burnerMode = true
		_, privKey, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			fmt.Println("fatal: failed to generate burner keypair:", err)
			os.Exit(1)
		}
		m.myIdentity = privKey
		if !*listenFlag && *connectFlag == "" {
			destState = StateMainMenu
		}
	} else if *changePass {
		if _, err := os.Stat(vaultKeyPath()); os.IsNotExist(err) {
			if hasLegacyPreEnvelopeFiles() {
				fmt.Println("Error:", ErrLegacyVaultDetected)
			} else {
				fmt.Println("Error: no vault.key found. Run Veil normally to initialize one first.")
			}
			os.Exit(1)
		}
		destState = StateChangePassphrase
		m.changePassFromMenu = false
		m.changePassStep = 0
		m.passphraseInput.Placeholder = "Current Passphrase"
	} else {
		if _, err := os.Stat(vaultKeyPath()); os.IsNotExist(err) {
			if hasLegacyPreEnvelopeFiles() {
				fmt.Println("Error:", ErrLegacyVaultDetected)
				os.Exit(1)
			}
			destState = StateCreatePassphrase
		} else {
			destState = StateEnterPassphrase
		}
	}

	// Apply splash state unless suppressed by --quiet or CLI fast-track (--listen / --connect)
	if !*quietFlag && !*listenFlag && *connectFlag == "" {
		m.state = StateSplash
		m.nextState = destState
	} else {
		m.state = destState
	}

	m.recalcLayout()
	if m.showVerboseDrawer {
		m.syncVerboseViewport()
	}

	p := tea.NewProgram(m, tea.WithAltScreen())
	attachVerboseProgram(p)
	defer detachVerboseProgram()
	if _, err := p.Run(); err != nil {
		fmt.Printf("Error: %v\n", err)
		os.Exit(1)
	}
}

// -------------------------------------------------------------------------------------
// HELPERS
// -------------------------------------------------------------------------------------

func extractTor(isListener bool) (string, error) {
	dataDir := torDataDir(isListener)
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		return "", fmt.Errorf("failed to create Tor data directory: %w", err)
	}
	exePath := filepath.Join(dataDir, "tor.exe")
	if _, err := os.Stat(exePath); os.IsNotExist(err) {
		if err := os.WriteFile(exePath, torBinary, 0700); err != nil {
			return "", fmt.Errorf("failed to extract tor.exe: %w", err)
		}
	}
	if err := verifyExtractedTor(exePath); err != nil {
		return "", err
	}
	return exePath, nil
}

func performHandshake(conn net.Conn, isServer bool, myIdentity ed25519.PrivateKey) (string, *sessionConn, string, string, string, error) {
	role := "client"
	if isServer {
		role = "server"
	}
	vlog("--- handshake start (role: %s) ---", role)

	// Step 1: Generate ephemeral X25519 keypair for this session.
	// This key exists only in RAM and is never written to disk.
	vlog("generating ephemeral X25519 keypair")
	priv, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return "", nil, "", "", "", fmt.Errorf("failed to generate ecdh key: %w", err)
	}
	pub := priv.PublicKey().Bytes()
	vlog("ephemeral X25519 pub: %s (showing 8 bytes only)", shortHex(pub, 8))

	myEdPub := myIdentity.Public().(ed25519.PublicKey)

	// Step 2: Sign our X25519 public key with our long-term Ed25519 identity key.
	// This proves to the peer that the ephemeral key belongs to our onion identity.
	vlog("signing ephemeral key with Ed25519 identity key")
	signature := ed25519.Sign(myIdentity, pub)
	vlog("Ed25519 identity pub: %s (showing 8 bytes only)", shortHex(myEdPub, 8))

	payload := append(pub, myEdPub...)
	payload = append(payload, signature...)
	peerPayload := make([]byte, 128)

	// Step 3: Exchange handshake payloads (128 bytes each: X25519 pub + Ed25519 pub + Ed25519 sig).
	vlog("exchanging handshake payload (128 bytes: X25519 pub + Ed25519 pub + Ed25519 sig)")
	if isServer {
		if _, err := io.ReadFull(conn, peerPayload); err != nil {
			return "", nil, "", "", "", fmt.Errorf("failed to read peer payload: %w", err)
		}
		if _, err := conn.Write(payload); err != nil {
			return "", nil, "", "", "", fmt.Errorf("failed to send payload: %w", err)
		}
	} else {
		if _, err := conn.Write(payload); err != nil {
			return "", nil, "", "", "", fmt.Errorf("failed to send payload: %w", err)
		}
		if _, err := io.ReadFull(conn, peerPayload); err != nil {
			return "", nil, "", "", "", fmt.Errorf("failed to read peer payload: %w", err)
		}
	}
	vlog("handshake payload exchanged")

	peerX25519Pub := peerPayload[0:32]
	peerEdPub := peerPayload[32:64]
	peerSig := peerPayload[64:128]

	// Step 4: Verify peer's Ed25519 signature over their X25519 public key.
	// If this fails, the peer cannot prove ownership of their onion identity.
	vlog("verifying peer Ed25519 signature over their X25519 key")
	if !ed25519.Verify(ed25519.PublicKey(peerEdPub), peerX25519Pub, peerSig) {
		return "", nil, "", "", "", fmt.Errorf("invalid identity signature from peer")
	}
	vlog("peer Ed25519 signature: VALID")
	vlog("peer Ed25519 pub: %s (showing 8 bytes only)", shortHex(peerEdPub, 8))

	peerKey, err := ecdh.X25519().NewPublicKey(peerX25519Pub)
	if err != nil {
		return "", nil, "", "", "", fmt.Errorf("invalid peer public key: %w", err)
	}

	// Step 5: Perform X25519 ECDH to derive a shared secret.
	// The raw secret is never logged and is wiped immediately after key/SAS derivation.
	vlog("performing X25519 ECDH key exchange")
	secret, err := priv.ECDH(peerKey)
	if err != nil {
		return "", nil, "", "", "", fmt.Errorf("ecdh failed: %w", err)
	}
	defer wipeBytes(secret)
	vlog("ECDH shared secret derived (raw secret not shown)")

	// Step 6: Derive transcript-bound directional XChaCha20-Poly1305 session ciphers via HKDF-SHA256.
	sendAEAD, recvAEAD, err := deriveSessionKeys(secret, pub, peerX25519Pub, myEdPub, ed25519.PublicKey(peerEdPub), isServer)
	if err != nil {
		return "", nil, "", "", "", err
	}
	vlog("directional session ciphers derived via HKDF-SHA256 (key material not shown)")
	vlog("session cipher: XChaCha20-Poly1305 initialized (nonce size: %d bytes, padded framing active)", sendAEAD.NonceSize())

	peerAddress := torutil.OnionServiceIDFromV3PublicKey(torutil_ed25519.PublicKey(peerEdPub))

	// Step 7: Generate the Short Authentication String (SAS) for out-of-band verification.
	sasCode, hexFingerprint := generateSAS(myEdPub, ed25519.PublicKey(peerEdPub), secret)
	peerPubB64 := base64.StdEncoding.EncodeToString(peerEdPub)
	vlog("SAS fingerprint: %s", hexFingerprint)
	vlog("NATO SAS code:   %s", sasCode)
	vlog("peer onion:      %s.onion", peerAddress)
	vlog("--- handshake complete ---")
	return peerAddress, newSessionConn(conn, sendAEAD, recvAEAD), sasCode, hexFingerprint, peerPubB64, nil
}

func torDataDir(isListener bool) string {
	suffix := "connect"
	if isListener {
		suffix = "listen"
	}
	dir, err := veilConfigDir()
	if err != nil {
		return ".veil-tor-data-" + suffix
	}
	return filepath.Join(dir, "tor-"+suffix)
}
