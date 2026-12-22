package receiver

import (
	"context"
	"os"

	"syncvoice/internal/imagestore"
)

const (
	filePickerFilled      FileResult = "picker_filled"
	filePickerReady       FileResult = "picker_ready"
	filePickerUnavailable FileResult = "picker_unavailable"
)

// Capture identifies the active picker before the upload. FillFilePicker
// receives the published local path and verifies that the picker still matches.
type FilePickerOptions struct {
	Capture  func(context.Context) FillFilePicker
	Received func(path string)
}

type FillFilePicker func(context.Context, string) bool

func (s *Server) saveForPicker(ctx context.Context, phone *phoneSession, kind fileKind, receipt fileReceipt, file *os.File,
	folder imagestore.Folder, extension string, fill FillFilePicker) (fileResponse, int) {
	return s.saveFile(ctx, phone, kind, receipt, file, folder, extension, func(path string) FileResult {
		filled := fill != nil && fill(ctx, path)
		if received := s.options.FilePicker.Received; received != nil {
			received(path)
		}
		if filled {
			return filePickerFilled
		}
		return filePickerReady
	})
}
