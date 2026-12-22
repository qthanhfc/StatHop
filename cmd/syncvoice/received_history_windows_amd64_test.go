package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestReceivedHistoryReloadsAbsolutePathsAcrossReceivingFolders(t *testing.T) {
	root := t.TempDir()
	index := filepath.Join(root, "config", "received-files.json")
	var first receivedFileHistory
	if err := first.load(index, filepath.Join(root, "old-default-folder")); err != nil {
		t.Fatal(err)
	}
	photo := receivedHistoryFixture(t, filepath.Join(root, "Nhận ảnh", "Ảnh thử.png"), time.Now())
	doc := receivedHistoryFixture(t, filepath.Join(root, "Thư mục mới", "Báo cáo.docx"), time.Now())
	before := time.Date(2026, time.December, 5, 2, 5, 0, 0, time.UTC)
	after := before.Add(time.Minute)
	for _, entry := range []receivedFile{
		{Path: photo, When: before},
		{Path: doc, When: after, From: "Điện thoại", FromEN: "Phone", Size: 32},
		{Path: doc, When: after, From: "Điện thoại", FromEN: "Phone", Size: 32},
	} {
		if err := first.record(entry); err != nil {
			t.Fatal(err)
		}
	}

	defaultFolder := filepath.Join(root, "SyncVoice")
	unrelated := receivedHistoryFixture(t, filepath.Join(defaultFolder, "Có sau khi tạo lịch sử.pdf"), after)
	if err := os.Remove(photo); err != nil {
		t.Fatal(err)
	}
	var restarted receivedFileHistory
	if err := restarted.load(index, defaultFolder); err != nil {
		t.Fatal(err)
	}
	files := restarted.snapshot()
	if len(files) != 2 || files[0].Path != doc || !files[0].When.Equal(after) ||
		files[0].From != "Điện thoại" || files[0].FromEN != "Phone" || files[0].Size != 32 ||
		files[1].Path != photo || !files[1].When.Equal(before) || files[1].From != "" {
		t.Fatalf("reopened history = %+v", files)
	}
	if _, err := os.Stat(unrelated); err != nil {
		t.Fatal(err)
	}
}

func TestFirstRunImportsRecentSupportedFilesFromDefaultFolder(t *testing.T) {
	root := t.TempDir()
	defaultFolder := filepath.Join(root, "SyncVoice")
	index := filepath.Join(root, "config", "received-files.json")
	start := time.Date(2026, time.December, 5, 2, 5, 0, 0, time.UTC)
	for i := range receivedFileHistoryLimit + 2 {
		receivedHistoryFixture(t, filepath.Join(defaultFolder, fmt.Sprintf("Ảnh %03d.PNG", i)), start.Add(time.Duration(i)*time.Second))
	}
	receivedHistoryFixture(t, filepath.Join(defaultFolder, "Không phải tệp nhận.exe"), start.Add(time.Hour))
	receivedHistoryFixture(t, filepath.Join(defaultFolder, "Thư mục con", "Không quét thư mục con.pdf"), start.Add(time.Hour))

	var first receivedFileHistory
	if err := first.load(index, defaultFolder); err != nil {
		t.Fatal(err)
	}
	files := first.snapshot()
	if len(files) != receivedFileHistoryLimit ||
		filepath.Base(files[0].Path) != "Ảnh 101.PNG" ||
		filepath.Base(files[receivedFileHistoryLimit-1].Path) != "Ảnh 002.PNG" {
		t.Fatalf("unexpected import, file count = %d", len(files))
	}
	receivedHistoryFixture(t, filepath.Join(defaultFolder, "Tệp thêm tay sau khi nhập.pdf"), start.Add(time.Hour))
	var restarted receivedFileHistory
	if err := restarted.load(index, defaultFolder); err != nil {
		t.Fatal(err)
	}
	if latest := restarted.snapshot(); len(latest) != receivedFileHistoryLimit || latest[0].Path != files[0].Path {
		t.Fatal("the default folder was scanned again after the index was created")
	}
}

func receivedHistoryFixture(t *testing.T, path string, modified time.Time) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("received file fixture"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, modified, modified); err != nil {
		t.Fatal(err)
	}
	return path
}
