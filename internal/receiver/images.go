package receiver

import (
	"context"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"stathop/internal/imagestore"
)

const (
	maxImageBytes  = 20 << 20
	maxImagePixels = 25_000_000
	maxImageSide   = 12_000
)

type ImageResult = FileResult

const (
	ImageSaved             FileResult = "saved"
	ImagePasteRequested    FileResult = "paste_requested"
	ImagePasteUncertain    FileResult = "paste_uncertain"
	ImageClipboardReady    FileResult = "clipboard_ready"
	ImageClipboardBusy     FileResult = "clipboard_busy"
	ImageClipboardChanged  FileResult = "clipboard_changed"
	ImageFocusChanged      FileResult = "focus_changed"
	ImagePasteBlocked      FileResult = "paste_blocked"
	imageFolderUnavailable FileResult = "folder_unavailable"
	imageFolderChanged     FileResult = "folder_changed"
	imageInvalid           FileResult = "invalid_image"
	imageUnsupported       FileResult = "unsupported_image"
	imageTooLarge          FileResult = "image_too_large"
	imageTooManyPixels     FileResult = "image_too_many_pixels"
	imageProcessing        FileResult = "processing"
	imageBusy              FileResult = "busy"
	imageNotStarted        FileResult = "not_started"
	imageConflict          FileResult = "image_conflict"
	imageStorageFailed     FileResult = "storage_failed"
)

// CapturePaste runs before reading the image. Preparation builds clipboard
// data off the input lock. Commit runs alongside the existing text operations.
type ImageOptions struct {
	Folder       func() imagestore.Folder
	CapturePaste func(ctx context.Context, manual bool) (PrepareImagePaste, ImageResult)
	Received     func(string)
}

type PrepareImagePaste func(image.Image) (commit func(context.Context) ImageResult, failure ImageResult)

func (s *Server) deliverImage(ctx context.Context, phone *phoneSession, receipt fileReceipt, file *os.File,
	folder imagestore.Folder, prepare PrepareImagePaste, captureFailure ImageResult, fillPicker FillFilePicker) (fileResponse, int) {
	s.imageDecode.Lock()
	if ctx.Err() != nil {
		s.imageDecode.Unlock()
		return fileResponse{Result: imageNotStarted}, http.StatusRequestTimeout
	}
	format, commit, result := prepareImage(file, prepare)
	s.imageDecode.Unlock()
	if result != "" {
		return s.commitFile(ctx, phone, imageFile, receipt, func() fileResponse { return fileResponse{Result: result} })
	}
	if commit == nil && receipt.selection.target == "chat" {
		if captureFailure == "" {
			captureFailure = ImagePasteBlocked
		}
		return s.commitFile(ctx, phone, imageFile, receipt, func() fileResponse { return fileResponse{Result: captureFailure} })
	}
	extension := ".png"
	if format == "jpeg" {
		extension = ".jpg"
		if strings.EqualFold(filepath.Ext(receipt.original), ".jpeg") {
			extension = ".jpeg"
		}
	}
	if commit != nil {
		if folder.Path == "" {
			return s.commitFile(ctx, phone, imageFile, receipt, func() fileResponse { return fileResponse{Result: commit(ctx)} })
		}
		if _, err := file.Seek(0, io.SeekStart); err != nil {
			return s.commitFile(ctx, phone, imageFile, receipt, func() fileResponse { return fileResponse{Result: imageStorageFailed} })
		}
		return s.saveFile(ctx, phone, imageFile, receipt, file, folder, extension, func(path string) FileResult {
			if s.options.Images.Received != nil {
				s.options.Images.Received(path)
			}
			return commit(ctx)
		})
	}
	if receipt.selection.target == "picker" {
		return s.saveForPicker(ctx, phone, imageFile, receipt, file, folder, extension, fillPicker)
	}
	return s.saveFile(ctx, phone, imageFile, receipt, file, folder, extension, func(path string) FileResult {
		if s.options.Images.Received != nil {
			s.options.Images.Received(path)
		}
		return ImageSaved
	})
}

func prepareImage(file *os.File, prepare PrepareImagePaste) (string, func(context.Context) ImageResult, ImageResult) {
	config, format, err := image.DecodeConfig(file)
	switch {
	case errors.Is(err, image.ErrFormat) || (err == nil && format != "jpeg" && format != "png"):
		return "", nil, imageUnsupported
	case err != nil:
		return "", nil, imageInvalid
	case !validImageSize(config):
		return "", nil, imageTooManyPixels
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return "", nil, imageStorageFailed
	}
	decoded, kind, err := image.Decode(file)
	if err != nil || kind != format || decoded.Bounds().Dx() != config.Width || decoded.Bounds().Dy() != config.Height {
		return "", nil, imageInvalid
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return "", nil, imageStorageFailed
	}
	if prepare == nil {
		return format, nil, ""
	}
	if format == "jpeg" {
		decoded = rotateJPEG(file, decoded)
	}
	commit, result := prepare(decoded)
	return format, commit, result
}

func validImageSize(config image.Config) bool {
	return config.Width > 0 && config.Height > 0 && config.Width <= maxImageSide && config.Height <= maxImageSide &&
		int64(config.Width)*int64(config.Height) <= maxImagePixels
}
