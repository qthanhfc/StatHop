package receiver

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"hash"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"
	"unicode/utf8"

	"stathop/internal/imagestore"
)

const partSize = 1 << 20
const partialLifetime = 15 * time.Minute

type partialKey struct {
	phone *phoneSession
	kind  fileKind
}
type partialFile struct {
	id, name, digest string
	size, offset     int64
	selection        fileSelection
	file             *os.File
	hash             hash.Hash
	timer            *time.Timer
	expires          time.Time
	stopRead         func()
	prepare          PrepareImagePaste
	paste            PasteDocument
	picker           FillFilePicker
	failure          FileResult
}

func (s *Server) registerPartialRoutes(kind fileKind, path string) {
	s.mux.HandleFunc("POST "+path+"/parts", func(w http.ResponseWriter, r *http.Request) { s.beginParts(w, r, kind) })
	s.mux.HandleFunc("PATCH "+path+"/parts/{upload}", func(w http.ResponseWriter, r *http.Request) { s.appendPart(w, r, kind) })
	s.mux.HandleFunc("POST "+path+"/parts/{upload}/finish", func(w http.ResponseWriter, r *http.Request) { s.finishParts(w, r, kind) })
}

func (s *Server) removePartial(key partialKey, p *partialFile) {
	if s.partials[key] != p {
		return
	}
	delete(s.partials, key)
	p.timer.Stop()
	if p.stopRead != nil {
		p.stopRead()
	}
	p.file.Close()
	os.Remove(p.file.Name())
}

func (s *Server) clearPhoneParts(phone *phoneSession) {
	for key, p := range s.partials {
		if key.phone == phone {
			s.removePartial(key, p)
		}
	}
}

func partInfo(w http.ResponseWriter, p *partialFile) {
	writeJSON(w, http.StatusOK, struct {
		Result string `json:"result"`
		ID     string `json:"id"`
		Offset int64  `json:"offset"`
	}{"partial", p.id, p.offset})
}

func (s *Server) beginParts(w http.ResponseWriter, r *http.Request, kind fileKind) {
	var input struct {
		Name, Digest string
		Size         int64
	}
	selection, ok := readFileSelection(r, kind)
	options := s.fileOptions(kind)
	if !ok || !readJSON(w, r, &input) {
		if !ok {
			writeJSON(w, 400, errorInfo{"invalid_request"})
		}
		return
	}
	digest, err := hex.DecodeString(input.Digest)
	if err != nil || len(digest) != sha256.Size || input.Size <= 0 || input.Size > options.maxBytes || input.Name == "" || !utf8.ValidString(input.Name) || len(input.Name) > 512 || filepath.Base(input.Name) != input.Name {
		writeJSON(w, http.StatusBadRequest, errorInfo{"invalid_request"})
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	phone := s.sessionLocked(bearerToken(r))
	if phone == nil {
		writeJSON(w, 401, errorInfo{"pair_required"})
		return
	}
	if !phone.canFile(kind, selection.target) {
		writeJSON(w, 403, fileResponse{Result: "permission_denied"})
		return
	}
	state := phone.fileState(kind)
	last := state.last
	if selection.sequence == last.selection.sequence && selection == last.selection && input.Name == last.original && input.Digest == hex.EncodeToString(last.digest[:]) {
		writeJSON(w, 200, last.response)
		return
	}
	next := last.selection.sequence + 1
	if state.inFlight != nil && *state.inFlight == selection {
		writeJSON(w, http.StatusAccepted, fileResponse{Result: imageProcessing, Next: next})
		return
	}
	if selection.sequence != next || state.inFlight != nil {
		writeJSON(w, 409, fileResponse{Result: imageConflict, Next: next})
		return
	}
	if selection.target == "chat" && !options.chat || selection.target == "picker" && !options.picker {
		writeJSON(w, 400, errorInfo{"invalid_request"})
		return
	}
	if selection.folder != 0 && (options.folder == nil || options.folder().Revision != selection.folder) {
		writeJSON(w, 409, fileResponse{Result: imageFolderChanged, Next: next})
		return
	}
	key := partialKey{phone, kind}
	if p := s.partials[key]; p != nil {
		if p.name == input.Name && p.size == input.Size && p.digest == input.Digest && p.selection == selection {
			partInfo(w, p)
			return
		}
		s.removePartial(key, p)
	}
	if len(s.partials) >= maxFileUploads {
		writeJSON(w, 503, fileResponse{Result: imageBusy, Next: next})
		return
	}
	file, err := imagestore.NewUploadFor(input.Size, s.receivePolicy().ReserveMiB)
	if err != nil {
		writeJSON(w, 507, fileResponse{Result: storageResult(err), Next: next})
		return
	}
	p := &partialFile{id: rand.Text(), name: input.Name, size: input.Size, digest: input.Digest, selection: selection, file: file, hash: sha256.New()}
	if selection.target == "chat" {
		if kind == imageFile {
			p.prepare, p.failure = s.options.Images.CapturePaste(r.Context(), selection.manual)
		} else if capture := s.options.Documents.CapturePaste; capture != nil {
			p.paste = capture(r.Context())
		}
	} else if selection.target == "picker" && s.options.FilePicker.Capture != nil {
		p.picker = s.options.FilePicker.Capture(r.Context())
	}
	if s.partials == nil {
		s.partials = make(map[partialKey]*partialFile)
	}
	s.partials[key] = p
	p.expires = time.Now().Add(partialLifetime)
	p.timer = time.AfterFunc(partialLifetime, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.partials[key] != p {
			return
		}
		if remaining := time.Until(p.expires); remaining > 0 {
			p.timer.Reset(remaining)
			return
		}
		s.removePartial(key, p)
	})
	partInfo(w, p)
}

// Call with the server lock held. Both the session and the transfer ID must
// match, including when a phone wakes after its grant expires.
func (s *Server) partFor(w http.ResponseWriter, r *http.Request, kind fileKind) (partialKey, *partialFile) {
	phone := s.sessionLocked(bearerToken(r))
	key := partialKey{phone, kind}
	if phone == nil {
		writeJSON(w, 401, errorInfo{"pair_required"})
		return key, nil
	}
	p := s.partials[key]
	sequence, err := strconv.ParseUint(r.PathValue("sequence"), 10, 64)
	if p == nil || err != nil || p.selection.sequence != sequence || !sameSecret(p.id, r.PathValue("upload")) {
		http.NotFound(w, r)
		return key, nil
	}
	if !phone.canFile(kind, p.selection.target) {
		writeJSON(w, 403, fileResponse{Result: "permission_denied"})
		return key, nil
	}
	return key, p
}

func (s *Server) appendPart(w http.ResponseWriter, r *http.Request, kind fileKind) {
	offset, err := strconv.ParseInt(r.URL.Query().Get("offset"), 10, 64)
	if err != nil || offset < 0 {
		writeJSON(w, 400, errorInfo{"invalid_request"})
		return
	}
	s.mu.Lock()
	key, p := s.partFor(w, r, kind)
	if p == nil {
		s.mu.Unlock()
		return
	}
	if p.stopRead != nil || offset != p.offset {
		partInfo(w, p)
		s.mu.Unlock()
		return
	}
	controller := http.NewResponseController(w)
	_ = controller.SetReadDeadline(time.Now().Add(45 * time.Second))
	p.stopRead = func() { _ = controller.SetReadDeadline(time.Now()) }
	s.mu.Unlock()
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, partSize))
	s.mu.Lock()
	defer s.mu.Unlock()
	p.stopRead = nil
	_ = controller.SetReadDeadline(time.Time{})
	if s.partials[key] != p || !key.phone.canFile(kind, p.selection.target) || !time.Now().Before(key.phone.expires) {
		http.NotFound(w, r)
		return
	}
	if err != nil || len(data) == 0 {
		writeJSON(w, 400, errorInfo{"invalid_request"})
		return
	}
	if p.offset+int64(len(data)) > p.size {
		writeJSON(w, 400, errorInfo{"invalid_request"})
		return
	}
	if _, err = p.file.WriteAt(data, p.offset); err != nil {
		s.removePartial(key, p)
		writeJSON(w, 507, fileResponse{Result: imageStorageFailed})
		return
	}
	p.hash.Write(data)
	p.offset += int64(len(data))
	p.expires = time.Now().Add(partialLifetime)
	partInfo(w, p)
}

func (s *Server) finishParts(w http.ResponseWriter, r *http.Request, kind fileKind) {
	s.mu.Lock()
	key, p := s.partFor(w, r, kind)
	if p == nil {
		s.mu.Unlock()
		return
	}
	if p.offset != p.size {
		s.mu.Unlock()
		writeJSON(w, 409, errorInfo{"incomplete"})
		return
	}
	sum := [sha256.Size]byte(p.hash.Sum(nil))
	if hex.EncodeToString(sum[:]) != p.digest {
		s.removePartial(key, p)
		s.mu.Unlock()
		writeJSON(w, 400, errorInfo{"invalid_digest"})
		return
	}
	s.mu.Unlock()
	phone := key.phone
	state := phone.fileState(kind)
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	last, folder, response, status := s.reserveFile(phone, kind, state, p.selection, s.fileOptions(kind), cancel)
	if status != 0 {
		writeFileResponse(w, status, response)
		return
	}
	defer s.releaseFile(state)
	s.mu.Lock()
	if s.partials[key] != p {
		s.mu.Unlock()
		writeJSON(w, 409, errorInfo{"upload_changed"})
		return
	}
	delete(s.partials, key)
	p.timer.Stop()
	s.mu.Unlock()
	defer os.Remove(p.file.Name())
	defer p.file.Close()
	if last != nil {
		s.replayFile(w, phone, last, sum, p.name)
		return
	}
	receipt := fileReceipt{selection: p.selection, original: p.name, digest: sum}
	if kind == documentFile {
		response, status = s.deliverDocument(ctx, phone, receipt, p.file, folder, p.paste, p.picker)
	} else {
		response, status = s.deliverImage(ctx, phone, receipt, p.file, folder, p.prepare, p.failure, p.picker)
	}
	writeFileResponse(w, status, response)
}
