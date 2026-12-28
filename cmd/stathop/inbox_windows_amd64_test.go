package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestSaveReceivedCopyPreservesTheOriginal(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "Ảnh nhận.png")
	data := []byte("original received file")
	if err := os.WriteFile(source, data, 0o600); err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join(dir, "Ảnh bản sao.png")
	check := func(path string) {
		t.Helper()
		published, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(published, data) {
			t.Fatalf("%q: %q, %v", filepath.Base(path), published, err)
		}
	}
	if err := saveReceivedCopy(source, destination); err != nil {
		t.Fatal(err)
	}
	check(destination)

	if err := os.WriteFile(destination, []byte("previous copy"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := saveReceivedCopy(source, destination); err != nil {
		t.Fatal(err)
	}
	check(destination)

	// Selecting the original path in Save As keeps the file intact.
	if err := saveReceivedCopy(source, source); err != nil {
		t.Fatal(err)
	}
	check(source)

	if err := saveReceivedCopy(filepath.Join(dir, "missing.png"), destination); err == nil {
		t.Fatal("saved a missing file")
	}
	check(destination)
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 2 {
		t.Fatalf("save left unexpected files: %v, %v", entries, err)
	}
}
