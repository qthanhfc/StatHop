package updates

import (
	"crypto/ed25519"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
)

// releaseKeys holds the public keys that may sign a release, one on each line.
// cmd/stathop-release writes it. The private key stays with the maintainer and
// never reaches GitHub, so someone who takes over the GitHub account still
// cannot make StatHop install anything.
//
//go:embed release-keys.txt
var releaseKeys string

// SignatureSuffix is added to the name of a ZIP for its signature.
const SignatureSuffix = ".sig"

const (
	statementTitle = "StatHop update 1"
	maxSignature   = 2 << 10
)

// Statement is what a signature confirms. It names the version, so an old ZIP
// cannot return under a newer tag.
type Statement struct {
	Tag, Asset string
	Size       int64
	SHA256     string // lower-case hex
}

func (s Statement) text() string {
	return strings.Join([]string{statementTitle, s.Tag, s.Asset, strconv.FormatInt(s.Size, 10), s.SHA256, ""}, "\n")
}

// Sign returns the content of the signature file.
func Sign(key ed25519.PrivateKey, s Statement) string {
	text := s.text()
	return text + base64.StdEncoding.EncodeToString(ed25519.Sign(key, []byte(text))) + "\n"
}

// Assets are the names of all packages of a release, or none when the tag is not
// a version.
func Assets(tag string) (names []string) {
	if _, ok := parseVersion(tag); !ok {
		return nil
	}
	for _, system := range [][2]string{{"windows", "amd64"}, {"darwin", "arm64"}, {"darwin", "amd64"}, {"linux", "amd64"}, {"linux", "arm64"}} {
		names = append(names, assetName(tag, system[0], system[1]))
	}
	return names
}

// AssetURL is where a published file of a release is.
func AssetURL(tag, name string) string { return repository + "/releases/download/" + tag + "/" + name }

// EditURL is the page where the maintainer adds files to a release.
func EditURL(tag string) string { return repository + "/releases/edit/" + tag }

var errSignature = errors.New("the update has no valid signature")

// Verify reads a signature file and checks it with one of the keys.
func Verify(keys []ed25519.PublicKey, file []byte) (Statement, error) {
	if len(file) > maxSignature {
		return Statement{}, errSignature
	}
	// Some tools add carriage returns to text files.
	lines := strings.Split(strings.TrimRight(strings.ReplaceAll(string(file), "\r\n", "\n"), "\n"), "\n")
	if len(lines) != 6 || lines[0] != statementTitle {
		return Statement{}, errSignature
	}
	size, err := strconv.ParseInt(lines[3], 10, 64)
	sum, hexErr := hex.DecodeString(lines[4])
	signature, base64Err := base64.StdEncoding.DecodeString(lines[5])
	if errors.Join(err, hexErr, base64Err) != nil || size <= 0 || len(sum) != 32 || len(signature) != ed25519.SignatureSize {
		return Statement{}, errSignature
	}
	s := Statement{Tag: lines[1], Asset: lines[2], Size: size, SHA256: lines[4]}
	for _, key := range keys {
		if ed25519.Verify(key, []byte(s.text()), signature) {
			return s, nil
		}
	}
	return Statement{}, errSignature
}

// ParseKeys reads release-keys.txt. Lines that start with # are comments.
func ParseKeys(text string) []ed25519.PublicKey {
	var keys []ed25519.PublicKey
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if key, err := base64.StdEncoding.DecodeString(line); err == nil && len(key) == ed25519.PublicKeySize {
			keys = append(keys, key)
		}
	}
	return keys
}

// ReleaseKeys are the keys that this build trusts.
func ReleaseKeys() []ed25519.PublicKey { return ParseKeys(releaseKeys) }
