package receiver

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"stathop/internal/overview"
	"stathop/internal/userdata"
)

// RememberedPhone holds the device's public key. The browser keeps the
// corresponding signing key, even when its current session is cleared.
type RememberedPhone struct {
	Layout       *overview.DashboardLayoutVersion `json:"dashboardLayout,omitempty"`
	Key          string                           `json:"key"`
	Label        string                           `json:"label"`
	LabelEN      string                           `json:"labelEn,omitempty"`
	Access       Access                           `json:"access"`
	Lifetime     time.Duration                    `json:"lifetime"`
	RememberedAt time.Time                        `json:"rememberedAt,omitzero"`
	// Screen is set for a phone that may view the PC screen without a question:
	// "view" or "control".
	Screen string `json:"screen,omitempty"`
	// Share is the sealed code with which other apps on the phone, such as
	// Shortcuts, send text after the session has ended. The phone asked for it.
	Share      string `json:"share,omitempty"`
	shareToken string // Share, opened
}

func (p RememberedPhone) Name(english bool) string {
	return Device{Label: p.Label, LabelEN: p.LabelEN}.Name(english)
}

type rememberedState struct {
	Host                    string            `json:"host"`
	UseIP                   bool              `json:"useIP,omitempty"`
	Network                 string            `json:"network,omitempty"`
	Number                  uint64            `json:"number,omitempty"`
	Phones                  []RememberedPhone `json:"phones"`
	DashboardAccessMigrated bool              `json:"dashboardAccessMigrated,omitempty"`
}

type RememberedPhones struct {
	mu    sync.Mutex
	path  string
	state rememberedState
	// unsaved is set while the file still lists phones that were revoked.
	unsaved bool
}

func OpenRememberedPhones() (*RememberedPhones, error) {
	dir, err := userdata.Settings()
	if err != nil {
		return nil, err
	}
	return openRememberedPhones(filepath.Join(dir, "remembered-phones.json"))
}

// A computer keeps its address for good, because phones have it on their home
// screen. The ones paired before the app had its name know a syncvoice- address.
var localHost = regexp.MustCompile(`^(stathop|syncvoice)-[0-9a-f]{16}\.local$`)

func newLocalHost() string {
	var random [8]byte
	rand.Read(random[:])
	return "stathop-" + hex.EncodeToString(random[:]) + ".local"
}

func openRememberedPhones(path string) (*RememberedPhones, error) {
	store := &RememberedPhones{path: path}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		store.state.Host = newLocalHost()
		store.state.DashboardAccessMigrated = true
		return store, nil
	}
	if err != nil {
		return nil, err
	}
	if err = json.Unmarshal(data, &store.state); err != nil {
		return nil, err
	}
	if !localHost.MatchString(store.state.Host) {
		return nil, errors.New("invalid remembered StatHop hostname")
	}
	if len(store.state.Phones) == 0 && strings.HasPrefix(store.state.Host, "syncvoice-") {
		store.state.Host = newLocalHost() // No phone has this address on its home screen.
	}
	keys := make(map[string]bool)
	for i, phone := range store.state.Phones {
		if _, ok := rememberedPublicKey(phone.Key); !ok || keys[phone.Key] || phone.Label == "" ||
			!slices.Contains([]string{"", "view", "control"}, phone.Screen) || phone.Access&^FullAccess != 0 || phone.Lifetime <= 0 || phone.Lifetime > 24*time.Hour {
			return nil, errors.New("invalid remembered phone settings")
		}
		keys[phone.Key] = true
		if phone.Layout != nil && (phone.Layout.Revision <= 0 || phone.Layout.Draft.Validate() != nil) {
			store.state.Phones[i].Layout = nil
		}
		// A code from another Windows account cannot be opened. The phone then
		// has to ask for a new one.
		if store.state.Phones[i].shareToken = openShare(phone.Share); store.state.Phones[i].shareToken == "" {
			store.state.Phones[i].Share = ""
		}
	}
	if !store.state.DashboardAccessMigrated {
		for i := range store.state.Phones {
			if store.state.Phones[i].Access == legacyFullAccess {
				store.state.Phones[i].Access = FullAccess
			}
		}
		store.state.DashboardAccessMigrated = true
	}
	return store, nil
}

func (s *RememberedPhones) Endpoint() (host string, useIP bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state.Host, s.state.UseIP
}

func (s *RememberedPhones) Network() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state.Network
}

func (s *RememberedPhones) SetUseIP(useIP bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.UseIP == useIP {
		return nil
	}
	next := s.state
	next.UseIP = useIP
	return s.save(next)
}

func (s *RememberedPhones) HasPhones() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.state.Phones) > 0
}

func (s *RememberedPhones) NeverPaired() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state.Number == 0
}

func (s *RememberedPhones) Phones() []RememberedPhone {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.state.Phones)
}

func (s *RememberedPhones) phone(key string) (RememberedPhone, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, phone := range s.state.Phones {
		if phone.Key == key {
			return phone, true
		}
	}
	return RememberedPhone{}, false
}

func (s *RememberedPhones) has(key string) bool {
	_, ok := s.phone(key)
	return ok
}

func (s *RememberedPhones) remember(key, userAgent, network string, access Access, lifetime time.Duration) (RememberedPhone, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.state
	next.Network = network
	next.Phones = slices.Clone(s.state.Phones)
	for i, phone := range next.Phones {
		if phone.Key == key {
			if phone.Access == access && phone.Lifetime == lifetime && next.Network == s.state.Network {
				return phone, nil
			}
			phone.Access, phone.Lifetime = access, lifetime
			if !access.Has(UsePointer) {
				phone.Screen = ""
			}
			next.Phones[i] = phone
			return phone, s.save(next)
		}
	}
	next.Number++
	device := pairedDevice(userAgent, next.Number)
	phone := RememberedPhone{Key: key, Label: device.Label, LabelEN: device.LabelEN, Access: access, Lifetime: lifetime, RememberedAt: time.Now().UTC()}
	next.Phones = append(next.Phones, phone)
	return phone, s.save(next)
}

func (s *RememberedPhones) rename(key, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.state
	next.Phones = slices.Clone(s.state.Phones)
	for i := range next.Phones {
		if next.Phones[i].Key == key {
			next.Phones[i].Label, next.Phones[i].LabelEN = name, ""
			return s.save(next)
		}
	}
	return ErrDeviceNotFound
}

func (s *RememberedPhones) saveControlAccess(key string, rights Access) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for index, phone := range s.state.Phones {
		if phone.Key != key {
			continue
		}
		access := phone.Access&^RemoteControlAccess | rights&RemoteControlAccess
		if phone.Access == access {
			return nil
		}
		next := s.state
		next.Phones = slices.Clone(next.Phones)
		next.Phones[index].Access = access
		return s.save(next)
	}
	return ErrDeviceNotFound
}

// screenTrust says whether the phone may view the PC screen without a question.
func (s *RememberedPhones) screenTrust(key string) (trusted, control bool) {
	phone, _ := s.phone(key)
	return phone.Screen != "", phone.Screen == "control"
}

// sharedBy finds the phone that has this lasting code.
func (s *RememberedPhones) sharedBy(token string) (RememberedPhone, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, phone := range s.state.Phones {
		if sameSecret(phone.shareToken, token) {
			return phone, true
		}
	}
	return RememberedPhone{}, false
}

func openShare(sealed string) string {
	data, err := base64.StdEncoding.DecodeString(sealed)
	if err != nil || len(data) == 0 {
		return ""
	}
	token, err := unprotectLANKey(data)
	if err != nil || !shareCode.Match(token) {
		return ""
	}
	return string(token)
}

// setShare replaces the lasting code of the phone. An empty one only ends it.
func (s *RememberedPhones) setShare(key, token string) error {
	sealed := ""
	if token != "" {
		data, err := protectLANKey([]byte(token))
		if err != nil {
			return err
		}
		sealed = base64.StdEncoding.EncodeToString(data)
	}
	return s.set(key, func(phone *RememberedPhone) { phone.Share, phone.shareToken = sealed, token })
}

func (s *RememberedPhones) set(key string, change func(*RememberedPhone)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.state
	next.Phones = slices.Clone(next.Phones)
	for i := range next.Phones {
		if next.Phones[i].Key == key {
			change(&next.Phones[i])
			return s.save(next)
		}
	}
	return ErrDeviceNotFound
}

// TrustScreen chooses whether the phone may use the PC screen without a question.
func (s *RememberedPhones) TrustScreen(key string, trusted bool) error {
	return s.trustScreen(key, trusted, trusted)
}

func (s *RememberedPhones) trustScreen(key string, trusted, control bool) error {
	value := ""
	if trusted {
		value = "view"
		if control {
			value = "control"
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.state
	next.Phones = slices.Clone(next.Phones)
	for i := range next.Phones {
		if next.Phones[i].Key == key {
			if next.Phones[i].Screen == value {
				return nil
			}
			next.Phones[i].Screen = value
			return s.save(next)
		}
	}
	return ErrDeviceNotFound
}

// ForgetScreenTrust makes every phone ask again before it sees the screen.
func (s *RememberedPhones) ForgetScreenTrust() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.state
	next.Phones = slices.Clone(next.Phones)
	changed := false
	for i := range next.Phones {
		changed = changed || next.Phones[i].Screen != ""
		next.Phones[i].Screen = ""
	}
	if !changed {
		return nil
	}
	return s.save(next)
}

// Forget updates the on-disk store. While the receiver is running, use
// Server.ForgetPhone so the same operation also revokes active sessions.
func (s *RememberedPhones) Forget(key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	index := slices.IndexFunc(s.state.Phones, func(phone RememberedPhone) bool { return phone.Key == key })
	if index < 0 {
		return ErrDeviceNotFound
	}
	next := s.state
	next.Phones = slices.Delete(slices.Clone(next.Phones), index, index+1)
	return s.save(next)
}

// ForgetAll updates the on-disk store. While the receiver is running, use
// Server.RevokeAll so active sessions end too.
func (s *RememberedPhones) ForgetAll() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.state.Phones) == 0 && !s.unsaved {
		return nil
	}
	next := s.state
	next.Phones = nil
	err := s.save(next)
	if err != nil {
		// Refuse the phones now and let a later attempt clear the file.
		s.state, s.unsaved = next, true
	}
	return err
}

func (s *RememberedPhones) save(next rememberedState) error {
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".remembered-phones-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	err = json.NewEncoder(file).Encode(next)
	if err == nil {
		err = file.Sync()
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err := os.Rename(file.Name(), s.path); err != nil {
		return err
	}
	s.state, s.unsaved = next, false
	return nil
}

func rememberedPublicKey(value string) (ed25519.PublicKey, bool) {
	if len(value) != base64.RawURLEncoding.EncodedLen(ed25519.PublicKeySize) {
		return nil, false
	}
	key, err := base64.RawURLEncoding.Strict().DecodeString(value)
	return key, err == nil && len(key) == ed25519.PublicKeySize
}
