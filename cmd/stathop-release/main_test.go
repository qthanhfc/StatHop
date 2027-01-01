package main

import (
	"archive/zip"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"stathop/internal/updates"
)

func answers(values ...string) passwordReader {
	return func(string) (string, error) {
		if len(values) == 0 {
			return "", errors.New("asked too often")
		}
		value := values[0]
		values = values[1:]
		return value, nil
	}
}

func writeArchive(t *testing.T, name string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "a.zip")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	archive := zip.NewWriter(file)
	if _, err := archive.Create(name); err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(archive.Close(), file.Close()); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCreateKeyThenSign(t *testing.T) {
	root := t.TempDir()
	keys := filepath.Join(root, "internal", "updates", "release-keys.txt")
	if err := errors.Join(os.MkdirAll(filepath.Dir(keys), 0o755), os.WriteFile(keys, []byte("# keys\r\n"), 0o600)); err != nil {
		t.Fatal(err)
	}
	t.Chdir(filepath.Dir(keys))
	private := filepath.Join(t.TempDir(), "new", "signing.key")
	const password = "mật khẩu dài"
	if err := createKey(private, answers("short"), io.Discard); err == nil {
		t.Error("a short password was accepted")
	}
	if err := createKey(private, answers(password, password+"x"), io.Discard); err == nil {
		t.Error("two different passwords were accepted")
	}
	if err := createKey(private, answers(password, password), io.Discard); err != nil {
		t.Fatal(err)
	}
	if err := createKey(private, answers(password, password), io.Discard); err == nil {
		t.Error("the existing key was replaced")
	}
	content, _ := os.ReadFile(keys)
	public := updates.ParseKeys(string(content))
	if len(public) != 1 || !strings.HasSuffix(string(content), "\r\n") {
		t.Fatalf("release-keys.txt = %q", content)
	}
	sealed, _ := os.ReadFile(private)
	if strings.Contains(string(sealed), password) {
		t.Error("the password is in the file")
	}

	out := t.TempDir()
	archive := writeArchive(t, "StatHop.exe")
	if err := signRelease(context.Background(), private, "v1.2.3", archive, out, answers("wrong password"), io.Discard); err == nil {
		t.Error("a wrong password was accepted")
	}
	var text strings.Builder
	if err := signRelease(context.Background(), private, "v1.2.3", archive, out, answers(password), &text); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(text.String(), "Chú ý") {
		t.Error("the new key is reported as unknown")
	}
	signature, _ := os.ReadFile(filepath.Join(out, "StatHop-v1.2.3-windows-x64.zip.sig"))
	s, err := updates.Verify(public, signature)
	if err != nil || s.Tag != "v1.2.3" || s.Asset != "StatHop-v1.2.3-windows-x64.zip" {
		t.Errorf("signature = %+v, %v", s, err)
	}
	for _, bad := range []struct{ tag, zip string }{{"1.2.3", archive}, {"../v1.2.3", archive}, {"v1.2.3", writeArchive(t, "dist/StatHop.exe")}} {
		if err := signRelease(context.Background(), private, bad.tag, bad.zip, out, answers(password), io.Discard); err == nil {
			t.Errorf("signed %+v", bad)
		}
	}
}

func TestDamagedKeyFile(t *testing.T) {
	for _, text := range []string{"", keyTitle, keyTitle + "\nAAAA\n", keyTitle + "\n?\n", "other\nAAAA\n"} {
		if _, err := openKey([]byte(text), "x"); err == nil {
			t.Errorf("opened %q", text)
		}
	}
}

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestSignOnlyThePublishedPackage(t *testing.T) {
	content, err := os.ReadFile(writeArchive(t, "StatHop.exe"))
	if err != nil {
		t.Fatal(err)
	}
	path := writeArchive(t, "StatHop.exe")
	want, err := describe(path, "v1.2.3", "a.zip")
	if err != nil {
		t.Fatal(err)
	}
	sum := want.SHA256
	client := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		body, code := string(content), http.StatusOK
		if strings.HasSuffix(r.URL.Path, ".sha256") {
			body = strings.ToUpper(sum) + "  a.zip\r\n"
		}
		if !strings.HasPrefix(r.URL.String(), "https://github.com/qthanhfc/StatHop/releases/download/v1.2.3/a.zip") {
			code = http.StatusNotFound
		}
		return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})}
	if s, err := fetch(context.Background(), client, "v1.2.3", "a.zip"); err != nil || s != want {
		t.Errorf("fetch = %+v, %v", s, err)
	}
	sum = strings.Repeat("0", 64)
	if _, err := fetch(context.Background(), client, "v1.2.3", "a.zip"); err == nil {
		t.Error("a different SHA-256 was accepted")
	}
	if _, err := fetch(context.Background(), client, "v1.2.4", "a.zip"); err == nil {
		t.Error("a missing release was accepted")
	}
}

func TestSignAllPackagesOfARelease(t *testing.T) {
	programs := map[string]string{
		"StatHop-v1.2.3-windows-x64.zip": "StatHop.exe",
		"StatHop-v1.2.3-macos-arm64.zip": "StatHop.app/Contents/MacOS/stathop",
		"StatHop-v1.2.3-macos-x64.zip":   "StatHop.app/Contents/MacOS/stathop",
		"StatHop-v1.2.3-linux-x64.zip":   "stathop",
		"StatHop-v1.2.3-linux-arm64.zip": "stathop",
	}
	names := updates.Assets("v1.2.3")
	if len(names) != len(programs) {
		t.Fatal(names)
	}
	for _, name := range names {
		if _, err := describe(writeArchive(t, programs[name]), "v1.2.3", name); err != nil {
			t.Error(name, err)
		}
		if _, err := describe(writeArchive(t, "other/"+programs[name]), "v1.2.3", name); err == nil {
			t.Error(name, "without its program was accepted")
		}
	}
}
