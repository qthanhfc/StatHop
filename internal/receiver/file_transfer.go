package receiver

import (
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"syncvoice/internal/imagestore"
)

const (
	maxFileUploads    = 2
	multipartOverhead = 64 << 10
)

type FileResult string

type fileKind string

const (
	imageFile    fileKind = "images"
	documentFile fileKind = "documents"
	scanTextFile fileKind = "scan-text"
)

type fileCapabilities struct {
	Chat           bool     `json:"chat"`
	Picker         bool     `json:"picker,omitempty"`
	Folder         string   `json:"folder,omitempty"`
	FolderRevision uint64   `json:"folderRevision,omitempty"`
	ChunkBytes     int64    `json:"chunkBytes,omitempty"`
	MaxBytes       int64    `json:"maxBytes"`
	Formats        []string `json:"formats"`
	Next           uint64   `json:"next"`
}

type fileResponse struct {
	Result   FileResult `json:"result"`
	Next     uint64     `json:"next"`
	Filename string     `json:"filename,omitempty"`
	Folder   string     `json:"folder,omitempty"`
}

type fileSelection struct {
	sequence uint64
	target   string
	manual   bool
	folder   uint64
}

type fileReceipt struct {
	selection fileSelection
	digest    [sha256.Size]byte
	original  string
	response  fileResponse
}

type fileState struct {
	last        fileReceipt
	inFlight    *fileSelection
	stopReading func()
}

type fileOptions struct {
	reserveMiB  int64
	folder      func() imagestore.Folder
	chat        bool
	picker      bool
	formats     []string
	maxBytes    int64
	readTimeout time.Duration
	invalid     FileResult
	tooLarge    FileResult
}

func (s *Server) fileOptions(kind fileKind) fileOptions {
	picker := s.options.FilePicker.Received != nil || (s.options.ReceivedFile != nil && s.options.FilePicker.Capture != nil)
	switch kind {
	case scanTextFile:
		return fileOptions{
			chat: s.options.CaptureScanText != nil, maxBytes: maxScanTextBytes, readTimeout: 20 * time.Second,
			invalid: scanTextInvalid, tooLarge: scanTextTooLarge,
		}
	case documentFile:
		options := s.options.Documents
		return fileOptions{
			folder: options.Folder, chat: options.Folder != nil && (options.Received != nil || s.options.ReceivedFile != nil),
			picker:  options.Folder != nil && picker,
			formats: documentExtensions(), maxBytes: maxDocumentBytes, readTimeout: 120 * time.Second,
			invalid: documentInvalid, tooLarge: documentTooLarge,
		}
	}
	options := s.options.Images
	return fileOptions{
		folder: options.Folder, chat: options.CapturePaste != nil,
		picker:  options.Folder != nil && picker,
		formats: []string{"image/jpeg", "image/png"}, maxBytes: maxImageBytes, readTimeout: 75 * time.Second,
		invalid: imageInvalid, tooLarge: imageTooLarge,
	}
}

func (p *phoneSession) fileState(kind fileKind) *fileState {
	switch kind {
	case documentFile:
		return &p.document
	case scanTextFile:
		return &p.scanText
	default:
		return &p.image
	}
}

func (p *phoneSession) stopFileUploads() {
	for _, state := range []*fileState{&p.image, &p.document, &p.scanText} {
		if state.stopReading != nil {
			state.stopReading()
		}
	}
}

func (s *Server) registerFileRoutes() {
	for _, kind := range []fileKind{imageFile, documentFile} {
		path := "/api/" + string(kind) + "/{sequence}"
		s.registerPartialRoutes(kind, path)
		s.mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) { s.fileStatus(w, r, kind) })
		s.mux.HandleFunc("POST "+path, func(w http.ResponseWriter, r *http.Request) { s.uploadFile(w, r, kind) })
	}
	s.mux.HandleFunc("GET /api/scan-text/{sequence}", func(w http.ResponseWriter, r *http.Request) {
		s.fileStatus(w, r, scanTextFile)
	})
	s.mux.HandleFunc("POST /api/scan-text/{sequence}", s.uploadScanText)
}

func (s *Server) fileCapabilities(phone *phoneSession, kind fileKind) *fileCapabilities {
	if kind == scanTextFile && !phone.access.Has(UseInput) || kind != scanTextFile && !phone.access.Has(SendFiles) {
		return nil
	}
	options := s.fileOptions(kind)
	options.chat = options.chat && phone.access.Has(UseInput)
	options.picker = options.picker && phone.access.Has(UseInput)
	if options.folder == nil && !options.chat {
		return nil
	}
	info := &fileCapabilities{
		ChunkBytes: partSize, Chat: options.chat, Picker: options.picker, MaxBytes: options.maxBytes, Formats: options.formats,
		Next: phone.fileState(kind).last.selection.sequence + 1,
	}
	if options.folder != nil {
		folder := options.folder()
		info.Folder, info.FolderRevision = folder.Label(), folder.Revision
	}
	return info
}

func (s *Server) fileStatus(w http.ResponseWriter, r *http.Request, kind fileKind) {
	sequence, err := strconv.ParseUint(r.PathValue("sequence"), 10, 64)
	s.mu.Lock()
	defer s.mu.Unlock()
	phone := s.sessionLocked(bearerToken(r))
	if phone == nil {
		writeJSON(w, http.StatusUnauthorized, errorInfo{"pair_required"})
		return
	}
	if err != nil || sequence == 0 {
		writeJSON(w, http.StatusBadRequest, errorInfo{"invalid_request"})
		return
	}
	if kind == scanTextFile && !phone.access.Has(UseInput) || kind != scanTextFile && !phone.access.Has(SendFiles) {
		writeJSON(w, http.StatusForbidden, errorInfo{"permission_denied"})
		return
	}
	state := phone.fileState(kind)
	next := state.last.selection.sequence + 1
	switch {
	case state.last.selection.sequence == sequence:
		writeJSON(w, http.StatusOK, state.last.response)
	case state.inFlight != nil && state.inFlight.sequence == sequence:
		writeJSON(w, http.StatusAccepted, fileResponse{Result: imageProcessing, Next: next})
	case sequence == next:
		writeJSON(w, http.StatusNotFound, fileResponse{Result: imageNotStarted, Next: next})
	default:
		writeJSON(w, http.StatusConflict, fileResponse{Result: imageConflict, Next: next})
	}
}

func (s *Server) uploadFile(w http.ResponseWriter, r *http.Request, kind fileKind) {
	s.mu.Lock()
	phone := s.sessionLocked(bearerToken(r))
	s.mu.Unlock()
	if phone == nil {
		writeJSON(w, http.StatusUnauthorized, errorInfo{"pair_required"})
		return
	}
	selection, ok := readFileSelection(r, kind)
	if !ok {
		writeJSON(w, http.StatusBadRequest, errorInfo{"invalid_request"})
		return
	}
	mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if mediaType != "multipart/form-data" {
		writeJSON(w, http.StatusUnsupportedMediaType, errorInfo{"invalid_request"})
		return
	}
	options := s.fileOptions(kind)
	if r.ContentLength > options.maxBytes+multipartOverhead {
		writeJSON(w, http.StatusRequestEntityTooLarge, fileResponse{Result: options.tooLarge})
		return
	}
	now := time.Now()
	controller := http.NewResponseController(w)
	controller.SetReadDeadline(now.Add(options.readTimeout))
	controller.SetWriteDeadline(now.Add(options.readTimeout + 15*time.Second))
	state := phone.fileState(kind)
	last, folder, response, status := s.reserveFile(phone, kind, state, selection, options, func() {
		controller.SetReadDeadline(time.Now())
	})
	if status != 0 {
		writeFileResponse(w, status, response)
		return
	}
	defer s.releaseFile(state)

	ctx := r.Context()
	var prepareImage PrepareImagePaste
	var pasteDocument PasteDocument
	var fillPicker FillFilePicker
	var failure FileResult
	if last == nil {
		switch selection.target {
		case "chat":
			if kind == imageFile {
				prepareImage, failure = s.options.Images.CapturePaste(ctx, selection.manual)
			} else if capture := s.options.Documents.CapturePaste; capture != nil {
				pasteDocument = capture(ctx)
			}
		case "picker":
			if capture := s.options.FilePicker.Capture; capture != nil {
				fillPicker = capture(ctx)
			}
		}
	}
	options.reserveMiB = s.receivePolicy().ReserveMiB
	file, original, digest, result, status := receiveFile(w, r, options)
	if status != 0 {
		s.mu.Lock()
		revoked := phone.disconnected || s.closed
		s.mu.Unlock()
		if revoked {
			status = http.StatusUnauthorized
		}
		s.logFile(phone, kind, result, status)
		writeFileResponse(w, status, fileResponse{Result: result})
		return
	}
	defer os.Remove(file.Name())
	defer file.Close()

	if last != nil {
		s.replayFile(w, phone, last, digest, original)
		return
	}

	receipt := fileReceipt{selection: selection, digest: digest, original: original}
	if kind == documentFile {
		response, status = s.deliverDocument(ctx, phone, receipt, file, folder, pasteDocument, fillPicker)
	} else {
		response, status = s.deliverImage(ctx, phone, receipt, file, folder, prepareImage, failure, fillPicker)
	}
	s.logFile(phone, kind, response.Result, status)
	writeFileResponse(w, status, response)
}

func (s *Server) logFile(phone *phoneSession, kind fileKind, result FileResult, status int) {
	level := slog.LevelInfo
	if status != http.StatusOK {
		level = slog.LevelWarn
	}
	s.log().Log(context.Background(), level, "file upload", "device", phone.device.ID, "kind", string(kind), "result", string(result), "status", status)
}

func (s *Server) replayFile(w http.ResponseWriter, phone *phoneSession, last *fileReceipt, digest [sha256.Size]byte, original string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case s.closed || phone.disconnected:
		writeJSON(w, http.StatusUnauthorized, errorInfo{"pair_required"})
	case last.digest != digest || last.original != original:
		writeJSON(w, http.StatusConflict, fileResponse{Result: imageConflict, Next: last.response.Next})
	default:
		writeJSON(w, http.StatusOK, last.response)
	}
}

func writeFileResponse(w http.ResponseWriter, status int, response fileResponse) {
	if status == http.StatusUnauthorized {
		writeJSON(w, status, errorInfo{"pair_required"})
		return
	}
	writeJSON(w, status, response)
}

func readFileSelection(r *http.Request, kind fileKind) (fileSelection, bool) {
	query := r.URL.Query()
	sequence, err := strconv.ParseUint(r.PathValue("sequence"), 10, 64)
	if err != nil || sequence == 0 {
		return fileSelection{}, false
	}
	selection := fileSelection{sequence: sequence, target: query.Get("target")}
	paste := query.Get("paste")
	if selection.target == "chat" && kind == imageFile {
		selection.manual = paste == "manual"
		return selection, (paste == "" || selection.manual) && query.Get("folderRevision") == ""
	}
	if selection.target != "folder" && selection.target != "chat" && selection.target != "picker" {
		return fileSelection{}, false
	}
	// File pickers and document attachments use a stable copy on the PC.
	selection.folder, err = strconv.ParseUint(query.Get("folderRevision"), 10, 64)
	return selection, paste == "" && err == nil && selection.folder > 0
}

// A zero status grants the caller the slot until releaseFile.
func (s *Server) reserveFile(phone *phoneSession, kind fileKind, state *fileState, selection fileSelection, options fileOptions, stopReading func()) (*fileReceipt, imagestore.Folder, fileResponse, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := state.last.selection.sequence + 1
	var last *fileReceipt
	var folder imagestore.Folder
	switch {
	case s.closed || phone.disconnected:
		return nil, folder, fileResponse{}, http.StatusUnauthorized
	case !phone.canFile(kind, selection.target):
		return nil, folder, fileResponse{Result: "permission_denied"}, http.StatusForbidden
	case selection.sequence == state.last.selection.sequence && selection == state.last.selection:
		last = &state.last
	case selection.sequence != next:
		return nil, folder, fileResponse{Result: imageConflict, Next: next}, http.StatusConflict
	case selection.target == "chat" && !options.chat:
		return nil, folder, fileResponse{Result: ImagePasteBlocked, Next: next}, http.StatusOK
	case selection.target == "picker" && !options.picker:
		return nil, folder, fileResponse{Result: filePickerUnavailable, Next: next}, http.StatusOK
	case selection.folder != 0:
		if options.folder == nil {
			return nil, folder, fileResponse{Result: imageFolderUnavailable, Next: next}, http.StatusOK
		}
		folder = options.folder()
		if folder.Revision != selection.folder {
			return nil, folder, fileResponse{Result: imageFolderChanged, Next: next}, http.StatusOK
		}
	}
	if state.inFlight != nil && *state.inFlight == selection {
		return nil, folder, fileResponse{Result: imageProcessing, Next: next}, http.StatusAccepted
	}
	if state.inFlight != nil || s.fileUploads >= maxFileUploads {
		return nil, folder, fileResponse{Result: imageBusy, Next: next}, http.StatusServiceUnavailable
	}
	if kind == imageFile && selection.target == "chat" && options.folder != nil && s.receivePolicy().KeepChatImages {
		folder = options.folder()
	}
	s.fileUploads++
	state.inFlight = &selection
	state.stopReading = stopReading
	return last, folder, fileResponse{}, 0
}

func (s *Server) releaseFile(state *fileState) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fileUploads--
	state.inFlight = nil
	state.stopReading = nil
}

func receiveFile(w http.ResponseWriter, r *http.Request, options fileOptions) (*os.File, string, [sha256.Size]byte, FileResult, int) {
	var sum [sha256.Size]byte
	r.Body = http.MaxBytesReader(w, r.Body, options.maxBytes+multipartOverhead)
	reader, err := r.MultipartReader()
	if err != nil {
		return nil, "", sum, options.invalid, http.StatusBadRequest
	}
	part, err := reader.NextRawPart()
	if err != nil {
		result, status := fileReadError(err, options)
		return nil, "", sum, result, status
	}
	original := part.FileName()
	if part.FormName() != "file" || original == "" || len(original) > 1024 {
		return nil, "", sum, options.invalid, http.StatusBadRequest
	}
	estimatedSize := r.ContentLength
	if estimatedSize < 0 || estimatedSize > options.maxBytes {
		estimatedSize = options.maxBytes
	}
	file, err := imagestore.NewUploadFor(estimatedSize, options.reserveMiB)
	if err != nil {
		return nil, "", sum, storageResult(err), http.StatusInsufficientStorage
	}
	ok := false
	defer func() {
		if !ok {
			file.Close()
			os.Remove(file.Name())
		}
	}()
	hash := sha256.New()
	size, err := io.Copy(io.MultiWriter(file, hash), io.LimitReader(part, options.maxBytes+1))
	if err != nil {
		result, status := fileReadError(err, options)
		return nil, "", sum, result, status
	}
	if size > options.maxBytes {
		return nil, "", sum, options.tooLarge, http.StatusRequestEntityTooLarge
	}
	if _, err := reader.NextRawPart(); err != io.EOF {
		if err == nil {
			return nil, "", sum, options.invalid, http.StatusBadRequest
		}
		result, status := fileReadError(err, options)
		return nil, "", sum, result, status
	}
	if _, err := io.Copy(io.Discard, r.Body); err != nil {
		result, status := fileReadError(err, options)
		return nil, "", sum, result, status
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return nil, "", sum, storageResult(err), http.StatusInsufficientStorage
	}
	copy(sum[:], hash.Sum(nil))
	ok = true
	return file, original, sum, "", 0
}

func fileReadError(err error, options fileOptions) (FileResult, int) {
	var overLimit *http.MaxBytesError
	var fileError *os.PathError
	var timedOut interface{ Timeout() bool }
	switch {
	case errors.As(err, &overLimit):
		return options.tooLarge, http.StatusRequestEntityTooLarge
	case errors.As(err, &fileError):
		return imageStorageFailed, http.StatusInsufficientStorage
	case errors.Is(err, io.ErrUnexpectedEOF), errors.As(err, &timedOut) && timedOut.Timeout():
		return imageNotStarted, http.StatusRequestTimeout
	default:
		return options.invalid, http.StatusBadRequest
	}
}

func (s *Server) receivePolicy() imagestore.Policy {
	if s.options.ReceivePolicy != nil {
		return s.options.ReceivePolicy()
	}
	return imagestore.DefaultPolicy()
}
func storageResult(err error) FileResult {
	if errors.Is(err, imagestore.ErrReserve) {
		return "disk_reserve"
	}
	return imageStorageFailed
}

func (s *Server) saveFile(ctx context.Context, phone *phoneSession, kind fileKind, receipt fileReceipt, file *os.File,
	folder imagestore.Folder, extension string, afterPublish func(string) FileResult) (fileResponse, int) {
	if ctx.Err() != nil {
		return fileResponse{Result: imageNotStarted}, http.StatusRequestTimeout
	}
	info, err := file.Stat()
	if err != nil {
		return s.commitFile(ctx, phone, kind, receipt, func() fileResponse { return fileResponse{Result: imageStorageFailed} })
	}
	policy := s.receivePolicy()
	staged, err := folder.StageWithReserve(file, receipt.original, extension, info.Size(), policy.ReserveMiB)
	if err != nil {
		return s.commitFile(ctx, phone, kind, receipt, func() fileResponse {
			if errors.Is(err, imagestore.ErrReserve) {
				return fileResponse{Result: "disk_reserve"}
			}
			return fileResponse{Result: imageFolderUnavailable}
		})
	}
	defer staged.Close()
	if kind == documentFile && s.options.ProtectDocument != nil {
		if err := s.options.ProtectDocument(staged.Path(), staged.Name()); err != nil {
			return s.commitFile(ctx, phone, kind, receipt, func() fileResponse { return fileResponse{Result: "attachment_blocked"} })
		}
	}
	return s.commitFile(ctx, phone, kind, receipt, func() fileResponse {
		if s.fileOptions(kind).folder().Revision != folder.Revision {
			return fileResponse{Result: imageFolderChanged}
		}
		if phone.receivedBytes+info.Size() > s.receivePolicy().SessionMiB<<20 {
			return fileResponse{Result: "session_quota"}
		}
		name, err := staged.Publish()
		if err != nil {
			return fileResponse{Result: imageFolderUnavailable}
		}
		phone.receivedBytes += info.Size()
		path := filepath.Join(folder.Path, name)
		result := ImageSaved
		if afterPublish != nil {
			result = afterPublish(path)
		}
		if s.options.ReceivedFile != nil {
			s.options.ReceivedFile(path, phone.device, info.Size())
		}
		return fileResponse{Result: result, Filename: name, Folder: folder.Label()}
	})
}

func (s *Server) commitFile(ctx context.Context, phone *phoneSession, kind fileKind, receipt fileReceipt, commit func() fileResponse) (fileResponse, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || phone.disconnected {
		return fileResponse{}, http.StatusUnauthorized
	}
	if ctx.Err() != nil {
		return fileResponse{Result: imageNotStarted}, http.StatusRequestTimeout
	}
	if !phone.canFile(kind, receipt.selection.target) || !time.Now().Before(phone.expires) {
		return fileResponse{Result: "permission_denied"}, http.StatusForbidden
	}
	receipt.response = commit()
	receipt.response.Next = receipt.selection.sequence + 1
	phone.fileState(kind).last = receipt
	if s.recent != nil && (receipt.response.Result == ImagePasteRequested || receipt.response.Result == ImagePasteUncertain) {
		s.recent.editor = nil
	}
	return receipt.response, http.StatusOK
}
