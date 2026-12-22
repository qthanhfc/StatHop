//go:build ignore

package main

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

func main() {
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, "usage: package-macos <zip> <app> [files...]")
		os.Exit(2)
	}
	if err := writeArchive(os.Args[1], os.Args[2:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func writeArchive(path string, sources []string) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".syncvoice-*.zip")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	defer file.Close()
	archive := zip.NewWriter(file)
	for _, source := range sources {
		if err := archiveSource(archive, source); err != nil {
			return err
		}
	}
	if err := errors.Join(archive.Close(), file.Close()); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}

func archiveSource(archive *zip.Writer, source string) error {
	return filepath.WalkDir(source, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		header, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(filepath.Dir(source), path)
		if err != nil {
			return err
		}
		header.Name = filepath.ToSlash(relative)
		switch {
		case entry.IsDir():
			header.Name += "/"
			header.SetMode(fs.ModeDir | 0o755)
		case header.Name == "StatHop.app/Contents/MacOS/syncvoice":
			// Finder needs the executable bit, including for ZIPs created on Windows.
			header.SetMode(0o755)
			header.Method = zip.Deflate
		default:
			header.SetMode(0o644)
			header.Method = zip.Deflate
		}
		writer, err := archive.CreateHeader(header)
		if err != nil || entry.IsDir() {
			return err
		}
		file, err := os.Open(path)
		if err != nil {
			return err
		}
		defer file.Close()
		_, err = io.Copy(writer, file)
		return err
	})
}
