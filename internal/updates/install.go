package updates

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const (
	maxArchive  = 200 << 20
	maxUnpacked = 600 << 20
	maxEntries  = 2000
	// A connection that stays silent for this long is given up.
	downloadSilence = 45 * time.Second
	stagePattern    = ".stathop-update-*"
	archiveProgram  = "StatHop.exe"
)

// Package is a newer version that StatHop can install by itself.
type Package struct {
	Tag          string
	asset        string
	url          string
	signatureURL string
	size         int64
	keys         []ed25519.PublicKey
}

// ErrFolder means that StatHop may not write to its own folder.
var ErrFolder = errors.New("the StatHop folder cannot be changed")

// Prepare downloads the package, checks it and unpacks it beside the program.
// Nothing in use changes before Apply.
func (p Package) Prepare(ctx context.Context, program string, progress func(percent int)) (*Replacement, error) {
	return p.prepare(ctx, program, progress, &http.Client{CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) >= 5 || r.URL.Scheme != "https" {
			return errors.New("unexpected redirect")
		}
		return nil
	}})
}

func (p Package) prepare(ctx context.Context, program string, progress func(int), client *http.Client) (_ *Replacement, err error) {
	// The new files must be on the same drive as the old ones to change places
	// in one step. This also shows early whether the folder can be changed.
	stage, err := os.MkdirTemp(filepath.Dir(program), stagePattern)
	if err != nil {
		return nil, errors.Join(ErrFolder, err)
	}
	r := &Replacement{program: program, stage: stage}
	defer func() {
		if err != nil {
			r.Discard()
		}
	}()
	var signature strings.Builder
	if err = download(ctx, client, p.signatureURL, maxSignature, &signature, nil); err != nil {
		return nil, err
	}
	signed, err := Verify(p.keys, []byte(signature.String()))
	if err != nil {
		return nil, err
	}
	if signed.Tag != p.Tag || signed.Asset != p.asset || signed.Size != p.size || signed.Size > maxArchive {
		return nil, errSignature
	}
	archive, err := os.OpenFile(filepath.Join(stage, "update.zip"), os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o600)
	if err != nil {
		return nil, errors.Join(ErrFolder, err)
	}
	defer archive.Close()
	sum := sha256.New()
	last := -1
	err = download(ctx, client, p.url, signed.Size, io.MultiWriter(archive, sum), func(done int64) {
		if percent := int(done * 100 / signed.Size); percent != last && progress != nil {
			last = percent
			progress(percent)
		}
	})
	if err != nil {
		return nil, err
	}
	if size, seekErr := archive.Seek(0, io.SeekCurrent); seekErr != nil || size != signed.Size || hex.EncodeToString(sum.Sum(nil)) != signed.SHA256 {
		return nil, errors.New("the download is damaged")
	}
	if err = r.unpack(archive, signed.Size); err != nil {
		return nil, err
	}
	return r, nil
}

// download copies at most limit bytes and fails when there are more.
func download(ctx context.Context, client *http.Client, address string, limit int64, to io.Writer, progress func(int64)) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	silence := time.AfterFunc(downloadSilence, func() { cancel(errors.New("the download stopped")) })
	defer silence.Stop()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return err
	}
	request.Header.Set("User-Agent", "StatHop/"+Version)
	response, err := client.Do(request)
	if err != nil {
		return cause(ctx, err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("download: %s", response.Status)
	}
	buffer := make([]byte, 64<<10)
	var done int64
	for {
		n, err := response.Body.Read(buffer)
		silence.Reset(downloadSilence)
		if done += int64(n); done > limit {
			return errors.New("the download is larger than expected")
		}
		if n > 0 {
			if _, failed := to.Write(buffer[:n]); failed != nil {
				return failed
			}
			if progress != nil {
				progress(done)
			}
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return cause(ctx, err)
		}
	}
}

func cause(ctx context.Context, err error) error {
	if reason := context.Cause(ctx); reason != nil {
		return reason
	}
	return err
}

// Replacement is a checked new version, ready to change places with the old one.
type Replacement struct {
	program string
	stage   string
	names   []string // unpacked files and folders to put in place
	done    []string
}

func (r *Replacement) fresh(name string) string { return filepath.Join(r.stage, "new", name) }
func (r *Replacement) old(name string) string   { return filepath.Join(r.stage, "old", name) }

// target is where a name from the archive belongs. People may have renamed the
// program.
func (r *Replacement) target(name string) string {
	if name == archiveProgram {
		return r.program
	}
	return filepath.Join(filepath.Dir(r.program), name)
}

// companions are the other parts that an update replaces, with files that show
// that the existing one belongs to StatHop. Someone may keep StatHop.exe on the
// desktop beside a docs folder of their own, so the guides stay as they are.
var companions = map[string][]string{
	"youtube-filter":          {"manifest.json", "ad-rules.json", "player.js"},
	"THIRD-PARTY-NOTICES.txt": nil,
}

func (r *Replacement) wants(name string) bool {
	if name == archiveProgram {
		return true
	}
	marks, known := companions[name]
	existing, err := os.Lstat(r.target(name))
	if !known || err != nil || existing.IsDir() != (marks != nil) || !existing.IsDir() && !existing.Mode().IsRegular() {
		return false
	}
	for _, mark := range marks {
		if _, err := os.Stat(filepath.Join(r.target(name), mark)); err != nil {
			return false
		}
	}
	return true
}

// unpack takes the program and its companions out of the archive.
func (r *Replacement) unpack(archive io.ReaderAt, size int64) error {
	files, err := zip.NewReader(archive, size)
	if err != nil {
		return err
	}
	if len(files.File) > maxEntries {
		return errors.New("the update has too many files")
	}
	left := int64(maxUnpacked)
	wanted := map[string]bool{}
	for _, file := range files.File {
		name := strings.ReplaceAll(file.Name, `\`, "/")
		clean := path.Clean(name)
		if !filepath.IsLocal(filepath.FromSlash(clean)) || strings.Contains(clean, ":") {
			return fmt.Errorf("unexpected file name %q in the update", file.Name)
		}
		top, _, nested := strings.Cut(clean, "/")
		folder := strings.HasSuffix(name, "/")
		if (nested || folder) != (companions[top] != nil) {
			continue // Guides, or something that a later version adds.
		}
		take, known := wanted[top]
		if !known {
			take = r.wants(top)
			wanted[top] = take
			if take {
				r.names = append(r.names, top)
			}
		}
		if !take {
			continue
		}
		destination := r.fresh(filepath.FromSlash(clean))
		if folder {
			if err := os.MkdirAll(destination, 0o755); err != nil {
				return err
			}
			continue
		}
		if !file.Mode().IsRegular() {
			return fmt.Errorf("unexpected file %q in the update", file.Name)
		}
		written, err := unpackFile(file, destination, left)
		if err != nil {
			return err
		}
		left -= written
	}
	if !wanted[archiveProgram] {
		return errors.New("the update has no program")
	}
	return nil
}

func unpackFile(file *zip.File, destination string, limit int64) (written int64, err error) {
	from, err := file.Open()
	if err != nil {
		return 0, err
	}
	defer from.Close()
	if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
		return 0, err
	}
	to, err := os.OpenFile(destination, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o755)
	if err != nil {
		return 0, err
	}
	written, err = io.Copy(to, io.LimitReader(from, limit+1))
	if err == nil && written > limit {
		err = errors.New("the update is too large")
	}
	if err == nil {
		err = to.Sync()
	}
	return written, errors.Join(err, to.Close())
}

// Apply puts the new version in place. Windows lets a running program move, so
// this works while StatHop still runs. On an error, everything is as before.
func (r *Replacement) Apply() error {
	if err := os.MkdirAll(filepath.Join(r.stage, "old"), 0o755); err != nil {
		return err
	}
	if err := r.swap(archiveProgram, 4*time.Second); err != nil {
		return err
	}
	for _, name := range r.names {
		// The browser extension is not worth a failed update, and Chrome keeps
		// its own data in that folder.
		if name != archiveProgram && !r.unchanged(name) {
			_ = r.swap(name, 500*time.Millisecond)
		}
	}
	return nil
}

// unchanged reports whether every new file of a companion is already there.
func (r *Replacement) unchanged(name string) bool {
	return filepath.WalkDir(r.fresh(name), func(file string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		relative, err := filepath.Rel(r.fresh(name), file)
		if err != nil {
			return err
		}
		new, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		old, err := os.ReadFile(filepath.Join(r.target(name), relative))
		if err == nil && !bytes.Equal(new, old) {
			err = errors.New("different")
		}
		return err
	}) == nil
}

func (r *Replacement) swap(name string, patience time.Duration) error {
	if err := move(r.target(name), r.old(name), patience); err != nil {
		return err
	}
	if err := move(r.fresh(name), r.target(name), patience); err != nil {
		return errors.Join(err, move(r.old(name), r.target(name), patience))
	}
	r.done = append(r.done, name)
	return nil
}

// Rollback returns to the old version after Apply.
func (r *Replacement) Rollback() error {
	var problems []error
	for _, name := range slices.Backward(r.done) {
		err := move(r.target(name), r.fresh(name), 4*time.Second)
		if err == nil || errors.Is(err, os.ErrNotExist) { // A virus scanner may have removed it.
			err = move(r.old(name), r.target(name), 4*time.Second)
		}
		problems = append(problems, err)
	}
	r.done = nil
	return errors.Join(problems...)
}

// move retries for a moment, because a virus scanner may hold a new file.
func move(from, to string, patience time.Duration) error {
	deadline := time.Now().Add(patience)
	for {
		err := os.Rename(from, to)
		if err == nil || errors.Is(err, os.ErrNotExist) || time.Now().After(deadline) {
			return err
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// Discard removes what Prepare left behind.
func (r *Replacement) Discard() { _ = os.RemoveAll(r.stage) }

// Program is the path that stays the same through an update.
func (r *Replacement) Program() string { return r.program }

// CleanUp removes old versions beside the program. The version that just made
// room may still be running, so call it again later.
func CleanUp(program string) (left bool) {
	stages, _ := filepath.Glob(filepath.Join(filepath.Dir(program), stagePattern))
	for _, stage := range stages {
		if os.RemoveAll(stage) != nil {
			left = true
		}
	}
	return left
}
