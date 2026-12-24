package updates

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const (
	testTag   = "v1.1.0"
	testAsset = "StatHop-v1.1.0-windows-x64.zip"
)

func testKey(seed byte) ed25519.PrivateKey {
	return ed25519.NewKeyFromSeed(bytes.Repeat([]byte{seed}, ed25519.SeedSize))
}

func publicKeys(keys ...ed25519.PrivateKey) (result []ed25519.PublicKey) {
	for _, key := range keys {
		result = append(result, key.Public().(ed25519.PublicKey))
	}
	return result
}

func testArchive(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buffer bytes.Buffer
	archive := zip.NewWriter(&buffer)
	for _, name := range slices.Sorted(maps.Keys(files)) {
		file, err := archive.Create(name)
		if err == nil {
			_, err = file.Write([]byte(files[name]))
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func statement(archive []byte) Statement {
	sum := sha256.Sum256(archive)
	return Statement{Tag: testTag, Asset: testAsset, Size: int64(len(archive)), SHA256: hex.EncodeToString(sum[:])}
}

// offer serves an archive and its signature like GitHub.
func offer(t *testing.T, archive []byte, signature string) (Package, *http.Client) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, SignatureSuffix) {
			_, _ = w.Write([]byte(signature))
			return
		}
		_, _ = w.Write(archive)
	}))
	t.Cleanup(server.Close)
	url := server.URL + "/" + testAsset
	return Package{Tag: testTag, asset: testAsset, url: url, signatureURL: url + SignatureSuffix,
		size: int64(len(archive)), keys: publicKeys(testKey(1))}, server.Client()
}

func writeFiles(t *testing.T, folder string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		path := filepath.Join(folder, filepath.FromSlash(name))
		if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, []byte(content), 0o600)); err != nil {
			t.Fatal(err)
		}
	}
}

func readFiles(t *testing.T, folder string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(folder, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		content, err := os.ReadFile(path)
		name, _ := filepath.Rel(folder, path)
		files[filepath.ToSlash(name)] = string(content)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func newRelease() map[string]string {
	return map[string]string{
		"StatHop.exe": "new program", "README.md": "new guide", "docs/advanced.md": "new guide", "LICENSE": "new",
		"THIRD-PARTY-NOTICES.txt":      "new notices",
		"youtube-filter/manifest.json": "new", "youtube-filter/ad-rules.json": "new", "youtube-filter/player.js": "new", "youtube-filter/added.js": "new",
	}
}

func TestUpdateReplacesOnlyWhatBelongsToStatHop(t *testing.T) {
	archive := testArchive(t, newRelease())
	p, client := offer(t, archive, Sign(testKey(1), statement(archive)))
	folder := t.TempDir()
	before := map[string]string{
		// The user renamed the program and keeps other things beside it.
		"My StatHop.exe": "old program", "docs/thesis.txt": "mine", "README.md": "mine", "photo.jpg": "mine",
		"THIRD-PARTY-NOTICES.txt":      "old notices",
		"youtube-filter/manifest.json": "old", "youtube-filter/ad-rules.json": "old", "youtube-filter/player.js": "old", "youtube-filter/removed.js": "old",
	}
	writeFiles(t, folder, before)
	program := filepath.Join(folder, "My StatHop.exe")
	var progress []int
	r, err := p.prepare(context.Background(), program, func(percent int) { progress = append(progress, percent) }, client)
	if err != nil {
		t.Fatal(err)
	}
	if len(progress) == 0 || progress[len(progress)-1] != 100 {
		t.Errorf("progress = %v", progress)
	}
	if content, _ := os.ReadFile(program); string(content) != "old program" {
		t.Fatal("Prepare changed the program")
	}
	if err := r.Apply(); err != nil {
		t.Fatal(err)
	}
	after := map[string]string{
		"My StatHop.exe": "new program", "docs/thesis.txt": "mine", "README.md": "mine", "photo.jpg": "mine",
		"THIRD-PARTY-NOTICES.txt":      "new notices",
		"youtube-filter/manifest.json": "new", "youtube-filter/ad-rules.json": "new", "youtube-filter/player.js": "new", "youtube-filter/added.js": "new",
	}
	visible := func() map[string]string {
		files := readFiles(t, folder)
		maps.DeleteFunc(files, func(name, _ string) bool { return strings.HasPrefix(name, ".stathop-update-") })
		return files
	}
	if got := visible(); !maps.Equal(got, after) {
		t.Errorf("after the update: %v", got)
	}
	if err := r.Rollback(); err != nil {
		t.Fatal(err)
	}
	if got := visible(); !maps.Equal(got, before) {
		t.Errorf("after returning: %v", got)
	}
	if CleanUp(program) {
		t.Error("the old version is still there")
	}
	if got := readFiles(t, folder); !maps.Equal(got, before) {
		t.Errorf("after cleaning up: %v", got)
	}
}

func TestUpdateOfAProgramAlone(t *testing.T) {
	archive := testArchive(t, newRelease())
	p, client := offer(t, archive, Sign(testKey(1), statement(archive)))
	folder := t.TempDir()
	// These share a name with parts of the release but are not StatHop's.
	other := map[string]string{"StatHop.exe": "old program", "youtube-filter/notes.txt": "mine", "THIRD-PARTY-NOTICES.txt/a": "mine"}
	writeFiles(t, folder, other)
	program := filepath.Join(folder, "StatHop.exe")
	r, err := p.prepare(context.Background(), program, nil, client)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Apply(); err != nil {
		t.Fatal(err)
	}
	r.Discard()
	other["StatHop.exe"] = "new program"
	if got := readFiles(t, folder); !maps.Equal(got, other) {
		t.Errorf("files = %v", got)
	}
}

func TestUpdateKeepsAnUnchangedExtension(t *testing.T) {
	archive := testArchive(t, newRelease())
	p, client := offer(t, archive, Sign(testKey(1), statement(archive)))
	folder := t.TempDir()
	files := newRelease()
	files["StatHop.exe"], files["youtube-filter/_metadata/chrome"] = "old program", "data"
	writeFiles(t, folder, files)
	r, err := p.prepare(context.Background(), filepath.Join(folder, "StatHop.exe"), nil, client)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Apply(); err != nil {
		t.Fatal(err)
	}
	r.Discard()
	files["StatHop.exe"] = "new program"
	if got := readFiles(t, folder); !maps.Equal(got, files) {
		t.Errorf("files = %v", got)
	}
}

// A virus scanner can remove the new program before it starts.
func TestReturnAfterTheNewProgramDisappears(t *testing.T) {
	archive := testArchive(t, newRelease())
	p, client := offer(t, archive, Sign(testKey(1), statement(archive)))
	program := filepath.Join(t.TempDir(), "StatHop.exe")
	writeFiles(t, filepath.Dir(program), map[string]string{"StatHop.exe": "old program"})
	r, err := p.prepare(context.Background(), program, nil, client)
	if err == nil {
		err = errors.Join(r.Apply(), os.Remove(program), r.Rollback())
	}
	if content, _ := os.ReadFile(program); err != nil || string(content) != "old program" {
		t.Errorf("program = %q, error = %v", content, err)
	}
}

func TestUpdateRefusesAnythingUnsigned(t *testing.T) {
	good := testArchive(t, newRelease())
	valid := statement(good)
	other := func(change func(*Statement)) string {
		s := valid
		change(&s)
		return Sign(testKey(1), s)
	}
	for name, tc := range map[string]struct {
		archive   []byte
		signature string
	}{
		"no signature":   {good, ""},
		"error page":     {good, "<html>Not found</html>"},
		"another key":    {good, Sign(testKey(2), valid)},
		"another ZIP":    {testArchive(t, map[string]string{"StatHop.exe": "bad program"}), Sign(testKey(1), valid)},
		"older version":  {good, other(func(s *Statement) { s.Tag = "v0.9.0" })},
		"other asset":    {good, other(func(s *Statement) { s.Asset = "StatHop-v1.1.0-linux-x64.zip" })},
		"other hash":     {good, other(func(s *Statement) { s.SHA256 = strings.Repeat("0", 64) })},
		"changed tag":    {good, strings.Replace(other(func(s *Statement) { s.Tag = "v0.9.0" }), "v0.9.0", testTag, 1)},
		"extra lines":    {good, Sign(testKey(1), valid) + "more\n"},
		"path outside":   signedArchive(t, map[string]string{"StatHop.exe": "x", "../evil.exe": "x"}),
		"windows path":   signedArchive(t, map[string]string{"StatHop.exe": "x", `youtube-filter\..\..\evil.exe`: "x"}),
		"drive path":     signedArchive(t, map[string]string{"StatHop.exe": "x", "C:/evil.exe": "x"}),
		"no program":     signedArchive(t, map[string]string{"README.md": "x"}),
		"program folder": signedArchive(t, map[string]string{"StatHop.exe/a": "x"}),
	} {
		t.Run(name, func(t *testing.T) {
			p, client := offer(t, tc.archive, tc.signature)
			folder := t.TempDir()
			before := map[string]string{"StatHop.exe": "old program"}
			writeFiles(t, folder, before)
			if r, err := p.prepare(context.Background(), filepath.Join(folder, "StatHop.exe"), nil, client); err == nil || r != nil {
				t.Error("the update was accepted")
			}
			entries, _ := os.ReadDir(folder)
			if got := readFiles(t, folder); !maps.Equal(got, before) || len(entries) != 1 {
				t.Errorf("left behind: %v", entries)
			}
		})
	}
}

func signedArchive(t *testing.T, files map[string]string) struct {
	archive   []byte
	signature string
} {
	archive := testArchive(t, files)
	return struct {
		archive   []byte
		signature string
	}{archive, Sign(testKey(1), statement(archive))}
}

func TestUpdateStopsOnRequestAndOnServerErrors(t *testing.T) {
	archive := testArchive(t, newRelease())
	p, client := offer(t, archive, Sign(testKey(1), statement(archive)))
	program := filepath.Join(t.TempDir(), "StatHop.exe")
	writeFiles(t, filepath.Dir(program), map[string]string{"StatHop.exe": "old"})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := p.prepare(ctx, program, nil, client); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled: %v", err)
	}
	p.signatureURL = strings.Replace(p.signatureURL, "http://", "http://nobody.invalid/", 1)
	if _, err := p.prepare(context.Background(), program, nil, client); err == nil {
		t.Error("an unreachable server was accepted")
	}
	p.signatureURL = ""
	if _, err := p.prepare(context.Background(), filepath.Join(t.TempDir(), "missing", "StatHop.exe"), nil, client); !errors.Is(err, ErrFolder) {
		t.Errorf("folder: %v", err)
	}
}

func TestSignatureSurvivesWindowsLineEndings(t *testing.T) {
	file := Sign(testKey(1), statement([]byte("zip")))
	for _, text := range []string{file, strings.ReplaceAll(file, "\n", "\r\n"), strings.TrimSpace(file)} {
		if s, err := Verify(publicKeys(testKey(2), testKey(1)), []byte(text)); err != nil || s != statement([]byte("zip")) {
			t.Errorf("Verify(%q) = %+v, %v", text, s, err)
		}
	}
	if _, err := Verify(nil, []byte(file)); err == nil {
		t.Error("a build without keys accepted a signature")
	}
}

func TestReleaseKeysAreReadable(t *testing.T) {
	lines := 0
	for line := range strings.Lines(releaseKeys) {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			lines++
		}
	}
	if keys := ReleaseKeys(); len(keys) != lines {
		t.Errorf("read %d of %d keys", len(keys), lines)
	}
}

func TestInstallIsOfferedOnlyForASignedWindowsRelease(t *testing.T) {
	keys := publicKeys(testKey(1))
	type asset struct {
		Name  string `json:"name"`
		URL   string `json:"browser_download_url"`
		State string `json:"state"`
		Size  int    `json:"size"`
	}
	base := repository + "/releases/download/" + testTag + "/"
	archive := asset{testAsset, base + testAsset, "uploaded", 100}
	signature := asset{testAsset + ".sig", base + testAsset + ".sig", "uploaded", 300}
	for name, tc := range map[string]struct {
		installed, goos string
		keys            []ed25519.PublicKey
		assets          []asset
		want            bool
	}{
		"signed":           {"v1.0.0", "windows", keys, []asset{archive, signature}, true},
		"signature first":  {"v1.0.0", "windows", keys, []asset{signature, archive}, true},
		"not signed yet":   {"v1.0.0", "windows", keys, []asset{archive}, false},
		"foreign address":  {"v1.0.0", "windows", keys, []asset{archive, {testAsset + ".sig", "https://example.com/a.sig", "uploaded", 300}}, false},
		"build has no key": {"v1.0.0", "windows", nil, []asset{archive, signature}, false},
		"same version":     {testTag, "windows", keys, []asset{archive, signature}, false},
		"newer installed":  {"v1.2.0", "windows", keys, []asset{archive, signature}, false},
		"linux":            {"v1.0.0", "linux", keys, []asset{archive, signature}, false},
	} {
		body, _ := json.Marshal(map[string]any{"tag_name": testTag, "assets": tc.assets})
		got := check(context.Background(), tc.installed, tc.goos, "amd64", false, tc.keys, responseClient(http.StatusOK, string(body)))
		if (got.Package != nil) != tc.want {
			t.Errorf("%s: package = %+v", name, got.Package)
		}
		if tc.want && (got.Package.url != archive.URL || got.Package.signatureURL != signature.URL || got.Package.size != 100 || got.Package.Tag != testTag) {
			t.Errorf("%s: package = %+v", name, got.Package)
		}
	}
}
