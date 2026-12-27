package receiver

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"stathop/internal/imagestore"
)

const (
	maxDocumentBytes               = 50 << 20
	documentReady       FileResult = "document_ready"
	documentInvalid     FileResult = "invalid_document"
	documentUnsupported FileResult = "unsupported_document"
	documentTooLarge    FileResult = "document_too_large"
)

type DocumentOptions struct {
	Folder       func() imagestore.Folder
	CapturePaste func(context.Context) PasteDocument
	Received     func(path string)
}

// CapturePaste captures the composer before upload. PasteDocument runs with a
// complete, published local file and shares the receiver's input lock.
type PasteDocument func(context.Context, string) FileResult

var officeDocumentTypes = map[string]string{
	".docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml",
	".xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml",
	".pptx": "application/vnd.openxmlformats-officedocument.presentationml.presentation.main+xml",
}

func documentExtensions() []string {
	return []string{".pdf", ".docx", ".xlsx", ".pptx", ".csv", ".txt", ".md"}
}

func (s *Server) deliverDocument(ctx context.Context, phone *phoneSession, receipt fileReceipt, file *os.File,
	folder imagestore.Folder, paste PasteDocument, fillPicker FillFilePicker) (fileResponse, int) {
	extension, result := documentFormat(file, receipt.original)
	if result != "" {
		return s.commitFile(ctx, phone, documentFile, receipt, func() fileResponse { return fileResponse{Result: result} })
	}
	if receipt.selection.target == "picker" {
		return s.saveForPicker(ctx, phone, documentFile, receipt, file, folder, extension, fillPicker)
	}
	return s.saveFile(ctx, phone, documentFile, receipt, file, folder, extension, func(path string) FileResult {
		result := ImageSaved
		if receipt.selection.target == "chat" {
			result = documentReady
			if paste != nil {
				switch pasted := paste(ctx, path); pasted {
				case ImagePasteRequested, ImagePasteUncertain:
					result = pasted
				}
			}
		}
		if received := s.options.Documents.Received; received != nil {
			received(path)
		}
		return result
	})
}

func documentFormat(file *os.File, name string) (string, FileResult) {
	extension := strings.ToLower(filepath.Ext(name))
	officeType, office := officeDocumentTypes[extension]
	switch extension {
	case ".pdf", ".txt", ".md", ".csv":
	case ".docx", ".xlsx", ".pptx":
	default:
		return "", documentUnsupported
	}
	info, err := file.Stat()
	if err != nil {
		return "", imageStorageFailed
	}
	size := info.Size()
	if size == 0 {
		return "", documentInvalid
	}
	if office {
		if !validOfficeDocument(file, size, officeType) {
			return "", documentInvalid
		}
		return extension, ""
	}
	header := make([]byte, min(size, 512))
	if _, err := file.ReadAt(header, 0); err != nil {
		return "", imageStorageFailed
	}
	if extension == ".pdf" {
		trailer := make([]byte, min(size, 4096))
		if _, err := file.ReadAt(trailer, size-int64(len(trailer))); err != nil {
			return "", imageStorageFailed
		}
		if !bytes.HasPrefix(header, []byte("%PDF-")) || !bytes.HasSuffix(bytes.TrimSpace(trailer), []byte("%%EOF")) {
			return "", documentInvalid
		}
	} else if !strings.HasPrefix(http.DetectContentType(header), "text/") {
		return "", documentInvalid
	}
	return extension, ""
}

func validOfficeDocument(file io.ReaderAt, size int64, contentType string) bool {
	pkg, err := zip.NewReader(file, size)
	if err != nil || len(pkg.File) > 10_000 {
		return false
	}
	manifest, err := pkg.Open("[Content_Types].xml")
	if err != nil {
		return false
	}
	defer manifest.Close()
	const maxManifest = 256 << 10
	data, err := io.ReadAll(io.LimitReader(manifest, maxManifest+1))
	if err != nil || len(data) > maxManifest {
		return false
	}
	var types struct {
		XMLName   xml.Name `xml:"http://schemas.openxmlformats.org/package/2006/content-types Types"`
		Overrides []struct {
			Part string `xml:"PartName,attr"`
			Type string `xml:"ContentType,attr"`
		} `xml:"Override"`
	}
	if err := xml.Unmarshal(data, &types); err != nil {
		return false
	}
	for _, entry := range types.Overrides {
		path, absolute := strings.CutPrefix(entry.Part, "/")
		if entry.Type != contentType || !absolute || !fs.ValidPath(path) || strings.Contains(path, "\\") {
			continue
		}
		info, err := fs.Stat(pkg, path)
		if err == nil && info.Mode().IsRegular() && info.Size() > 0 {
			return true
		}
	}
	return false
}
