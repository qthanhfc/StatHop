package receiver

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Phones keep these files, so a changed file needs a new path here and in
// scanner-worker.js.
const scannerOCRPath = "/scanner-ocr/7.0.0-int/"
const scannerOCRJavaScript = "text/javascript; charset=utf-8"

//go:embed web/vendor/tesseract-ocr-7.0.0/tesseract.min.js
var scannerOCRClient []byte

//go:embed web/vendor/tesseract-ocr-7.0.0/worker.min.js
var scannerOCRWorker []byte

//go:embed web/vendor/tesseract-ocr-7.0.0/tesseract-core-lstm.wasm.js
var scannerOCRCore []byte

//go:embed web/vendor/tesseract-ocr-7.0.0/tesseract-core-simd-lstm.wasm.js
var scannerOCRSIMDCore []byte

//go:embed web/vendor/tesseract-ocr-7.0.0/vie.traineddata
var scannerOCRVietnamese []byte

func registerScannerOCR(mux *http.ServeMux) {
	scripts := map[string][]byte{
		"tesseract.min.js":                 scannerOCRClient,
		"tesseract-core-lstm.wasm.js":      scannerOCRCore,
		"tesseract-core-simd-lstm.wasm.js": scannerOCRSIMDCore,
		// The relaxed SIMD build in 7.0.0 lacks a floating-point LSTM
		// function required by this model. Those browsers can use regular SIMD.
		"tesseract-core-relaxedsimd-lstm.wasm.js": scannerOCRSIMDCore,
	}
	for name, content := range scripts {
		mux.HandleFunc("GET "+scannerOCRPath+name, scannerOCRAsset(scannerOCRJavaScript, content))
	}
	mux.HandleFunc("GET "+scannerOCRPath+"vie.traineddata", scannerOCRAsset("application/octet-stream", scannerOCRVietnamese))

	serveWorker := scannerOCRAsset(scannerOCRJavaScript, scannerOCRWorker)
	mux.HandleFunc("GET "+scannerOCRPath+"worker.min.js", func(w http.ResponseWriter, r *http.Request) {
		// Only this worker compiles WebAssembly. JavaScript evaluation remains
		// restricted, except in Safari before 16, which has no separate
		// permission for WebAssembly.
		scripts := "'self' 'wasm-unsafe-eval'"
		if oldSafari(r.UserAgent()) {
			scripts += " 'unsafe-eval'"
		}
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src "+scripts+"; connect-src 'self'")
		serveWorker(w, r)
	})
}

// Every iPhone browser uses the Safari engine of its iOS version.
var safariVersion = regexp.MustCompile(`(?:iPhone|iPad|iPod).* OS (\d+)_|Mac OS X .* Version/(\d+)`)

func oldSafari(userAgent string) bool {
	match := safariVersion.FindStringSubmatch(userAgent)
	if match == nil {
		return false
	}
	version, err := strconv.Atoi(match[1] + match[2])
	return err == nil && version < 16
}

// scannerOCRAsset serves a large file that a phone may load over weak Wi-Fi:
// compressed, kept by the phone, and with time to finish.
func scannerOCRAsset(contentType string, content []byte) http.HandlerFunc {
	compressed := sync.OnceValue(func() []byte {
		var packed bytes.Buffer
		writer := gzip.NewWriter(&packed)
		writer.Write(content)
		writer.Close()
		return packed.Bytes()
	})
	return func(w http.ResponseWriter, r *http.Request) {
		http.NewResponseController(w).SetWriteDeadline(time.Now().Add(5 * time.Minute))
		header := w.Header()
		header.Set("Content-Type", contentType)
		header.Set("Cache-Control", "private, max-age=31536000, immutable")
		header.Set("Vary", "Accept-Encoding")
		body := content
		if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			header.Set("Content-Encoding", "gzip")
			body = compressed()
		}
		header.Set("Content-Length", strconv.Itoa(len(body)))
		w.Write(body)
	}
}
