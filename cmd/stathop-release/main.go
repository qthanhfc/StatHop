// Command stathop-release signs the packages of a published release, so
// that StatHop can install it with one click. Only the maintainer uses it. The
// private key stays on the maintainer's PC, protected by a password.
package main

import (
	"bufio"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"stathop/internal/updates"
)

const usage = `StatHop – ký bản phát hành

  stathop-release key            Tạo khóa ký. Chỉ làm một lần.
  stathop-release sign v1.0.0    Tải các bản đã phát hành từ GitHub rồi ký.

Khóa riêng được cất tại:
  %s

`

func main() {
	keyPath := flag.String("key", defaultKeyPath(), "tệp chứa khóa riêng")
	archive := flag.String("zip", "", "ký tệp ZIP này thay vì tải từ GitHub")
	out := flag.String("out", "", "thư mục lưu tệp chữ ký")
	flag.Usage = func() { fmt.Fprintf(os.Stderr, usage, *keyPath) }
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	var err error
	switch args := flag.Args(); {
	case len(args) == 1 && args[0] == "key":
		err = createKey(*keyPath, readPassword, os.Stdout)
	case len(args) == 2 && args[0] == "sign":
		err = signRelease(ctx, *keyPath, args[1], *archive, *out, readPassword, os.Stdout)
	case len(args) == 0:
		err = menu(ctx, *keyPath)
	default:
		flag.Usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "\nLỗi:", err)
		os.Exit(1)
	}
}

// menu serves a double click in File Explorer, which gives no arguments.
func menu(ctx context.Context, keyPath string) error {
	defer func() {
		fmt.Print("\nNhấn Enter để đóng.")
		_, _ = readLine()
	}()
	fmt.Printf(usage, keyPath)
	var err error
	if _, missing := os.Stat(keyPath); missing != nil {
		fmt.Println("Chưa có khóa ký trên máy này.")
		err = createKey(keyPath, readPassword, os.Stdout)
	} else {
		fmt.Print("Phiên bản cần ký (ví dụ v1.0.0): ")
		var tag string
		if tag, err = readLine(); err == nil {
			err = signRelease(ctx, keyPath, tag, "", "", readPassword, os.Stdout)
		}
	}
	if err != nil {
		fmt.Println("\nLỗi:", err)
	}
	return nil
}

var input = bufio.NewReader(os.Stdin)

func readLine() (string, error) {
	line, err := input.ReadString('\n')
	if line = strings.TrimSpace(line); line != "" {
		err = nil
	}
	return line, err
}

func defaultKeyPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "signing.key"
	}
	return filepath.Join(dir, "StatHop-release", "signing.key")
}

type passwordReader func(prompt string) (string, error)

func createKey(path string, password passwordReader, out io.Writer) error {
	if _, err := os.Lstat(path); err == nil {
		return fmt.Errorf("đã có khóa tại %s. Không tạo khóa mới, vì các bản StatHop đã phát hành chỉ tin khóa cũ", path)
	}
	fmt.Fprintf(out, "Mật khẩu bảo vệ khóa, ít nhất %d ký tự. Chữ gõ vào sẽ không hiện ra.\n", minPassword)
	first, err := password("Mật khẩu: ")
	if err != nil {
		return err
	}
	if len([]rune(first)) < minPassword {
		return fmt.Errorf("mật khẩu cần ít nhất %d ký tự", minPassword)
	}
	second, err := password("Nhập lại: ")
	if err != nil {
		return err
	}
	if first != second {
		return errors.New("hai lần nhập không giống nhau")
	}
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	sealed, err := sealKey(private, first)
	if err != nil {
		return err
	}
	// Read it back before anyone depends on it.
	if again, err := openKey(sealed, second); err != nil || !again.Equal(private) {
		return errors.New("không đọc lại được khóa vừa tạo")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if err := writeNew(path, sealed); err != nil {
		return err
	}
	line := base64.StdEncoding.EncodeToString(public)
	fmt.Fprintf(out, "\nĐã tạo khóa riêng: %s\nHãy chép tệp này ra USB hoặc nơi an toàn khác và nhớ mật khẩu. Không gửi cho ai.\n", path)
	keys := publicKeyFile()
	if keys == "" {
		fmt.Fprintf(out, "\nThêm dòng này vào internal/updates/release-keys.txt:\n%s\n", line)
		return nil
	}
	if err := addPublicKey(keys, line); err != nil {
		return fmt.Errorf("chưa ghi được khóa công khai %s vào %s: %w", line, keys, err)
	}
	fmt.Fprintf(out, "\nĐã ghi khóa công khai vào:\n%s\nTệp này được phép đưa lên GitHub.\n", keys)
	return nil
}

// publicKeyFile finds the StatHop source folder from where the tool runs.
func publicKeyFile() string {
	starts := []string{}
	if dir, err := os.Getwd(); err == nil {
		starts = append(starts, dir)
	}
	if exe, err := os.Executable(); err == nil {
		starts = append(starts, filepath.Dir(exe))
	}
	for _, dir := range starts {
		for {
			file := filepath.Join(dir, "internal", "updates", "release-keys.txt")
			if _, err := os.Stat(file); err == nil {
				return file
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	return ""
}

func addPublicKey(path, line string) error {
	content, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	end := "\n"
	if strings.Contains(string(content), "\r\n") {
		end = "\r\n"
	}
	if len(content) > 0 && content[len(content)-1] != '\n' {
		content = append(content, end...)
	}
	return os.WriteFile(path, append(content, line+end...), 0o644)
}

func signRelease(ctx context.Context, keyPath, tag, archive, folder string, password passwordReader, out io.Writer) error {
	sealed, err := os.ReadFile(keyPath)
	if errors.Is(err, os.ErrNotExist) {
		return errors.New("chưa có khóa ký trên máy này. Hãy chạy: stathop-release key")
	}
	if err != nil {
		return err
	}
	names := updates.Assets(tag)
	if names == nil {
		return fmt.Errorf("%q không phải tên phiên bản, ví dụ đúng: v1.0.0", tag)
	}
	var statements []updates.Statement
	if archive != "" {
		name := filepath.Base(archive)
		if !slices.Contains(names, name) {
			name = names[0]
		}
		s, err := describe(archive, tag, name)
		if err != nil {
			return err
		}
		statements = append(statements, s)
	} else {
		ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
		defer cancel()
		for _, name := range names {
			fmt.Fprintf(out, "Đang tải %s từ GitHub…\n", name)
			s, err := fetch(ctx, releaseClient(), tag, name)
			if err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			statements = append(statements, s)
		}
	}
	for _, s := range statements {
		fmt.Fprintf(out, "\nPhiên bản:  %s\nTệp:        %s\nDung lượng: %d byte\nSHA-256:    %s\n", s.Tag, s.Asset, s.Size, s.SHA256)
	}
	fmt.Fprintln(out)
	text, err := password("Mật khẩu của khóa: ")
	if err != nil {
		return err
	}
	key, err := openKey(sealed, text)
	if err != nil {
		return err
	}
	public := key.Public().(ed25519.PublicKey)
	if !trusted(public) {
		fmt.Fprintln(out, "\nChú ý: khóa này chưa có trong internal/updates/release-keys.txt, nên StatHop sẽ không nhận chữ ký.")
	}
	fmt.Fprintln(out)
	for _, s := range statements {
		signature := updates.Sign(key, s)
		if _, err := updates.Verify([]ed25519.PublicKey{public}, []byte(signature)); err != nil {
			return err
		}
		file := filepath.Join(folder, s.Asset+updates.SignatureSuffix)
		if err := os.WriteFile(file, []byte(signature), 0o644); err != nil {
			return err
		}
		if full, err := filepath.Abs(file); err == nil {
			file = full
		}
		fmt.Fprintf(out, "Đã ký: %s\n", file)
	}
	if archive == "" {
		fmt.Fprintf(out, "\nĐưa cả %d tệp .sig lên bản phát hành: mở %s, kéo các tệp vào khung tệp đính kèm rồi bấm Update release.\n",
			len(statements), updates.EditURL(tag))
	}
	return nil
}

func trusted(key ed25519.PublicKey) bool {
	same := func(other ed25519.PublicKey) bool { return key.Equal(other) }
	if slices.ContainsFunc(updates.ReleaseKeys(), same) {
		return true
	}
	content, err := os.ReadFile(publicKeyFile())
	return err == nil && slices.ContainsFunc(updates.ParseKeys(string(content)), same)
}

func writeNew(path string, content []byte) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = file.Write(content)
	return errors.Join(err, file.Sync(), file.Close())
}
