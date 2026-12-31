package receiver

import (
	"cmp"
	"slices"
	"time"
)

// Access limits what the receiver accepts from a paired phone.
type Access uint8

const (
	ReceiveFiles Access = 1 << iota
	SendFiles
	UseInput
	UsePointer
	UseMedia
	OpenApps
	ViewDashboard
	legacyFullAccess = ReceiveFiles | SendFiles | UseInput | UsePointer | UseMedia | OpenApps
	FullAccess       = legacyFullAccess | ViewDashboard
	DefaultAccess    = FullAccess
	// FilesOnly suits a phone that belongs to someone else. A phone paired
	// this way is not remembered after its session ends.
	FilesOnly           = ReceiveFiles | SendFiles
	RemoteControlAccess = UsePointer | UseMedia | OpenApps
	// PointerAndMedia moves the pointer and controls music. It cannot type,
	// open apps, send files or shut down the PC.
	PointerAndMedia = UsePointer | UseMedia
)

const SessionLifetime = 8 * time.Hour
const presenceLifetime = 35 * time.Second

type DeviceConnection struct {
	Access        Access
	Expires       time.Time
	Online        bool
	Remembered    bool
	RememberedKey string
	Control       RemoteControlStatus
}

func (a Access) String() string {
	switch a {
	case FullAccess:
		return "full"
	case FilesOnly:
		return "files"
	case ViewDashboard:
		return "view"
	case PointerAndMedia:
		return "remote"
	case 0:
		return "none"
	default:
		return "custom"
	}
}

func (a Access) Has(required Access) bool { return a&required == required }

func (s *Server) sessionLocked(token string) *phoneSession {
	phone := s.sessions[token]
	if phone != nil && !time.Now().Before(phone.expires) {
		s.revokeLocked(token, phone)
		return nil
	}
	return phone
}

func (s *Server) revokeLocked(token string, phone *phoneSession) {
	reason := "disconnected"
	if s.closed {
		reason = "receiver stopped"
	} else if !time.Now().Before(phone.expires) {
		reason = "expired"
	}
	s.log().Info("session ended", "device", phone.device.ID, "reason", reason)
	phone.disconnected = true
	phone.expiryTimer.Stop()
	s.releaseTrackpad(phone)
	s.endScreen(phone, screenStopped)
	phone.stopFileUploads()
	s.clearPhoneParts(phone)
	if s.recent != nil && s.recent.state == &phone.sendState {
		s.recent = nil
	}
	if phone.share != nil {
		delete(s.shares, phone.share.token)
	}
	delete(s.sessions, token)
	s.removePhoneInbox(phone)
}

func (s *Server) DeviceAccess(id uint64) (Access, time.Time, bool) {
	info, ok := s.DeviceConnection(id)
	return info.Access, info.Expires, ok
}

func (s *Server) DeviceConnection(id uint64) (DeviceConnection, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for token, phone := range s.sessions {
		if phone.device.ID == id && s.sessionLocked(token) != nil {
			now := time.Now()
			return DeviceConnection{
				Access: phone.access, Expires: phone.expires,
				Online: now.Sub(phone.lastSeen) < presenceLifetime, Remembered: phone.rememberedKey != "",
				RememberedKey: phone.rememberedKey, Control: s.remoteControlStatusLocked(phone, now),
			}, true
		}
	}
	return DeviceConnection{}, false
}

func (s *Server) SetDeviceAccess(id uint64, rights Access) error {
	return s.setDeviceAccess(id, rights, false)
}

// SaveDeviceAccess changes the session's rights and saves the three remote
// control permissions for remembered phones.
func (s *Server) SaveDeviceAccess(id uint64, rights Access) error {
	return s.setDeviceAccess(id, rights, true)
}

func (s *Server) setDeviceAccess(id uint64, rights Access, saveControl bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for token, phone := range s.sessions {
		if phone.device.ID != id || s.sessionLocked(token) == nil {
			continue
		}
		previous := phone.access
		rights &= FullAccess
		if store := s.options.Remembered; saveControl && store != nil && phone.rememberedKey != "" {
			if err := store.saveControlAccess(phone.rememberedKey, rights); err != nil {
				return err
			}
		}
		phone.access = rights
		if previous&^rights&(UseMedia|OpenApps) != 0 {
			phone.controlUntil = time.Time{}
		}
		if previous.Has(ReceiveFiles) && !rights.Has(ReceiveFiles) {
			s.removePhoneInbox(phone)
		}
		if !rights.Has(UsePointer) || (previous.Has(UseInput) && !rights.Has(UseInput)) {
			s.releaseTrackpad(phone)
		}
		if !rights.Has(UsePointer) {
			s.endScreen(phone, screenStopped)
		}
		if previous&^rights&(UseInput|SendFiles) != 0 {
			phone.stopFileUploads()
			s.clearPhoneParts(phone)
		}
		if !rights.Has(UseInput) {
			phone.media.capture = nil
			phone.media.captureSequence = 0
			if phone.share != nil {
				delete(s.shares, phone.share.token)
				phone.share = nil
			}
			s.endLastingShareLocked(phone.rememberedKey)
			if s.recent != nil && s.recent.state == &phone.sendState {
				s.recent = nil
			}
			phone.pending = nil
		}
		return nil
	}
	return ErrDeviceNotFound
}

func (s *Server) OnlineRecipients() []Device {
	s.mu.Lock()
	defer s.mu.Unlock()
	var devices []Device
	now := time.Now()
	for token, phone := range s.sessions {
		if s.sessionLocked(token) != nil && phone.access.Has(ReceiveFiles) && now.Sub(phone.lastSeen) < presenceLifetime {
			devices = append(devices, phone.device)
		}
	}
	slices.SortFunc(devices, func(a, b Device) int { return cmp.Compare(a.ID, b.ID) })
	return devices
}

func (phone *phoneSession) canFile(kind fileKind, target string) bool {
	if kind == scanTextFile {
		return phone.access.Has(UseInput)
	}
	return phone.access.Has(SendFiles) && (target == "folder" || phone.access.Has(UseInput))
}
