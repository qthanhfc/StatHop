package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

const receivedFileHistoryLimit = 100

type receivedFile struct {
	Path   string    `json:"path"`
	When   time.Time `json:"receivedAt"`
	From   string    `json:"from,omitempty"`
	FromEN string    `json:"fromEn,omitempty"`
	Size   int64     `json:"size,omitempty"`
}

type receivedFileHistory struct {
	mu    sync.Mutex
	path  string
	files []receivedFile
}

// load runs before the receiver starts. An absent index marks the upgrade from
// versions that saved files without recording their paths.
func (h *receivedFileHistory) load(path, defaultFolder string) error {
	h.path = path
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		h.files, err = previousReceivedFiles(defaultFolder)
		if err != nil {
			return err
		}
		return h.save()
	}
	if err != nil {
		return err
	}
	var files []receivedFile
	if err := json.Unmarshal(data, &files); err != nil {
		return err
	}
	h.files = nil
	for _, file := range files {
		if !filepath.IsAbs(file.Path) || strings.ContainsRune(file.Path, 0) || file.When.IsZero() {
			continue
		}
		file.Path = filepath.Clean(file.Path)
		if !slices.ContainsFunc(h.files, func(entry receivedFile) bool { return strings.EqualFold(entry.Path, file.Path) }) {
			h.files = append(h.files, file)
		}
		if len(h.files) == receivedFileHistoryLimit {
			break
		}
	}
	return nil
}

func previousReceivedFiles(folder string) ([]receivedFile, error) {
	if folder == "" {
		return nil, nil
	}
	entries, err := os.ReadDir(folder)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var files []receivedFile
	for _, entry := range entries {
		if !entry.Type().IsRegular() {
			continue
		}
		switch strings.ToLower(filepath.Ext(entry.Name())) {
		case ".png", ".jpg", ".jpeg", ".pdf", ".docx", ".xlsx", ".pptx", ".csv", ".txt", ".md":
			if info, err := entry.Info(); err == nil && info.Mode().IsRegular() {
				files = append(files, receivedFile{Path: filepath.Join(folder, entry.Name()), When: info.ModTime(), Size: info.Size()})
			}
		}
	}
	slices.SortStableFunc(files, func(a, b receivedFile) int { return b.When.Compare(a.When) })
	return slices.Clone(files[:min(len(files), receivedFileHistoryLimit)]), nil
}

func (h *receivedFileHistory) record(file receivedFile) error {
	if !filepath.IsAbs(file.Path) || strings.ContainsRune(file.Path, 0) {
		return fs.ErrInvalid
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	file.Path = filepath.Clean(file.Path)
	h.files = slices.DeleteFunc(h.files, func(entry receivedFile) bool { return strings.EqualFold(entry.Path, file.Path) })
	h.files = slices.Insert(h.files, 0, file)
	h.files = h.files[:min(len(h.files), receivedFileHistoryLimit)]
	return h.save()
}

func (h *receivedFileHistory) snapshot() []receivedFile {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.files)
}

func (h *receivedFileHistory) save() error {
	if h.path == "" {
		return fs.ErrNotExist
	}
	dir := filepath.Dir(h.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	staged, err := os.CreateTemp(dir, ".received-files-*")
	if err != nil {
		return err
	}
	defer os.Remove(staged.Name())
	err = json.NewEncoder(staged).Encode(h.files)
	if err == nil {
		err = staged.Sync()
	}
	if err := errors.Join(err, staged.Close()); err != nil {
		return err
	}
	return os.Rename(staged.Name(), h.path)
}
