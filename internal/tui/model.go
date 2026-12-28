// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

package tui

import (
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"fmt"
	"net"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/GNU-LuxTech/Veil/internal/diag"
	"github.com/GNU-LuxTech/Veil/internal/protocol"
	"github.com/GNU-LuxTech/Veil/internal/room"
	"github.com/GNU-LuxTech/Veil/internal/vault"
	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/cretz/bine/tor"
)

// Config holds parsed CLI launch flags passed from cmd/veil into the TUI runner.
type Config struct {
	Listen     bool
	RoomMode   bool
	MaxPeers   int
	Connect    string
	BurnerMode bool
	AutoAccept bool
	AutoLock   time.Duration
	ChangePass bool
	Quiet      bool
	Verbose    bool
}

// DefaultAutoLockDuration is the overridable secure-by-default idle auto-lock timeout.
// MinAutoLockDuration prevents accidental self-lockout with tiny durations like "1s".
const (
	DefaultAutoLockDuration = 5 * time.Minute
	MinAutoLockDuration     = 30 * time.Second
)

// ParseAutoLockDuration parses a CLI or /autolock duration string ("off", "0", "", or >= 30s).
func ParseAutoLockDuration(raw string) (time.Duration, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" || s == "off" || s == "0" || s == "none" || s == "disable" {
		return 0, nil
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		return 0, fmt.Errorf("use a Go duration like 5m, 90s, or 'off' (%w)", err)
	}
	if d < 0 {
		return 0, errors.New("duration cannot be negative")
	}
	if d == 0 {
		return 0, nil
	}
	if d < MinAutoLockDuration {
		return 0, fmt.Errorf("minimum auto-lock duration is %s", MinAutoLockDuration)
	}
	return d, nil
}

// AppState represents the active screen in the Bubble Tea state machine.
type AppState int

const (
	StateSplash AppState = iota
	StateMainMenu
	StateInputAddress
	StateSessionOptions
	StateLoading
	StatePrompt
	StateChat
	StateFatalError
	StateCreatePassphrase
	StateEnterPassphrase
	StateChangePassphrase
	StateKeyMismatchWarning
	StateLicense
	StateSupport
	StateFeedback
	StateRoomKnock
)

// ChatFocus tracks which framed container in StateChat currently owns keyboard input/scrolling.
type ChatFocus int

const (
	FocusInput ChatFocus = iota
	FocusChat
	FocusDiagnostics
)

// List item for the Main Menu.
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
		return shortOnion(i.address) + "  (verified)"
	}
	return shortOnion(i.address) + "  (unverified)"
}

func (i contactItem) FilterValue() string { return i.name }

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

const splashPulseInterval = 700 * time.Millisecond

// Async Bubble Tea messages.
type splashPulseTickMsg struct{}
type torStartedMsg struct{ tor *tor.Tor }
type onionCreatedMsg struct{ onion *tor.OnionService }
type incomingConnectionMsg struct {
	conn           net.Conn
	sess           *protocol.SessionConn
	peerAddress    string
	sasCode        string
	hexFingerprint string
	peerPubB64     string
}
type connectedMsg struct {
	conn           net.Conn
	sess           *protocol.SessionConn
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
	fileOffer    *protocol.FileOfferPayload
	fileResponse *bool
	fileChunk    []byte
}
type chatStream struct {
	ch <-chan chatMsg
}
type circuitSnapshotMsg struct {
	lines []string
}
type captureCheckMsg struct {
	detected []string
}
type autoLockTickMsg struct{}
type roomDialedMsg struct {
	conn           net.Conn
	sess           *protocol.SessionConn
	peerAddress    string
	hostPub        ed25519.PublicKey
	sasCode        string
	hexFingerprint string
	peerPubB64     string
	knockRequired  bool
	maxPeers       int
}
type roomJoinedMsg struct {
	client *room.Client
	roster []room.Member
}
type roomHubEventMsg struct {
	ev room.HubEvent
	ok bool
}
type roomClientEventMsg struct {
	ev room.ClientEvent
	ok bool
}

type uiModel struct {
	state AppState

	// Cryptography & Network
	isServer             bool
	rootKey              []byte // 32B vault root key (RAM only; nil in --burner-mode)
	vaultIdentity        ed25519.PrivateKey
	myIdentity           ed25519.PrivateKey
	sessionBurner        bool // true when current session overrides myIdentity with a throwaway RAM-only keypair
	t                    *tor.Tor
	onion                *tor.OnionService
	gate                 *onionGate
	conn                 net.Conn
	sess                 *protocol.SessionConn
	peerAddress          string
	peerNick             string // nickname if peer is a saved contact
	peerPubB64           string // base64 Ed25519 pubkey from current session handshake
	peerVerified         bool   // whether current peer identity is verified against pinned pubkey
	keyMismatchDetected  bool   // true if peer pubkey differs from pinned contact key
	sasCode              string // 4-token NATO SAS (e.g. ALPHA - BRAVO - 7 - FOXTROT)
	hexFingerprint       string // 16-char hex fingerprint (e.g. 4A8F-9C12-...)
	showSASModal          bool // true when interactive SAS modal overlay is active
	sasPromptSaveContact  bool // true when prompting for nickname after SAS confirmation
	sasNickInput          textinput.Model
	sasTargetAddress      string // non-empty when verifying a specific room member
	sasTargetPubB64       string
	sasTargetLabel        string
	sasTargetIsIdentityFP bool // true when displaying VEIL-ID-FP-v1 (guest-to-guest) instead of pairwise ECDH SAS
	chatSub               chatStream

	// Ephemeral Group Room & Lobby State
	roomMode          bool
	roomIsHost        bool
	roomMaxPeers      int
	roomOptFocus      int // Host Room Options focus row: 0=toggles, 1=max peers, 2=passcode
	roomPassInput     textinput.Model
	roomPassBuf       []byte
	roomKnockRequired bool
	roomKnockErr      string
	roomHostPub       ed25519.PublicKey
	roomHostSASCode   string
	roomHostHexFP     string
	roomHub           *room.Hub
	roomClient        *room.Client
	roomRoster        []room.Member
	roomPendingCount  int
	roomLocked        bool

	// Contacts
	contacts          map[string]vault.Contact // name → Contact
	joinFocusList     bool                     // true = navigating contacts, false = typing address
	joinSavingContact bool
	joinNickInput     textinput.Model
	joinStatusMsg     string

	// Passphrase state
	passphraseInput       textinput.Model
	curtainPassInput      textinput.Model
	curtainErr            string
	curtainFailedAttempts int
	confirmMode           bool
	tempPassBuf        []byte
	passphraseErr      string
	changePassStep     int
	changePassCurBuf   []byte
	changePassNewBuf   []byte
	changePassFromMenu bool
	menuStatusMsg      string

	// Flags & Configuration
	burnerMode       bool
	autoAccept       bool
	autoLockAfter    time.Duration
	lastActivityAt   time.Time
	bellEnabled      bool
	quietMode        bool
	copyStatusMsg    string
	supportStatusMsg string
	nextState        AppState // State to transition to after splash screen is dismissed
	splashPulseOn    bool     // Toggles the subtle pulse on the splash screen prompt
	nukePending      bool     // Triggers concurrent skull + disk shred sequence after Bubble Tea exits
	nukePreSteps     []string // Pre-shred steps already completed synchronously inside Update()

	// Interactive Session Options Modal (Host / Join pre-launch flags)
	optCursor     int // 0=Verbose (-v), 1=Auto-Accept, 2=Burner
	optVerbose    bool
	optAutoAccept bool
	optBurner     bool

	// Interactive Feedback Wizard (Main Menu -> Feedback)
	feedbackStep         int
	feedbackCat          FeedbackCategory
	feedbackFocus        int
	feedbackTitleInput   textinput.Model
	feedbackBodyInput    textarea.Model
	feedbackIncludeEnv   bool
	feedbackErr          string
	feedbackStatusMsg    string
	feedbackConfirmURL   string
	feedbackConfirmLabel string

	// File transfer state
	pendingOffer    *protocol.FileOfferPayload
	sendingFilePath string
	activeTransfer  *TransferState
	progressSub     chan fileProgressMsg

	// UI Components
	list            list.Model
	contactsList    list.Model
	spinner         spinner.Model
	textinput       textinput.Model
	viewport        viewport.Model
	licenseViewport viewport.Model
	supportViewport viewport.Model
	textarea        textarea.Model
	loadingMsg   string
	fatalError   string
	messages     []string
	msgMeta      []chatBoxMeta
	windowWidth  int
	windowHeight int

	// Diagnostics Drawer (-v / Ctrl+L) & 3-Box Focus
	showVerboseDrawer bool
	showChatBanner    bool
	privacyCurtain    bool
	chatBannerLines   []string
	chatFocus         ChatFocus
	chatAutoTail      bool
	verboseAutoTail   bool
	verboseViewport   viewport.Model
	verboseDummyTx    uint64
	verboseDummyRx    uint64
}

// buildMainMenuList constructs the compact Veil Purple Main Menu selector.
func buildMainMenuList(burner bool, w int) list.Model {
	items := []list.Item{
		menuItem("Host a Chat (Listen)"),
		menuItem("Host a Room (Lobby)"),
		menuItem("Join a Chat (Connect)"),
	}
	if !burner {
		items = append(items, menuItem("Change Master Passphrase"))
	}
	items = append(items, menuItem("License"), menuItem("Feedback"), menuItem("Support Veil"))
	menuDelegate := list.NewDefaultDelegate()
	menuDelegate.ShowDescription = false
	menuDelegate.SetSpacing(0)
	menuDelegate.Styles.SelectedTitle = menuDelegate.Styles.SelectedTitle.
		Foreground(lipgloss.Color("#FFFDF5")).
		BorderLeftForeground(lipgloss.Color("#6124DF")).
		Bold(true)
	l := list.New(items, menuDelegate, max(20, w), len(items))
	l.SetShowTitle(false)
	l.SetShowStatusBar(false)
	l.SetFilteringEnabled(false)
	l.SetShowHelp(false)
	l.SetShowPagination(false)
	return l
}

func initialModel(contacts map[string]vault.Contact, burner bool) uiModel {
	l := buildMainMenuList(burner, 52)

	// Contacts list (pre-initialized as empty so WindowSizeMsg never hits a zero-value model)
	cl := buildContactsList(nil, 56, 4, false)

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

	// Privacy Curtain Unlock Input
	cpi := textinput.New()
	cpi.Placeholder = "Master passphrase"
	cpi.EchoMode = textinput.EchoPassword
	cpi.EchoCharacter = '*'
	cpi.Width = 40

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
	lvp := viewport.New(76, 18)
	svp := viewport.New(76, 18)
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

	// Feedback Wizard Inputs
	fti := textinput.New()
	fti.Placeholder = "Short summary..."
	fti.CharLimit = 120
	fti.Width = 52

	fbi := textarea.New()
	fbi.Placeholder = "Describe what happened, steps to reproduce, or your idea..."
	fbi.Prompt = ""
	fbi.CharLimit = 4000
	fbi.SetHeight(3)
	fbi.SetWidth(56)
	fbi.ShowLineNumbers = false
	fbi.FocusedStyle.CursorLine = lipgloss.NewStyle()

	// Room Passcode Input (used in Host Room Options and Guest StateRoomKnock)
	rpi := textinput.New()
	rpi.Placeholder = "Optional passcode (leave blank for open lobby)..."
	rpi.EchoMode = textinput.EchoPassword
	rpi.EchoCharacter = '*'
	rpi.CharLimit = 128
	rpi.Width = 48

	return uiModel{
		state:              StateMainMenu,
		nextState:          StateMainMenu,
		burnerMode:         burner,
		autoLockAfter:      DefaultAutoLockDuration,
		bellEnabled:        true,
		lastActivityAt:     nowFunc(),
		splashPulseOn:      true,
		contacts:           contacts,
		passphraseInput:    pi,
		curtainPassInput:   cpi,
		roomMaxPeers:       room.DefaultMaxPeers,
		roomPassInput:      rpi,
		list:               l,
		contactsList:       cl,
		spinner:            s,
		textinput:          ti,
		joinNickInput:      ni,
		sasNickInput:       sni,
		feedbackTitleInput: fti,
		feedbackBodyInput:  fbi,
		feedbackIncludeEnv: true,
		textarea:        ta,
		viewport:        vp,
		licenseViewport: lvp,
		supportViewport: svp,
		verboseViewport: vvp,
		chatFocus:       FocusInput,
		chatAutoTail:    true,
		verboseAutoTail: true,
		messages:        []string{},
		windowWidth:     80,
		windowHeight:    24,
	}
}

// buildContactsList creates a compact Veil-styled list.Model from the current contacts map.
func buildContactsList(contacts map[string]vault.Contact, w, h int, paginate bool) list.Model {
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

	delegate := list.NewDefaultDelegate()
	delegate.SetSpacing(0)
	delegate.Styles.SelectedTitle = delegate.Styles.SelectedTitle.
		Foreground(lipgloss.Color("#FFFDF5")).
		BorderLeftForeground(lipgloss.Color("#6124DF")).
		Bold(true)
	delegate.Styles.SelectedDesc = delegate.Styles.SelectedDesc.
		Foreground(lipgloss.Color("245")).
		BorderLeftForeground(lipgloss.Color("#6124DF"))

	cl := list.New(items, delegate, max(16, w), max(2, h))
	cl.SetShowTitle(false)
	cl.SetShowStatusBar(false)
	cl.SetFilteringEnabled(false)
	cl.SetShowHelp(false)
	cl.SetShowPagination(paginate)
	return cl
}

func splashPulseCmd() tea.Cmd {
	return tea.Tick(splashPulseInterval, func(time.Time) tea.Msg {
		return splashPulseTickMsg{}
	})
}

// shouldShowSplash reports whether Veil should launch on the interactive standby splash screen.
// Targeted CLI modes (--listen, --room, --connect, --change-passphrase) and --quiet bypass the splash.
func shouldShowSplash(cfg Config) bool {
	return !cfg.Quiet && !cfg.Listen && !cfg.RoomMode && cfg.Connect == "" && !cfg.ChangePass
}

func (m uiModel) Init() tea.Cmd {
	if m.state == StateSplash {
		return splashPulseCmd()
	}
	if m.state == StateLoading {
		return tea.Batch(m.spinner.Tick, startTorCmd(m.isServer))
	}
	if m.state == StateCreatePassphrase || m.state == StateEnterPassphrase || m.state == StateChangePassphrase {
		return textinput.Blink
	}
	return nil
}

// Run configures the initial TUI state from CLI flags and runs the Bubble Tea program.
func Run(cfg Config) error {
	// Contacts are loaded after vault.key is unlocked (empty in --burner-mode).
	m := initialModel(map[string]vault.Contact{}, cfg.BurnerMode)
	m.autoAccept = cfg.AutoAccept
	m.autoLockAfter = cfg.AutoLock
	m.quietMode = cfg.Quiet
	m.showVerboseDrawer = cfg.Verbose
	if m.showVerboseDrawer {
		m.syncVerboseViewport()
	}

	// Determine destination state
	destState := StateMainMenu
	if cfg.RoomMode {
		m.isServer = true
		m.roomMode = true
		m.roomIsHost = true
		m.roomMaxPeers = room.ClampMaxPeers(cfg.MaxPeers)
		destState = StateLoading
		m.loadingMsg = "Starting Tor daemon (may take 30-60s)..."
	} else if cfg.Listen {
		m.isServer = true
		destState = StateLoading
		m.loadingMsg = "Starting Tor daemon (may take 30-60s)..."
	} else if cfg.Connect != "" {
		if strings.HasPrefix(cfg.Connect, "-") {
			return errors.New("--connect requires a target .onion address (e.g. veil --auto-accept --connect <address>)")
		}
		m.isServer = false
		m.peerAddress = strings.TrimSuffix(cfg.Connect, ".onion")
		destState = StateLoading
		m.loadingMsg = "Starting Tor daemon (may take 30-60s)..."
	}

	if cfg.BurnerMode {
		m.burnerMode = true
		_, privKey, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return fmt.Errorf("failed to generate burner keypair: %w", err)
		}
		m.myIdentity = privKey
		if !cfg.Listen && !cfg.RoomMode && cfg.Connect == "" {
			destState = StateMainMenu
		}
	} else if cfg.ChangePass {
		if _, err := os.Stat(vault.VaultKeyPath()); os.IsNotExist(err) {
			if vault.HasLegacyPreEnvelopeFiles() {
				return vault.ErrLegacyVaultDetected
			}
			return errors.New("no vault.key found. Run Veil normally to initialize one first")
		}
		destState = StateChangePassphrase
		m.changePassFromMenu = false
		m.changePassStep = 0
		m.passphraseInput.Placeholder = "Current Passphrase"
	} else {
		if _, err := os.Stat(vault.VaultKeyPath()); os.IsNotExist(err) {
			if vault.HasLegacyPreEnvelopeFiles() {
				return vault.ErrLegacyVaultDetected
			}
			destState = StateCreatePassphrase
		} else {
			destState = StateEnterPassphrase
		}
	}

	// Apply interactive standby splash unless suppressed by --quiet or targeted CLI modes.
	if shouldShowSplash(cfg) {
		m.state = StateSplash
		m.nextState = destState
		m.splashPulseOn = true
	} else {
		m.state = destState
	}

	m.recalcLayout()
	if m.showVerboseDrawer {
		m.syncVerboseViewport()
	}

	p := tea.NewProgram(m, tea.WithAltScreen())
	diag.AttachProgram(p)
	finalModel, err := p.Run()
	diag.DetachProgram()
	if fm, ok := finalModel.(uiModel); ok && fm.nukePending {
		runNukeSequence(fm.nukePreSteps)
		return nil
	}
	return err
}
