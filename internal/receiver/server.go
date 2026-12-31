package receiver

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf16"

	"stathop/internal/applog"
	"stathop/internal/imagestore"
	"stathop/internal/locale"
	"stathop/internal/localnet"
	"stathop/internal/market"
	"stathop/internal/overview"
	ui "stathop/internal/receiver/web"
	"stathop/internal/translation"
)

const (
	PairingLifetime    = 2 * time.Minute
	pairingBytes       = 16
	sessionBytes       = 24
	maxTextUnits       = 2000
	MaxDeviceNameUnits = 40
)

var (
	ErrInvalidDeviceName = errors.New("invalid device name")
	ErrDeviceNotFound    = errors.New("device not found")
)

type Delivery string

const (
	Sent                            Delivery = "sent"
	NoFocus                         Delivery = "no_focus"
	Blocked                         Delivery = "blocked"
	Uncertain                       Delivery = "uncertain"
	TranslationFailed               Delivery = "translation_failed"
	TranslationReady                Delivery = "translation_ready"
	Processing                      Delivery = "processing"
	FormattedTranslationUnavailable Delivery = "formatted_translation_unavailable"
)

type FocusGuard struct {
	Matches func(context.Context) bool
	Release func()
}

type SendOptions struct {
	SiteTLS             *SiteTLS
	PrivateTLS          bool
	Tailnet             bool // the address belongs to Tailscale
	LANHost             string
	Port                uint16
	Remembered          *RememberedPhones
	RememberedInterface string
	ReceivePolicy       func() imagestore.Policy
	ProtectDocument     func(path, name string) error
	SelectedOutput      func() translation.Language
	DisplayOutput       func() translation.Language
	TranslationStatus   func() translation.OutputStatus
	CaptureFocus        func(context.Context) FocusGuard
	TrackInsertion      func(string) (Delivery, *InsertionEditor)
	PasteFormatted      func(string) Delivery
	CopyText            func(string) FileResult
	Images              ImageOptions
	Documents           DocumentOptions
	ReceivedFile        func(path string, device Device, size int64)
	CaptureScanText     func(context.Context) PasteScanText
	FilePicker          FilePickerOptions
	Trackpad            TrackpadOptions
	Screen              ScreenOptions
	Media               MediaOptions
	RemoteLAN           netip.Prefix
	OutboundFiles       bool
	Dashboard           func() overview.PhoneDashboard
	Calendar            CalendarOptions
	Market              *market.Service
	Appearance          func() ui.Appearance
	// ConfirmPairing asks a new phone for the number passed to PairingCode.
	ConfirmPairing func() bool
	PairingCode    func(*Server, PairingCode)
	// Log receives connection and delivery results without their content.
	Log *slog.Logger
}

type receipt struct {
	sequence uint64
	digest   [sha256.Size]byte
	result   Delivery
}

type pendingTranslation struct {
	digest [sha256.Size]byte
	text   string
}

type Device struct {
	ID      uint64
	Label   string
	LabelEN string `json:",omitempty"`
}

func (d Device) Name(english bool) string {
	if english && d.LabelEN != "" {
		return d.LabelEN
	}
	return d.Label
}

type sendState struct {
	last    receipt
	pending *pendingTranslation
}

type phoneSession struct {
	layout            *overview.DashboardLayoutVersion
	receivedBytes     int64
	access            Access
	expires, lastSeen time.Time
	expiryTimer       *time.Timer
	device            Device
	rememberedKey     string
	sendState
	share         *shareSession
	image         fileState
	document      fileState
	scanText      fileState
	media         mediaState
	controlPaused bool
	controlUntil  time.Time
	previewing    bool // guarded by the server mutex
	trackpadIdle  bool // guarded by the trackpad mutex
	disconnected  bool
	inboxVersion  uint64
	inboxChanged  chan struct{}
}

type Server struct {
	partials  map[partialKey]*partialFile
	trustRoot []byte
	address   string
	numeric   string
	origin    string
	name      string
	http      *http.Server
	mux       *http.ServeMux
	deliver   func(string) Delivery
	paired    func(*Server, time.Time)
	options   SendOptions
	translate func(context.Context, translation.Language, string) (string, error)
	preview   func(context.Context, translation.Language, translation.Language, string) (string, error)

	mu           sync.Mutex
	closed       bool
	code         string
	typed        string // digits that stand for code on a phone that cannot scan
	typedTries   int
	confirming   *pendingPairing
	pairAccess   Access
	pairLifetime time.Duration
	deadline     time.Time
	lastDeviceID uint64
	phoneLatency phoneLatencyProbe
	sessions     map[string]*phoneSession
	shares       map[string]*phoneSession
	lasting      map[string]*phoneSession // senders with a lasting code, by the key of the phone
	proofs       map[string]rememberProof
	pausedPhones map[string]bool
	recent       *recentInsertion
	fileUploads  int
	textPreviews int
	imageDecode  sync.Mutex
	trackpad     trackpadState
	screen       screenState
	outbound     outboundState
}

//go:embed web/index.html
var phonePage []byte

//go:embed web/phone.css
var phoneStyle []byte

//go:embed web/phone.js
var phoneScript []byte

//go:embed web/vendor/tweetnacl-1.0.3/nacl-fast.min.js
var signingScript []byte

//go:embed web/remember-phone.js
var rememberPhoneScript []byte

//go:embed web/old-browser.js
var oldBrowserScript []byte

//go:embed web/vocabulary.js
var vocabularyScript []byte

//go:embed web/cleanup.js
var cleanupScript []byte

//go:embed web/quickedit.js
var quickEditScript []byte

//go:embed web/quickedit-ui.js
var quickEditUIScript []byte

//go:embed web/images.js
var imagesScript []byte

//go:embed web/vendor/js-sha256-0.11.1/sha256.js
var fileSHA256Script []byte

//go:embed web/scanner.js
var scannerScript []byte

//go:embed web/scanner-worker.js
var scannerWorker []byte

//go:embed web/vendor/pdf-lib-1.17.1/pdf-lib.min.js
var scannerPDFLibrary []byte

//go:embed web/inbox.js
var inboxScript []byte

//go:embed web/trackpad.js
var trackpadScript []byte

//go:embed web/screen.js
var screenScript []byte

//go:embed web/screen.css
var screenStyle []byte

//go:embed web/media.js
var mediaScript []byte

//go:embed web/phone-navigation.js
var phoneNavigationScript []byte

//go:embed web/screen-awake.js
var screenAwakeScript []byte

//go:embed web/screen-awake.mp4
var screenAwakeVideo []byte

func Listen(ip netip.Addr, name string, deliver func(string) Delivery, paired func(*Server, time.Time), options SendOptions) (*Server, error) {
	if !ip.Is4() || (!ip.IsPrivate() && !ip.IsLoopback() && !(options.Tailnet && localnet.Tailnet.Contains(ip))) {
		return nil, errors.New("listener requires a private IPv4 address")
	}
	if site := options.SiteTLS; site != nil {
		cert, err := site.keyPair(nil)
		if err != nil {
			return nil, err
		}
		return listenReceiver(ip, site.Host, &cert, nil, name, deliver, paired, options)
	}
	if options.PrivateTLS {
		cert, root, err := loadLANIdentity(ip)
		if err != nil {
			return nil, err
		}
		return listenReceiver(ip, ip.String(), &cert, root, name, deliver, paired, options)
	}
	host := options.LANHost
	if host == "" {
		host = ip.String()
	}
	return listenReceiver(ip, host, nil, nil, name, deliver, paired, options)
}

func listenReceiver(ip netip.Addr, host string, cert *tls.Certificate, root []byte, name string, deliver func(string) Delivery, paired func(*Server, time.Time), options SendOptions) (*Server, error) {
	listener, err := net.Listen("tcp4", net.JoinHostPort(ip.String(), strconv.Itoa(int(options.Port))))
	if err != nil {
		return nil, err
	}
	port := strconv.Itoa(listener.Addr().(*net.TCPAddr).Port)
	address := net.JoinHostPort(host, port)
	server := newServer(address, name, deliver, paired)
	server.options = options
	server.trustRoot = root
	server.http = &http.Server{
		Handler:           server,
		ReadHeaderTimeout: 3 * time.Second,
		ReadTimeout:       6 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       30 * time.Second,
		MaxHeaderBytes:    8 << 10,
	}
	if cert != nil {
		server.origin = "https://" + address
		server.http.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{*cert}}
		go server.http.ServeTLS(listener, "", "")
	} else {
		if host != ip.String() {
			server.numeric = net.JoinHostPort(ip.String(), port)
		}
		go server.http.Serve(listener)
	}
	return server, nil
}

func newServer(address, name string, deliver func(string) Delivery, paired func(*Server, time.Time)) *Server {
	server := &Server{
		address:   address,
		origin:    "http://" + address,
		name:      name,
		deliver:   deliver,
		paired:    paired,
		translate: translation.Translate,
		preview:   translation.Preview,
		mux:       http.NewServeMux(),
		sessions:  make(map[string]*phoneSession),
		shares:    make(map[string]*phoneSession),
		lasting:   make(map[string]*phoneSession),
	}
	server.mux.HandleFunc("GET /{$}", asset("text/html; charset=utf-8", []byte(ui.Released(string(phonePage)))))
	server.mux.HandleFunc("GET /phone.css", asset("text/css; charset=utf-8", phoneStyle))
	server.mux.HandleFunc("GET /phone.js", asset("text/javascript; charset=utf-8", phoneScript))
	server.mux.HandleFunc("GET /phone-signing.js", asset("text/javascript; charset=utf-8", signingScript))
	server.mux.HandleFunc("GET /remember-phone.js", asset("text/javascript; charset=utf-8", rememberPhoneScript))
	server.mux.HandleFunc("GET /old-browser.js", asset("text/javascript; charset=utf-8", oldBrowserScript))
	server.mux.HandleFunc("GET /vocabulary.js", asset("text/javascript; charset=utf-8", vocabularyScript))
	server.mux.HandleFunc("GET /cleanup.js", asset("text/javascript; charset=utf-8", cleanupScript))
	server.mux.HandleFunc("GET /quickedit.js", asset("text/javascript; charset=utf-8", quickEditScript))
	server.mux.HandleFunc("GET /quickedit-ui.js", asset("text/javascript; charset=utf-8", quickEditUIScript))
	server.mux.HandleFunc("GET /images.js", asset("text/javascript; charset=utf-8", imagesScript))
	server.mux.HandleFunc("GET /file-sha256.js", asset("text/javascript; charset=utf-8", fileSHA256Script))
	server.mux.HandleFunc("GET /scanner.js", asset("text/javascript; charset=utf-8", scannerScript))
	server.mux.HandleFunc("GET /scanner-worker.js", asset("text/javascript; charset=utf-8", scannerWorker))
	server.mux.HandleFunc("GET /scanner-pdf.js", asset("text/javascript; charset=utf-8", scannerPDFLibrary))
	registerScannerOCR(server.mux)
	server.mux.HandleFunc("GET /inbox.js", asset("text/javascript; charset=utf-8", inboxScript))
	server.mux.HandleFunc("GET /trackpad.js", asset("text/javascript; charset=utf-8", trackpadScript))
	server.mux.HandleFunc("GET /screen.js", asset("text/javascript; charset=utf-8", screenScript))
	server.mux.HandleFunc("GET /screen.css", asset("text/css; charset=utf-8", screenStyle))
	server.mux.HandleFunc("GET /media.js", asset("text/javascript; charset=utf-8", mediaScript))
	server.mux.HandleFunc("GET /phone-navigation.js", asset("text/javascript; charset=utf-8", phoneNavigationScript))
	server.mux.HandleFunc("GET /screen-awake.js", asset("text/javascript; charset=utf-8", screenAwakeScript))
	server.mux.HandleFunc("GET /screen-awake.mp4", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "video/mp4")
		http.ServeContent(w, r, "screen-awake.mp4", time.Time{}, bytes.NewReader(screenAwakeVideo))
	})
	server.mux.HandleFunc("GET /language.js", locale.ServeScript)
	server.mux.HandleFunc("GET /api/address", server.addresses)
	server.mux.HandleFunc("POST /api/pair", server.pair)
	server.mux.HandleFunc("POST /api/remember/challenge", server.rememberChallenge)
	server.mux.HandleFunc("POST /api/remember/connect", server.rememberConnect)
	server.mux.HandleFunc("GET /api/session", server.session)
	server.mux.HandleFunc("POST /api/session/latency", server.phoneLatencyReply)
	server.registerDashboard()
	server.mux.HandleFunc("POST /api/send", server.send)
	server.mux.HandleFunc("POST /api/text/preview", server.previewText)
	server.mux.HandleFunc("POST /api/trackpad/start", server.startTrackpad)
	server.mux.HandleFunc("POST /api/trackpad/events", server.trackpadEvents)
	server.mux.HandleFunc("POST /api/trackpad/stop", server.stopTrackpad)
	server.mux.HandleFunc("POST /api/screen/start", server.startScreen)
	server.mux.HandleFunc("POST /api/screen/pictures", server.screenPictures)
	server.mux.HandleFunc("POST /api/screen/input", server.screenInput)
	server.mux.HandleFunc("POST /api/screen/stop", server.stopScreen)
	server.mux.HandleFunc("GET /api/media/cover", server.mediaCover)
	server.mux.HandleFunc("GET /api/media/capture/{sequence}", server.mediaCapture)
	server.mux.HandleFunc("GET /api/media", server.mediaInfo)
	server.mux.HandleFunc("GET /api/media/running", server.mediaRunning)
	server.mux.HandleFunc("POST /api/media/actions", server.mediaAction)
	server.mux.HandleFunc("GET /api/media/actions/{sequence}", server.mediaActionStatus)
	server.mux.HandleFunc("GET /api/media/apps/{id}/icon", server.mediaAppIcon)
	server.registerFileRoutes()
	server.mux.HandleFunc("GET /api/inbox", server.listInbox)
	server.mux.HandleFunc("DELETE /api/inbox/{id}", server.dismissInboxFile)
	server.mux.HandleFunc("POST /api/inbox/{id}/receipt", server.inboxReceipt)
	server.mux.HandleFunc("GET /api/inbox/{id}/preview/{grant}", server.inboxPreview)
	server.mux.HandleFunc("GET /api/inbox/{id}/download/{grant}", server.downloadInboxFile)
	server.mux.HandleFunc("GET /api/recent", server.recentText)
	server.mux.HandleFunc("POST /api/recent/edit", server.editRecent)
	server.mux.HandleFunc("POST /api/share/link", server.makeShareLink)
	server.mux.HandleFunc("GET /api/share", server.shareInfo)
	server.mux.HandleFunc("POST /api/share", server.shareText)
	server.mux.HandleFunc("POST /api/share/dictation", server.shareDictation)
	return server
}

func (s *Server) log() *slog.Logger {
	if s.options.Log == nil {
		return applog.Discard
	}
	return s.options.Log
}

func (s *Server) NewPairing() (url string, expires time.Time) {
	rights := DefaultAccess
	if !s.options.OutboundFiles {
		rights &^= ReceiveFiles
	}
	if !s.options.Trackpad.available() {
		rights &^= UsePointer
	}
	if !s.options.Media.available() {
		rights &^= UseMedia | OpenApps
	}
	return s.NewPairingFor(rights, SessionLifetime)
}

func (s *Server) NewPairingFor(rights Access, lifetime time.Duration) (url string, expires time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || rights&^FullAccess != 0 || lifetime <= 0 || lifetime > 24*time.Hour {
		return "", time.Time{}
	}
	s.pairAccess, s.pairLifetime = rights, lifetime
	s.endConfirmLocked()
	var random [pairingBytes]byte
	rand.Read(random[:])
	s.code = base64.RawURLEncoding.EncodeToString(random[:])
	s.deadline = time.Now().Add(PairingLifetime)
	s.typed, s.typedTries = sixDigits(), typedTries
	// Put the code in the fragment so the initial page request doesn't carry it.
	return s.direct() + "/#" + s.code, s.deadline
}

// direct is the address in the QR code. Android 11 and older cannot look up a
// .local name, so the code opens the IP address. The page then moves to the
// name on phones that can, because a bookmark of the name survives a new IP.
func (s *Server) direct() string {
	if s.numeric != "" {
		return "http://" + s.numeric
	}
	return s.origin
}

// addresses tells the page at one address of this PC about the other one. The
// page at the IP address also reads it through the name, to learn whether the
// phone can use the name and reaches the same PC there.
func (s *Server) addresses(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"name": s.origin, "direct": s.direct()})
}

func (s *Server) CancelPairing() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.code = ""
	s.endConfirmLocked()
}

func (s *Server) Origin() string { return s.origin }

func (s *Server) HasDevices() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.sessions) != 0
}

func (s *Server) Devices() []Device {
	s.mu.Lock()
	defer s.mu.Unlock()
	devices := make([]Device, 0, len(s.sessions))
	for _, session := range s.sessions {
		devices = append(devices, session.device)
	}
	slices.SortFunc(devices, func(a, b Device) int { return cmp.Compare(a.ID, b.ID) })
	return devices
}

func (s *Server) RenameDevice(id uint64, name string) error {
	name = strings.TrimSpace(name)
	if name == "" || len(utf16.Encode([]rune(name))) > MaxDeviceNameUnits ||
		strings.ContainsAny(name, "\u2028\u2029") || strings.IndexFunc(name, unicode.IsControl) != -1 {
		return ErrInvalidDeviceName
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, session := range s.sessions {
		if session.device.ID == id {
			if session.rememberedKey != "" {
				if err := s.options.Remembered.rename(session.rememberedKey, name); err != nil {
					return err
				}
			}
			session.device.Label = name
			session.device.LabelEN = ""
			return nil
		}
	}
	return ErrDeviceNotFound
}

func (s *Server) Disconnect(id uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for token, session := range s.sessions {
		if session.device.ID == id {
			if session.rememberedKey != "" {
				if s.pausedPhones == nil {
					s.pausedPhones = make(map[string]bool)
				}
				s.pausedPhones[session.rememberedKey] = true
				s.clearRememberProofs(session.rememberedKey)
				s.endLastingShareLocked(session.rememberedKey)
			}
			s.revokeLocked(token, session)
			return
		}
	}
}

// RevokeAll ends every session, forgets every remembered phone and cancels the
// current QR code. When the list cannot be saved, phones still lose access
// until the receiver restarts.
func (s *Server) RevokeAll() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.code = ""
	s.endConfirmLocked()
	var err error
	if store := s.options.Remembered; store != nil {
		err = store.ForgetAll()
	}
	clear(s.pausedPhones)
	clear(s.proofs)
	for key := range s.lasting {
		s.endLastingShareLocked(key)
	}
	for token, phone := range s.sessions {
		s.revokeLocked(token, phone)
	}
	return err
}

func (s *Server) Close() {
	s.mu.Lock()
	s.closed = true
	s.code = ""
	s.endConfirmLocked()
	s.releaseTrackpad(nil)
	s.endScreen(nil, screenStopped)
	for token, session := range s.sessions {
		s.revokeLocked(token, session)
	}
	for key := range s.lasting {
		s.endLastingShareLocked(key)
	}
	clear(s.sessions)
	clear(s.shares)
	clear(s.proofs)
	clear(s.pausedPhones)
	s.recent = nil
	s.mu.Unlock()
	if s.http != nil {
		s.http.Close()
	}
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "same-origin")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	connect := "'self'"
	if s.numeric != "" && r.Host == s.numeric {
		connect += " " + s.origin
	}
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; font-src 'self'; img-src 'self' blob:; media-src 'self'; connect-src "+connect+"; manifest-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	origin := s.origin
	if s.numeric != "" && r.Host == s.numeric {
		origin = "http://" + s.numeric
	} else if r.Host != s.address {
		http.Error(w, "Unexpected host", http.StatusMisdirectedRequest)
		return
	}
	from := r.Header.Get("Origin")
	if s.numeric != "" && from == s.direct() && r.Method == http.MethodGet && r.URL.Path == "/api/address" {
		w.Header().Set("Access-Control-Allow-Origin", from)
	} else if from != "" && from != origin {
		http.Error(w, "Unexpected origin", http.StatusForbidden)
		return
	}
	s.mux.ServeHTTP(w, r)
}

type sessionInfo struct {
	Name         string `json:"name"`
	Device       string `json:"device"`
	Next         uint64 `json:"next"`
	DeviceEN     string `json:"deviceEn,omitempty"`
	Token        string `json:"token,omitempty"`
	Remembered   bool   `json:"remembered,omitempty"`
	LatencyProbe uint64 `json:"latencyProbe,omitempty"`
}

type sendInfo struct {
	Result Delivery `json:"result"`
	Next   uint64   `json:"next"`
}

type errorInfo struct {
	Error string `json:"error"`
}

func (s *Server) pair(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Code        string `json:"code"`
		Token       string `json:"token"`
		RememberKey string `json:"rememberKey,omitempty"`
		Confirm     string `json:"confirm,omitempty"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	decoded, err := base64.RawURLEncoding.Strict().DecodeString(input.Token)
	if err != nil || len(decoded) != sessionBytes || len(input.Token) != base64.RawURLEncoding.EncodedLen(sessionBytes) {
		writeJSON(w, http.StatusBadRequest, errorInfo{"invalid_request"})
		return
	}
	if input.RememberKey != "" {
		if _, valid := rememberedPublicKey(input.RememberKey); !valid {
			writeJSON(w, http.StatusBadRequest, errorInfo{"invalid_request"})
			return
		}
	}
	s.mu.Lock()
	if len(input.Code) == typedDigits {
		code, status, answer := s.typedPairingLocked(input.Code, input.Token)
		if status != 0 {
			s.mu.Unlock()
			writeJSON(w, status, answer)
			return
		}
		input.Code = code
	}
	if status, answer := s.confirmPairingLocked(input.Code, input.Token, r.UserAgent(), input.Confirm); status != 0 {
		s.mu.Unlock()
		writeJSON(w, status, answer)
		return
	}
	token, expires, ok := s.claimPairingLocked(input.Code, input.Token, r.UserAgent(), input.RememberKey)
	s.mu.Unlock()
	if !ok {
		s.log().Warn("pairing refused", "reason", "expired or used code")
		writeJSON(w, http.StatusGone, errorInfo{"pair_expired"})
		return
	}
	if !expires.IsZero() && s.paired != nil {
		s.paired(s, expires)
	}
	s.sessionResponse(w, token, token != input.Token)
}

func (s *Server) claimPairingLocked(code, token, userAgent, rememberKey string) (sessionToken string, expires time.Time, ok bool) {
	switch {
	case s.closed:
		return "", time.Time{}, false
	case s.sessionLocked(token) != nil:
		return token, time.Time{}, true
	case !sameSecret(s.code, code) || !time.Now().Before(s.deadline):
		return "", time.Time{}, false
	}
	s.code = ""
	var remembered RememberedPhone
	if store := s.options.Remembered; store != nil && rememberKey != "" && (s.pairAccess != FilesOnly || store.has(rememberKey)) {
		if phone, err := store.remember(rememberKey, userAgent, s.options.RememberedInterface, s.pairAccess, s.pairLifetime); err == nil {
			remembered = phone
			delete(s.pausedPhones, rememberKey)
			s.clearRememberProofs(rememberKey)
			if oldToken, old := s.activeRememberedSession(rememberKey); old != nil {
				if old.access == s.pairAccess {
					return oldToken, s.deadline, true
				}
				s.revokeLocked(oldToken, old)
			}
		}
	}
	s.openSessionLocked(token, userAgent, s.pairAccess, s.pairLifetime, remembered)
	return token, s.deadline, true
}

func (s *Server) openSessionLocked(token, userAgent string, rights Access, lifetime time.Duration, remembered RememberedPhone) {
	s.lastDeviceID++
	now := time.Now()
	device := pairedDevice(userAgent, s.lastDeviceID)
	if remembered.Key != "" {
		device.Label, device.LabelEN = remembered.Label, remembered.LabelEN
	}
	phone := &phoneSession{
		layout: remembered.Layout,
		access: rights, expires: now.Add(lifetime), lastSeen: now,
		device:        device,
		rememberedKey: remembered.Key,
		inboxChanged:  make(chan struct{}),
	}
	s.sessions[token] = phone
	s.log().Info("session started", "device", device.ID, "platform", phonePlatform(userAgent), "access", rights.String(),
		"remembered", remembered.Key != "", "hours", int(lifetime/time.Hour))
	phone.expiryTimer = time.AfterFunc(lifetime, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.sessions[token] == phone {
			s.revokeLocked(token, phone)
		}
	})
}

func pairedDevice(userAgent string, id uint64) Device {
	suffix := " (" + strconv.FormatUint(id, 10) + ")"
	platform := phonePlatform(userAgent)
	if platform == "" {
		return Device{ID: id, Label: "Điện thoại" + suffix, LabelEN: "Phone" + suffix}
	}
	return Device{ID: id, Label: platform + suffix}
}

func phonePlatform(userAgent string) string {
	for _, platform := range []string{"iPhone", "iPad", "Android"} {
		if strings.Contains(userAgent, platform) {
			return platform
		}
	}
	return ""
}

func (s *Server) session(w http.ResponseWriter, r *http.Request) {
	s.sessionResponse(w, bearerToken(r), false)
}

func (s *Server) sessionResponse(w http.ResponseWriter, token string, includeToken bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	session := s.sessionLocked(token)
	if session == nil {
		writeJSON(w, http.StatusUnauthorized, errorInfo{"pair_required"})
		return
	}
	session.lastSeen = time.Now()
	info := sessionInfo{
		Name: s.name, Device: session.device.Label, DeviceEN: session.device.LabelEN,
		Next: session.last.sequence + 1, Remembered: session.rememberedKey != "",
	}
	if includeToken {
		info.Token = token
	}
	var output translation.Language
	if session.access.Has(UseInput) && s.options.DisplayOutput != nil {
		output = s.options.DisplayOutput()
	}
	info.LatencyProbe = s.phoneLatency.offer(session.device.ID, time.Now())
	writeJSON(w, http.StatusOK, struct {
		sessionInfo
		Output        translation.Language `json:"output,omitempty"`
		Input         bool                 `json:"input"`
		RecentEditing bool                 `json:"recentEditing"`
		FormattedText bool                 `json:"formattedText,omitempty"`
		TextClipboard bool                 `json:"textClipboard,omitempty"`
		TextInbox     bool                 `json:"textInbox,omitempty"`
		Translation   *translationCatalog  `json:"translation,omitempty"`
		Images        *fileCapabilities    `json:"images,omitempty"`
		Documents     *fileCapabilities    `json:"documents,omitempty"`
		ScanText      *fileCapabilities    `json:"scanText,omitempty"`
		Trackpad      bool                 `json:"trackpad"`
		Media         bool                 `json:"media,omitempty"`
		Inbox         bool                 `json:"inbox,omitempty"`
		Dashboard     bool                 `json:"dashboard,omitempty"`
		Screen        string               `json:"screen,omitempty"`
		Style         string               `json:"style"`
	}{
		sessionInfo:   info,
		Output:        output,
		Input:         session.access.Has(UseInput),
		RecentEditing: session.access.Has(UseInput),
		FormattedText: session.access.Has(UseInput) && s.options.PasteFormatted != nil,
		TextClipboard: s.canSendText(session, textClipboard),
		TextInbox:     s.canSendText(session, textInbox),
		Translation:   s.textCatalog(session),
		Images:        s.fileCapabilities(session, imageFile),
		Documents:     s.fileCapabilities(session, documentFile),
		ScanText:      s.fileCapabilities(session, scanTextFile),
		Trackpad:      s.options.Trackpad.available() && session.access.Has(UsePointer),
		Media:         s.options.Media.available() && session.access&(UseMedia|OpenApps) != 0,
		Inbox:         s.options.OutboundFiles && session.access.Has(ReceiveFiles),
		Dashboard:     s.options.Dashboard != nil && session.access.Has(ViewDashboard),
		Screen:        s.screenAccess(session),
		Style:         s.appearance().Version(),
	})
}

func (s *Server) send(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Sequence           uint64          `json:"sequence"`
		Text               string          `json:"text"`
		PreserveWhitespace bool            `json:"preserveWhitespace,omitempty"`
		Destination        textDestination `json:"destination,omitempty"`
		ExplicitText       bool            `json:"explicitText,omitempty"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	if input.Destination != textCursor && input.Destination != textClipboard && input.Destination != textInbox {
		writeJSON(w, http.StatusBadRequest, errorInfo{"invalid_destination"})
		return
	}
	normalized, ok := singleLine(input.Text)
	if input.Destination != textCursor {
		normalized, ok = formattedText(input.Text)
	} else if input.PreserveWhitespace {
		if s.options.PasteFormatted == nil {
			writeJSON(w, http.StatusBadRequest, errorInfo{"unsupported_format"})
			return
		}
		normalized, ok = formattedText(input.Text)
	}
	if !ok || input.Sequence == 0 {
		writeJSON(w, http.StatusBadRequest, errorInfo{"invalid_text"})
		return
	}

	result, status := s.submit(r.Context(), bearerToken(r), input.Sequence, normalized, input.PreserveWhitespace, input.Destination, input.ExplicitText)
	switch status {
	case http.StatusUnauthorized:
		writeJSON(w, status, errorInfo{"pair_required"})
	case http.StatusForbidden:
		writeJSON(w, status, errorInfo{"permission_denied"})
	case http.StatusRequestTimeout:
		writeJSON(w, status, errorInfo{"interrupted"})
	default:
		writeJSON(w, status, result)
	}
}

func (s *Server) submit(ctx context.Context, token string, sequence uint64, text string, formatted bool, destination textDestination, explicit bool) (sendInfo, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	session := s.sessionLocked(token)
	if session == nil {
		return sendInfo{}, http.StatusUnauthorized
	}
	if !s.canSendText(session, destination) {
		return sendInfo{}, http.StatusForbidden
	}
	digestText := text
	if destination != textCursor {
		digestText = "\x00" + string(destination) + "\x00" + text
	} else if formatted {
		digestText = "\x00formatted\x00" + text
	}
	if explicit {
		digestText = "\x00explicit\x00" + digestText
	}
	return s.submitLocked(ctx, session, &session.sendState, sequence, sha256.Sum256([]byte(digestText)), text, formatted, destination, explicit)
}

// The caller holds s.mu. The browser and the share action have separate receipts.
func (s *Server) submitLocked(ctx context.Context, session *phoneSession, state *sendState, sequence uint64, digest [sha256.Size]byte, text string, formatted bool, destination textDestination, explicit bool) (sendInfo, int) {
	next := state.last.sequence + 1
	switch {
	case sequence == state.last.sequence && digest == state.last.digest:
		return sendInfo{state.last.result, next}, http.StatusOK
	case sequence != next:
		return sendInfo{Uncertain, next}, http.StatusConflict
	case ctx.Err() != nil:
		return sendInfo{}, http.StatusRequestTimeout
	}

	if pending := state.pending; pending != nil {
		if pending.digest != digest {
			return sendInfo{Uncertain, next}, http.StatusConflict
		}
		if pending.text == "" {
			return sendInfo{Processing, next}, http.StatusOK
		}
		// A fresh tap confirms the destination for a translation held for review.
		return s.insert(state, sequence, digest, pending.text, formatted), http.StatusOK
	}

	if destination != textCursor {
		result := s.deliverText(session, destination, text)
		s.logText(string(result))
		state.last = receipt{sequence, digest, result}
		return sendInfo{result, sequence + 1}, http.StatusOK
	}
	if explicit {
		return s.insert(state, sequence, digest, text, formatted), http.StatusOK
	}

	target := translation.Original
	if s.options.SelectedOutput != nil {
		target = s.options.SelectedOutput()
	}
	if target == translation.Original {
		return s.insert(state, sequence, digest, text, formatted), http.StatusOK
	}
	if formatted {
		return sendInfo{FormattedTranslationUnavailable, next}, http.StatusOK
	}

	state.pending = &pendingTranslation{digest: digest}
	translated, focus, err := s.translateWithoutLock(ctx, target, text)
	if focus.Release != nil {
		defer focus.Release()
	}
	if s.closed || session.disconnected {
		return sendInfo{}, http.StatusUnauthorized
	}
	if !session.access.Has(UseInput) || !time.Now().Before(session.expires) {
		return sendInfo{}, http.StatusForbidden
	}
	translated, valid := singleLine(translated)
	if err != nil || !valid {
		state.pending = nil
		s.logText(string(TranslationFailed))
		return sendInfo{TranslationFailed, next}, http.StatusOK
	}
	state.pending.text = translated
	if ctx.Err() != nil || focus.Matches == nil || !focus.Matches(ctx) || ctx.Err() != nil {
		return sendInfo{TranslationReady, next}, http.StatusOK
	}
	return s.insert(state, sequence, digest, translated, false), http.StatusOK
}

// The caller holds s.mu. Reserve the send first, then allow other phones and
// desktop controls to run while the local translation service responds.
func (s *Server) translateWithoutLock(ctx context.Context, language translation.Language, text string) (string, FocusGuard, error) {
	s.mu.Unlock()
	defer s.mu.Lock()
	var focus FocusGuard
	if s.options.CaptureFocus != nil {
		focus = s.options.CaptureFocus(ctx)
	}
	translated, err := s.translate(ctx, language, text)
	return translated, focus, err
}

func (s *Server) logText(result string) {
	switch Delivery(result) {
	case Sent, textCopied, textSaved:
	default:
		s.log().Warn("text not confirmed", "result", result)
	}
}

// The caller holds s.mu, which also serializes typing across phones.
func (s *Server) insert(state *sendState, sequence uint64, digest [sha256.Size]byte, text string, formatted bool) sendInfo {
	state.pending = nil
	state.last = receipt{sequence, digest, Uncertain}
	if s.recent != nil {
		s.recent.editor = nil
	}
	var editor *InsertionEditor
	if formatted && strings.ContainsAny(text, "\n\t") {
		state.last.result = s.options.PasteFormatted(text)
	} else if s.options.TrackInsertion != nil {
		state.last.result, editor = s.options.TrackInsertion(text)
	} else {
		state.last.result = s.deliver(text)
	}
	s.logText(string(state.last.result))
	if state.last.result == Sent {
		s.recent = &recentInsertion{state: state, sequence: sequence, revision: 1, text: text, editor: editor}
	}
	return sendInfo{state.last.result, sequence + 1}
}

// formattedText permits only text, tabs and normalized line breaks. Other control
// characters must never reach the desktop as keyboard commands.
func formattedText(text string) (string, bool) {
	if len(utf16.Encode([]rune(text))) > maxTextUnits {
		return "", false
	}
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	if strings.TrimSpace(text) == "" || strings.IndexFunc(text, func(r rune) bool {
		return unicode.IsControl(r) && r != '\n' && r != '\t' || r == '\u2028' || r == '\u2029'
	}) != -1 {
		return "", false
	}
	return text, true
}

var lineBreaks = strings.NewReplacer(
	"\r\n", " ", "\r", " ", "\n", " ", "\t", " ",
	"\u0085", " ", "\u2028", " ", "\u2029", " ",
)

func singleLine(text string) (string, bool) {
	if len(utf16.Encode([]rune(text))) > maxTextUnits {
		return "", false
	}
	text = lineBreaks.Replace(text)
	if strings.TrimSpace(text) == "" || strings.IndexFunc(text, unicode.IsControl) != -1 {
		return "", false
	}
	return text, true
}

func bearerToken(r *http.Request) string {
	token, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	return token
}

func sameSecret(secret, input string) bool {
	return secret != "" && subtle.ConstantTimeCompare([]byte(secret), []byte(input)) == 1
}

func readJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if mediaType != "application/json" {
		writeJSON(w, http.StatusUnsupportedMediaType, errorInfo{"invalid_request"})
		return false
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
	decoder.DisallowUnknownFields()
	if decoder.Decode(target) != nil || decoder.Decode(new(any)) != io.EOF {
		writeJSON(w, http.StatusBadRequest, errorInfo{"invalid_request"})
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(value)
}

func asset(contentType string, content []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", contentType)
		w.Write(content)
	}
}
