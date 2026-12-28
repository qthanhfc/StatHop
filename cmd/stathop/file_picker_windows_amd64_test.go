package main

import "testing"

func TestFilePickerAcceptsOpenActionsAndRefusesSaveDialogs(t *testing.T) {
	for _, label := range []string{"&Open", " Upload ", "Choose files", "M&ở", "Chọn tệp", "Chọn file", "Attach", "Attach files"} {
		if !isOpenPickerButton(label) {
			t.Errorf("open action rejected: %q", label)
		}
	}
	for _, label := range []string{"&Save", "Lưu", "Save As", "Select folder", "Cancel", "OK", "Replace", ""} {
		if isOpenPickerButton(label) {
			t.Errorf("unexpected action accepted: %q", label)
		}
	}
}
