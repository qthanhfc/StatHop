package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWindowsChecksReceivedFileAndKeepsOriginOnCopy(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "StatHop-qa.txt")
	if err := os.WriteFile(path, []byte("Harmless StatHop file handling check."), 0600); err != nil {
		t.Fatal(err)
	}
	if err := protectReceivedDocument(path, filepath.Base(path)); err != nil {
		t.Fatal(err)
	}
	copyPath := filepath.Join(dir, "StatHop-copy.txt")
	if err := saveReceivedCopy(path, copyPath); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{path, copyPath} {
		zone, err := os.ReadFile(p + ":Zone.Identifier")
		if err != nil || !strings.Contains(string(zone), "ZoneId=3") {
			t.Fatalf("missing attachment origin (%v)", err)
		}
	}
}
