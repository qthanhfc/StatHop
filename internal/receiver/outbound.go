package receiver

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"stathop/internal/userdata"
)

const (
	MaxOutboundFiles     = 20
	MaxOutboundFileBytes = 50 << 20
	outboundCacheBytes   = 256 << 20
	outboundCacheFiles   = 100
	outboundLifetime     = time.Hour
	inboxWait            = 15 * time.Second
	outboundFilePrefix   = "outgoing-"
)

var (
	ErrOutboundBatch = errors.New("invalid transfer batch")
	ErrOutboundSize  = errors.New("file exceeds transfer size limit")
	ErrOutboundCache = errors.New("transfer cache is full")
	ErrOutboundFile  = errors.New("could not copy the file")
)

type OutboundFailure struct {
	Index int
	Err   error
}

type OutboundResult struct {
	IDs      []string // Indexed like paths. Empty for a failed item.
	Sizes    []int64  // Size of each successfully staged file.
	Queued   int
	Failures []OutboundFailure
}

// All state here is protected by the Server mutex. Sending several phones a
// file shares one staged copy and gives each phone its own download link.
type outboundState struct {
	directory string
	bytes     int64
	count     int
	files     map[string]*outboundFile
	records   map[string]map[uint64]RecipientDelivery
	order     []string
}

type outboundFile struct {
	id, path, name string
	size           int64
	expires        time.Time
	grants         map[*phoneSession]string
	transfers      map[*phoneSession]context.Context
	cancel         map[*phoneSession]context.CancelFunc
	preview        []byte
	timer          *time.Timer
	readers        int
	removed        bool
}

func (s *Server) QueueFiles(deviceIDs []uint64, paths []string) (OutboundResult, error) {
	var result OutboundResult
	if !s.options.OutboundFiles || len(paths) == 0 || len(paths) > MaxOutboundFiles {
		return result, ErrOutboundBatch
	}
	recipients, err := s.outboundRecipients(deviceIDs)
	if err != nil {
		return result, err
	}
	result.IDs = make([]string, len(paths))
	result.Sizes = make([]int64, len(paths))
	for index, path := range paths {
		name := filepath.Base(path)
		if err := s.stageOutboundFile(path, name, recipients, &result.IDs[index], &result.Sizes[index]); err != nil {
			result.Failures = append(result.Failures, OutboundFailure{Index: index, Err: err})
		} else {
			result.Queued++
		}
	}
	return result, nil
}

func (s *Server) outboundRecipients(deviceIDs []uint64) ([]*phoneSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || len(deviceIDs) == 0 {
		return nil, ErrDeviceNotFound
	}
	byID := make(map[uint64]*phoneSession, len(s.sessions))
	for _, phone := range s.sessions {
		if phone.access.Has(ReceiveFiles) && time.Now().Before(phone.expires) && time.Since(phone.lastSeen) < presenceLifetime {
			byID[phone.device.ID] = phone
		}
	}
	phones := make([]*phoneSession, 0, len(deviceIDs))
	for _, id := range deviceIDs {
		phone := byID[id]
		if phone == nil {
			return nil, ErrDeviceNotFound
		}
		phones = append(phones, phone)
		delete(byID, id)
	}
	return phones, nil
}

func (s *Server) stageOutboundFile(path, name string, recipients []*phoneSession, id *string, bytes *int64) error {
	if !filepath.IsAbs(path) {
		return ErrOutboundFile
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return ErrOutboundFile
	}
	source, err := os.Open(path)
	if err != nil {
		return ErrOutboundFile
	}
	defer source.Close()
	info, err = source.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return ErrOutboundFile
	}
	size := info.Size()
	if size > MaxOutboundFileBytes {
		return ErrOutboundSize
	}
	directory, err := s.reserveOutboundCache(size, recipients)
	if err != nil {
		return err
	}
	committed := false
	defer func() {
		if !committed {
			s.mu.Lock()
			s.outbound.bytes -= size
			s.outbound.count--
			s.mu.Unlock()
		}
	}()
	copyFile, err := os.CreateTemp(directory, outboundFilePrefix)
	if err != nil {
		return ErrOutboundFile
	}
	defer func() {
		if !committed {
			os.Remove(copyFile.Name())
		}
	}()
	written, copyErr := io.Copy(copyFile, io.LimitReader(source, size+1))
	after, statErr := source.Stat()
	if copyErr != nil || statErr != nil || written != size || !info.ModTime().Equal(after.ModTime()) {
		copyFile.Close()
		return ErrOutboundFile
	}
	preview := outboundPreview(copyFile, size, filepath.Ext(name))
	if copyFile.Close() != nil {
		return ErrOutboundFile
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || slices.ContainsFunc(recipients, func(phone *phoneSession) bool {
		return phone.disconnected || !phone.access.Has(ReceiveFiles) || !time.Now().Before(phone.expires)
	}) {
		return ErrDeviceNotFound
	}
	file := &outboundFile{
		id: rand.Text(), path: copyFile.Name(), name: name, size: size, preview: preview,
		expires: time.Now().Add(outboundLifetime), grants: make(map[*phoneSession]string, len(recipients)),
	}
	file.transfers = make(map[*phoneSession]context.Context)
	file.cancel = make(map[*phoneSession]context.CancelFunc)
	*id = file.id
	*bytes = size
	s.startDeliveryRecord(file.id, recipients)
	for _, phone := range recipients {
		file.transfers[phone], file.cancel[phone] = context.WithCancel(context.Background())
		file.grants[phone] = rand.Text()
		phone.inboxUpdated()
	}
	s.outbound.files[file.id] = file
	file.timer = time.AfterFunc(outboundLifetime, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.removeOutboundFile(file)
	})
	committed = true
	return nil
}

func (s *Server) reserveOutboundCache(size int64, recipients []*phoneSession) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || slices.ContainsFunc(recipients, func(phone *phoneSession) bool {
		return phone.disconnected || !phone.access.Has(ReceiveFiles) || !time.Now().Before(phone.expires)
	}) {
		return "", ErrDeviceNotFound
	}
	if s.outbound.count == outboundCacheFiles || s.outbound.bytes+size > outboundCacheBytes {
		return "", ErrOutboundCache
	}
	if s.outbound.files == nil {
		if s.outbound.directory == "" {
			cache, err := userdata.Cache()
			if err != nil {
				return "", ErrOutboundFile
			}
			s.outbound.directory = filepath.Join(cache, "outgoing")
		}
		if err := os.MkdirAll(s.outbound.directory, 0o700); err != nil {
			return "", ErrOutboundFile
		}
		pruneOutboundCache(s.outbound.directory)
		s.outbound.files = make(map[string]*outboundFile)
	}
	s.outbound.bytes += size
	s.outbound.count++
	return s.outbound.directory, nil
}

func pruneOutboundCache(directory string) {
	entries, _ := os.ReadDir(directory)
	cutoff := time.Now().Add(-2 * outboundLifetime)
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), outboundFilePrefix) {
			continue
		}
		if info, err := entry.Info(); err == nil && info.Mode().IsRegular() && info.ModTime().Before(cutoff) {
			os.Remove(filepath.Join(directory, entry.Name()))
		}
	}
}

func (phone *phoneSession) inboxUpdated() {
	phone.inboxVersion++
	close(phone.inboxChanged)
	phone.inboxChanged = make(chan struct{})
}

// The caller holds the Server mutex.
func (s *Server) removePhoneInbox(phone *phoneSession) {
	for _, file := range s.outbound.files {
		s.endGrant(file, phone, "revoked")
		if len(file.grants) == 0 {
			s.removeOutboundFile(file)
		}
	}
	phone.inboxUpdated()
}

func (s *Server) removeOutboundFile(file *outboundFile) {
	if file.removed {
		return
	}
	file.removed = true
	delete(s.outbound.files, file.id)
	for phone := range file.grants {
		s.endGrant(file, phone, "expired")
		phone.inboxUpdated()
	}
	file.timer.Stop()
	s.releaseOutboundFile(file)
}

func (s *Server) releaseOutboundFile(file *outboundFile) {
	if file.removed && file.readers == 0 {
		os.Remove(file.path)
		s.outbound.count--
		s.outbound.bytes -= file.size
	}
}

type inboxItem struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Size     int64     `json:"size"`
	Expires  time.Time `json:"expires"`
	Download string    `json:"download"`
	Preview  string    `json:"preview,omitempty"`
}

type inboxResponse struct {
	Version uint64      `json:"version"`
	Files   []inboxItem `json:"files"`
}

func (s *Server) listInbox(w http.ResponseWriter, r *http.Request) {
	if !s.options.OutboundFiles {
		http.NotFound(w, r)
		return
	}
	token := bearerToken(r)
	after, err := strconv.ParseUint(r.URL.Query().Get("after"), 10, 64)
	s.mu.Lock()
	phone := s.sessionLocked(token)
	if err == nil && phone != nil && phone.access.Has(ReceiveFiles) && phone.inboxVersion == after {
		changed := phone.inboxChanged
		s.mu.Unlock()
		timer := time.NewTimer(inboxWait)
		defer timer.Stop()
		select {
		case <-changed:
		case <-timer.C:
		case <-r.Context().Done():
			return
		}
		s.mu.Lock()
		phone = s.sessionLocked(token)
	}
	if phone == nil {
		s.mu.Unlock()
		writeJSON(w, http.StatusUnauthorized, errorInfo{"pair_required"})
		return
	}
	if !phone.access.Has(ReceiveFiles) {
		s.mu.Unlock()
		writeJSON(w, http.StatusForbidden, errorInfo{"permission_denied"})
		return
	}
	phone.lastSeen = time.Now()
	result := inboxResponse{Version: phone.inboxVersion, Files: make([]inboxItem, 0)}
	now := time.Now()
	for _, file := range s.outbound.files {
		if grant := file.grants[phone]; grant != "" && now.Before(file.expires) {
			item := inboxItem{
				ID: file.id, Name: file.name, Size: file.size, Expires: file.expires,
				Download: "/api/inbox/" + file.id + "/download/" + grant,
			}
			if len(file.preview) > 0 {
				item.Preview = "/api/inbox/" + file.id + "/preview/" + grant
			}
			result.Files = append(result.Files, item)
		}
	}
	s.mu.Unlock()
	slices.SortFunc(result.Files, func(a, b inboxItem) int {
		return cmp.Or(b.Expires.Compare(a.Expires), cmp.Compare(a.ID, b.ID))
	})
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) dismissInboxFile(w http.ResponseWriter, r *http.Request) {
	if !s.options.OutboundFiles {
		http.NotFound(w, r)
		return
	}
	s.mu.Lock()
	phone := s.sessionLocked(bearerToken(r))
	if phone == nil {
		s.mu.Unlock()
		writeJSON(w, http.StatusUnauthorized, errorInfo{"pair_required"})
		return
	}
	file := s.outbound.files[r.PathValue("id")]
	if file != nil && file.grants[phone] != "" {
		s.endGrant(file, phone, "removed")
		phone.inboxUpdated()
		if len(file.grants) == 0 {
			s.removeOutboundFile(file)
		}
	}
	s.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}

// The caller holds the Server mutex. A grant can only read its assigned file
// while the recipient is paired and the file is still available.
func (s *Server) grantedOutboundFile(id, grant string) (*outboundFile, *phoneSession) {
	file := s.outbound.files[id]
	if file != nil && time.Now().Before(file.expires) {
		for phone, allowed := range file.grants {
			if phone.access.Has(ReceiveFiles) && time.Now().Before(phone.expires) && sameSecret(allowed, grant) {
				return file, phone
			}
		}
	}
	return nil, nil
}

func (s *Server) inboxPreview(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	file, _ := s.grantedOutboundFile(r.PathValue("id"), r.PathValue("grant"))
	var preview []byte
	if file != nil {
		preview = file.preview
	}
	s.mu.Unlock()
	if len(preview) == 0 {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Type", "image/png")
	w.Write(preview)
}

func (s *Server) downloadInboxFile(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	file, phone := s.grantedOutboundFile(r.PathValue("id"), r.PathValue("grant"))
	var source *os.File
	if file != nil {
		source, _ = os.Open(file.path)
	}
	if source == nil {
		s.mu.Unlock()
		http.NotFound(w, r)
		return
	}
	file.readers++
	transfer := file.transfers[phone]
	s.mu.Unlock()
	defer func() {
		source.Close()
		s.mu.Lock()
		file.readers--
		s.releaseOutboundFile(file)
		s.mu.Unlock()
	}()
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": file.name}))
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(3 * time.Minute))
	interrupted := make(chan struct{})
	stop := context.AfterFunc(transfer, func() { defer close(interrupted); _ = http.NewResponseController(w).SetWriteDeadline(time.Now()) })
	defer func() {
		if !stop() {
			<-interrupted
		}
	}()
	http.ServeContent(w, r, file.name, time.Time{}, &revocableFile{source, transfer})
}
