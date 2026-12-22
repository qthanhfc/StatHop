package receiver

import (
	"path/filepath"
	"strings"
	"time"
)

type textDestination string

const (
	textCursor    textDestination = ""
	textClipboard textDestination = "clipboard"
	textInbox     textDestination = "inbox"

	textCopied        Delivery = "text_copied"
	textSaved         Delivery = "text_saved"
	textClipboardBusy Delivery = "text_clipboard_busy"
	textCopyFailed    Delivery = "text_copy_failed"
	textSaveFailed    Delivery = "text_save_failed"
	textStorageLimit  Delivery = "text_storage_limit"
)

func (s *Server) canSendText(phone *phoneSession, destination textDestination) bool {
	switch destination {
	case textCursor:
		return phone.access.Has(UseInput)
	case textClipboard:
		return phone.access.Has(UseInput) && s.options.CopyText != nil
	case textInbox:
		return phone.access.Has(SendFiles) && s.options.Documents.Folder != nil && s.options.ReceivedFile != nil
	}
	return false
}

// The caller holds s.mu, so a receipt can be saved before a retry runs.
func (s *Server) deliverText(phone *phoneSession, destination textDestination, text string) Delivery {
	if destination == textClipboard {
		switch s.options.CopyText(text) {
		case ImageClipboardReady:
			return textCopied
		case ImageClipboardBusy, ImageClipboardChanged:
			return textClipboardBusy
		default:
			return textCopyFailed
		}
	}

	folder := s.options.Documents.Folder()
	size := int64(len(text))
	policy := s.receivePolicy()
	if phone.receivedBytes+size > policy.SessionMiB<<20 {
		return textStorageLimit
	}
	filename := "StatHop - " + time.Now().Format("2006-01-02 15-04-05") + ".txt"
	staged, err := folder.StageWithReserve(strings.NewReader(text), filename, ".txt", size, policy.ReserveMiB)
	if err != nil {
		if storageResult(err) == "disk_reserve" {
			return textStorageLimit
		}
		return textSaveFailed
	}
	defer staged.Close()
	if protect := s.options.ProtectDocument; protect != nil {
		if err := protect(staged.Path(), staged.Name()); err != nil {
			return textSaveFailed
		}
	}
	if s.options.Documents.Folder() != folder {
		return textSaveFailed
	}
	name, err := staged.Publish()
	if err != nil {
		return textSaveFailed
	}
	phone.receivedBytes += size
	s.options.ReceivedFile(filepath.Join(folder.Path, name), phone.device, size)
	return textSaved
}
