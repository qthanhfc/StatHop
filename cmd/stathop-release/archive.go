package main

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	"stathop/internal/updates"
)

const maxArchive = 200 << 20

func releaseClient() *http.Client {
	return &http.Client{CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) >= 5 || r.URL.Scheme != "https" {
			return errors.New("unexpected redirect")
		}
		return nil
	}}
}

// fetch describes the package that people download, not a local build.
func fetch(ctx context.Context, client *http.Client, tag, name string) (updates.Statement, error) {
	address := updates.AssetURL(tag, name)
	listed, err := get(ctx, client, address+".sha256", 1<<10, new(strings.Builder))
	if err != nil {
		return updates.Statement{}, err
	}
	file, err := os.CreateTemp("", "stathop-release-*.zip")
	if err != nil {
		return updates.Statement{}, err
	}
	defer os.Remove(file.Name())
	_, err = get(ctx, client, address, maxArchive, file)
	if err = errors.Join(err, file.Close()); err != nil {
		return updates.Statement{}, err
	}
	s, err := describe(file.Name(), tag, name)
	if err != nil {
		return s, err
	}
	if fields := strings.Fields(listed.(*strings.Builder).String()); len(fields) == 0 || !strings.EqualFold(fields[0], s.SHA256) {
		return s, errors.New("mã SHA-256 trên GitHub không khớp với tệp vừa tải, nên chưa ký")
	}
	return s, nil
}

func get(ctx context.Context, client *http.Client, address string, limit int64, to io.Writer) (io.Writer, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("GitHub chưa có %s. Hãy đợi bước phát hành trên GitHub chạy xong", address)
	}
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub trả lời %s", response.Status)
	}
	written, err := io.Copy(to, io.LimitReader(response.Body, limit+1))
	if err == nil && written > limit {
		err = errors.New("tệp tải về lớn hơn dự kiến")
	}
	return to, err
}

// programIn is where the package for a system has its program.
func programIn(asset string) string {
	switch {
	case strings.Contains(asset, "-macos-"):
		return "StatHop.app/Contents/MacOS/stathop"
	case strings.Contains(asset, "-linux-"):
		return "stathop"
	}
	return "StatHop.exe"
}

func describe(path, tag, name string) (updates.Statement, error) {
	file, err := os.Open(path)
	if err != nil {
		return updates.Statement{}, err
	}
	defer file.Close()
	sum := sha256.New()
	size, err := io.Copy(sum, file)
	if err != nil {
		return updates.Statement{}, err
	}
	// StatHop refuses a package without its program at the top.
	archive, err := zip.NewReader(file, size)
	if err == nil {
		program := programIn(name)
		err = fmt.Errorf("không có %s trong tệp ZIP", program)
		for _, entry := range archive.File {
			if entry.Name == program {
				err = nil
			}
		}
	}
	return updates.Statement{Tag: tag, Asset: name, Size: size, SHA256: hex.EncodeToString(sum.Sum(nil))}, err
}
