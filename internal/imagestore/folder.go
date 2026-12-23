package imagestore

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"
)

const stagingPrefix = ".syncvoice-image-"

type Folder struct {
	Path     string
	Revision uint64
	create   bool
}

func (f Folder) Label() string {
	if f.Path == "" {
		return ""
	}
	return filepath.Base(f.Path)
}

// Prepare creates the default receiving folder on first use.
func (f Folder) Prepare() error {
	if f.Path == "" {
		return fs.ErrNotExist
	}
	if f.create {
		return os.MkdirAll(f.Path, 0700)
	}
	return nil
}

type Settings struct {
	mu       sync.RWMutex
	policy   Policy
	folder   Folder
	settings string
}

func DefaultFolder() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return ReceivingFolder(filepath.Join(home, "Pictures"))
}

// ReceivingFolder keeps using the folder created before the app was renamed.
func ReceivingFolder(pictures string) string {
	previous := filepath.Join(pictures, "SyncVoice")
	if info, err := os.Stat(previous); err == nil && info.IsDir() {
		return previous
	}
	return filepath.Join(pictures, "StatHop")
}

func OpenSettings(defaultFolder string) *Settings {
	config, err := os.UserConfigDir()
	if err != nil {
		config = ""
	} else {
		config = filepath.Join(config, "SyncVoice", "image-folder")
	}
	settings := loadSettings(config, defaultFolder)
	if path, err := uploadDirectory(); err == nil {
		cleanStaging(path)
	}
	cleanStaging(settings.folder.Path)
	return settings
}

func loadSettings(config, defaultFolder string) *Settings {
	settings := &Settings{policy: DefaultPolicy(), settings: config, folder: Folder{Path: defaultFolder, Revision: 1, create: true}}
	if config != "" {
		if data, err := os.ReadFile(filepath.Join(filepath.Dir(config), "receive-policy.json")); err == nil {
			var p Policy
			if json.Unmarshal(data, &p) == nil && p.Valid() {
				settings.policy = p
			}
		}
	}
	if data, err := os.ReadFile(config); err == nil && filepath.IsAbs(string(data)) {
		settings.folder = Folder{Path: filepath.Clean(string(data)), Revision: 1}
	}
	return settings
}

func (s *Settings) Folder() Folder {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.folder
}

func (s *Settings) Select(path string) error {
	if !filepath.IsAbs(path) {
		return errors.New("an absolute folder path is required")
	}
	path = filepath.Clean(path)
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New("the selected path is not a folder")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if path == s.folder.Path && !s.folder.create {
		return nil
	}
	if s.settings == "" {
		return errors.New("the user configuration directory is unavailable")
	}
	if err := os.MkdirAll(filepath.Dir(s.settings), 0700); err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(s.settings), ".image-folder-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	_, writeErr := temp.WriteString(path)
	closeErr := temp.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		return err
	}
	if err := os.Rename(temp.Name(), s.settings); err != nil {
		return err
	}
	s.folder = Folder{Path: path, Revision: s.folder.Revision + 1}
	return nil
}

func uploadDirectory() (string, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(cache, "SyncVoice", "uploads"), nil
}

func NewUpload() (*os.File, error) { return NewUploadFor(0, DefaultPolicy().ReserveMiB) }
func NewUploadFor(size, reserveMiB int64) (*os.File, error) {
	dir, err := uploadDirectory()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	if err := ensureSpace(dir, size, reserveMiB); err != nil {
		return nil, err
	}
	return os.OpenFile(filepath.Join(dir, stagingName()), os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
}

func stagingName() string { return stagingPrefix + rand.Text() + ".part" }

func cleanStaging(path string) {
	if path == "" {
		return
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return
	}
	defer root.Close()
	dir, err := root.Open(".")
	if err != nil {
		return
	}
	defer dir.Close()
	expired := time.Now().Add(-24 * time.Hour)
	for {
		entries, err := dir.ReadDir(128)
		for _, entry := range entries {
			id, ok := strings.CutPrefix(entry.Name(), stagingPrefix)
			if ext := filepath.Ext(id); ext != ".part" {
				id = strings.TrimSuffix(id, ext)
			}
			id, suffix := strings.CutSuffix(id, ".part")
			if !ok || !suffix || len(id) != 26 || strings.ContainsFunc(id, func(r rune) bool {
				return (r < 'A' || r > 'Z') && (r < '2' || r > '7')
			}) {
				continue
			}
			info, err := entry.Info()
			if err == nil && info.Mode().IsRegular() && info.ModTime().Before(expired) {
				root.Remove(entry.Name())
			}
		}
		if err != nil {
			return
		}
	}
}

// Stage writes a complete file out of view of readers of the final file name.
func (f Folder) Stage(src io.Reader, original, extension string) (*Staged, error) {
	return f.StageWithReserve(src, original, extension, 0, DefaultPolicy().ReserveMiB)
}
func (f Folder) StageWithReserve(src io.Reader, original, extension string, size, reserveMiB int64) (*Staged, error) {
	if f.Path == "" {
		return nil, fs.ErrNotExist
	}
	if len(extension) < 2 || len(extension) > 8 || extension[0] != '.' ||
		strings.ContainsFunc(extension[1:], func(r rune) bool { return r < 'a' || r > 'z' }) {
		return nil, fs.ErrInvalid
	}
	if err := f.Prepare(); err != nil {
		return nil, err
	}
	if err := ensureSpace(f.Path, size, reserveMiB); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(f.Path)
	if err != nil {
		return nil, err
	}
	temp := stagingName() + extension
	file, err := root.OpenFile(temp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		root.Close()
		return nil, err
	}
	stem := fileStem(original, extension)
	staged := &Staged{root: root, temp: temp, stem: stem, extension: extension}
	_, copyErr := io.Copy(file, src)
	var syncErr error
	if copyErr == nil {
		syncErr = file.Sync()
	}
	if err := errors.Join(copyErr, syncErr, file.Close()); err != nil {
		staged.Close()
		return nil, err
	}
	return staged, nil
}

type Staged struct {
	root      *os.Root
	temp      string
	stem      string
	extension string
}

func (s *Staged) Name() string { return s.stem + s.extension }
func (s *Staged) Path() string { return filepath.Join(s.root.Name(), s.temp) }
func (s *Staged) Close() {
	s.root.Remove(s.temp)
	s.root.Close()
}

func (s *Staged) Publish() (string, error) {
	name := s.stem + s.extension
	for i := 2; i <= 1000; i++ {
		err := publish(s.root, s.temp, name)
		if err == nil {
			return name, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return "", err
		}
		name = fmt.Sprintf("%s (%d)%s", s.stem, i, s.extension)
	}
	return "", fs.ErrExist
}

func fileStem(original, extension string) string {
	base := filepath.Base(strings.ReplaceAll(original, "\\", "/"))
	oldExt := filepath.Ext(base)
	fallback := "document"
	if extension == ".png" || extension == ".jpg" || extension == ".jpeg" {
		fallback = "image"
	}
	stem := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '_'
		}
		return r
	}, strings.TrimSuffix(base, oldExt))
	if runes := []rune(stem); len(runes) > 55 {
		stem = string(runes[:55])
	}
	stem = strings.Trim(stem, " .")
	if stem == "" {
		stem = fallback
	}
	if !filepath.IsLocal(stem + extension) {
		stem = fallback + "-" + stem
	}
	return stem
}
