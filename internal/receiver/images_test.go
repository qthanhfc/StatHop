package receiver

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"stathop/internal/imagestore"
)

func imageTestSettings(t *testing.T) *imagestore.Settings {
	t.Helper()
	dir := t.TempDir()
	for _, key := range []string{"LOCALAPPDATA", "APPDATA", "XDG_CACHE_HOME", "XDG_CONFIG_HOME", "HOME"} {
		t.Setenv(key, dir)
	}
	return imagestore.OpenSettings(filepath.Join(dir, "Ảnh", "StatHop"))
}

func testPNG(t *testing.T, value uint8) []byte {
	t.Helper()
	rgba := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	rgba.SetNRGBA(0, 0, color.NRGBA{R: value, A: 180})
	rgba.SetNRGBA(1, 0, color.NRGBA{B: 211, A: 255})
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, rgba); err != nil {
		t.Fatal(err)
	}
	return encoded.Bytes()
}

func imageForm(t *testing.T, name string, data []byte) (*bytes.Buffer, string) {
	t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, err := form.CreateFormFile("file", name)
	if err != nil {
		t.Fatal(err)
	}
	part.Write(data)
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	return &body, form.FormDataContentType()
}

func upload(t *testing.T, server *Server, path, token, name string, data []byte) *httptest.ResponseRecorder {
	t.Helper()
	body, contentType := imageForm(t, name, data)
	req := httptest.NewRequest("POST", "http://"+testAddress+path, body)
	req.Header.Set("Origin", "http://"+testAddress)
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Authorization", "Bearer "+token)
	res := httptest.NewRecorder()
	server.ServeHTTP(res, req)
	return res
}

func requireImageResult(t *testing.T, response *httptest.ResponseRecorder, status int, result ImageResult) fileResponse {
	t.Helper()
	assertStatus(t, response, status)
	data := decodeJSON[fileResponse](t, response)
	if data.Result != result {
		t.Fatalf("result = %+v, want %s", data, result)
	}
	return data
}

func TestImageFolderUploadKeepsBytesAndDoesNotOverwriteOrReplay(t *testing.T) {
	settings := imageTestSettings(t)
	server := newServer(testAddress, "PC", func(string) Delivery { return Sent }, nil)
	server.options.Images.Folder = settings.Folder
	first := pairRequest(server, qrCode(t, server), phoneToken)
	assertStatus(t, first, http.StatusOK)
	pair := decodeJSON[struct {
		Images fileCapabilities `json:"images"`
	}](t, first)
	if pair.Images.Chat || pair.Images.Folder != "StatHop" || pair.Images.FolderRevision != 1 ||
		pair.Images.MaxBytes != 20<<20 || pair.Images.Next != 1 {
		t.Fatalf("image capabilities: %+v", pair.Images)
	}

	firstImage := testPNG(t, 10)
	secondImage := testPNG(t, 20)
	const firstRoute = "/api/images/1?target=folder&folderRevision=1"
	const firstName = "ảnh tháng 12.png"
	got := requireImageResult(t, upload(t, server, firstRoute, phoneToken, "../"+firstName, firstImage), http.StatusOK, ImageSaved)
	if got.Filename != firstName || got.Next != 2 {
		t.Fatalf("result = %+v", got)
	}
	if replay := requireImageResult(t, upload(t, server, firstRoute, phoneToken, "../"+firstName, firstImage), http.StatusOK, ImageSaved); replay != got {
		t.Fatalf("receipt changed: %+v, want %+v", replay, got)
	}
	if status := requireImageResult(t, request(server, "GET", "/api/images/1", phoneToken, ""), http.StatusOK, ImageSaved); status != got {
		t.Fatalf("status changed: %+v, want %+v", status, got)
	}
	requireImageResult(t, upload(t, server, firstRoute, phoneToken, "../"+firstName, secondImage), http.StatusConflict, imageConflict)
	assertStatus(t, request(server, "POST", "/api/send", phoneToken, `{"sequence":1,"text":"đọc tiếp"}`), http.StatusOK)

	assertStatus(t, pairRequest(server, qrCode(t, server), otherToken), http.StatusOK)
	requireImageResult(t, request(server, "GET", "/api/images/1", otherToken, ""), http.StatusNotFound, imageNotStarted)
	got = requireImageResult(t, upload(t, server, firstRoute, otherToken, firstName, secondImage), http.StatusOK, ImageSaved)
	if got.Filename != "ảnh tháng 12 (2).png" {
		t.Fatalf("duplicate name = %s", got.Filename)
	}
	for name, expected := range map[string][]byte{firstName: firstImage, got.Filename: secondImage} {
		data, err := os.ReadFile(filepath.Join(settings.Folder().Path, name))
		if err != nil || !bytes.Equal(data, expected) {
			t.Fatalf("file %s changed or missing: %v", name, err)
		}
	}
	entries, err := os.ReadDir(settings.Folder().Path)
	if err != nil || len(entries) != 2 {
		t.Fatalf("unexpected files after two saves: %v, %v", entries, err)
	}

	changed := t.TempDir()
	if err := settings.Select(changed); err != nil {
		t.Fatal(err)
	}
	requireImageResult(t, upload(t, server, "/api/images/2?target=folder&folderRevision=1", phoneToken, firstName, firstImage),
		http.StatusOK, imageFolderChanged)
	requireImageResult(t, upload(t, server, "/api/images/2?target=folder&folderRevision=2", phoneToken, firstName, firstImage),
		http.StatusOK, ImageSaved)
}

func TestImageBatchResumesWithSeparateReceiptsAndKeepsDuplicateNames(t *testing.T) {
	settings := imageTestSettings(t)
	server := newServer(testAddress, "PC", nil, nil)
	server.options.Images.Folder = settings.Folder
	assertStatus(t, pairRequest(server, qrCode(t, server), phoneToken), http.StatusOK)
	sequence := uint64(1)
	wantNames := []string{"ảnh.png", "ảnh (2).png", "ảnh (3).png"}
	for index, wantName := range wantNames {
		if index == 1 {
			// A rejected image has its own receipt. Retrying it must not replay
			// the previously saved image or change the remaining selection.
			route := fmt.Sprintf("/api/images/%d?target=folder&folderRevision=1", sequence)
			failed := requireImageResult(t, upload(t, server, route, phoneToken, "ảnh.png", []byte("broken image")), http.StatusOK, imageUnsupported)
			sequence = failed.Next
		}
		data := testPNG(t, uint8(30+index))
		route := fmt.Sprintf("/api/images/%d?target=folder&folderRevision=1", sequence)
		got := requireImageResult(t, upload(t, server, route, phoneToken, "ảnh.png", data), http.StatusOK, ImageSaved)
		if got.Filename != wantName || got.Next != sequence+1 {
			t.Fatalf("image %d: %+v", index, got)
		}
		// A lost confirmation is recovered by GET; even a repeated POST does
		// not create another copy of the same image.
		status := requireImageResult(t, request(server, "GET", fmt.Sprintf("/api/images/%d", sequence), phoneToken, ""), http.StatusOK, ImageSaved)
		replayed := requireImageResult(t, upload(t, server, route, phoneToken, "ảnh.png", data), http.StatusOK, ImageSaved)
		if status != got || replayed != got {
			t.Fatalf("receipt changed: got %+v / %+v, want %+v", status, replayed, got)
		}
		stored, err := os.ReadFile(filepath.Join(settings.Folder().Path, wantName))
		if err != nil || !bytes.Equal(stored, data) {
			t.Fatalf("saved image %s changed: %v", wantName, err)
		}
		sequence = got.Next
	}
	entries, err := os.ReadDir(settings.Folder().Path)
	if err != nil || len(entries) != len(wantNames) {
		t.Fatalf("unexpected batch files: %v, %v", entries, err)
	}
}

func TestImageUploadValidationAndAuthorization(t *testing.T) {
	settings := imageTestSettings(t)
	server := newServer(testAddress, "PC", nil, nil)
	server.options.Images.Folder = settings.Folder
	assertStatus(t, pairRequest(server, qrCode(t, server), phoneToken), http.StatusOK)
	const route = "/api/images/1?target=folder&folderRevision=1"
	imageBytes := testPNG(t, 30)
	assertStatus(t, upload(t, server, route, "", "photo.png", imageBytes), http.StatusUnauthorized)
	assertStatus(t, request(server, "GET", "/api/images/1", "", ""), http.StatusUnauthorized)
	form, contentType := imageForm(t, "photo.png", imageBytes)
	req := httptest.NewRequest("POST", "http://"+testAddress+route, form)
	req.Header.Set("Origin", "http://other.example")
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Authorization", "Bearer "+phoneToken)
	response := httptest.NewRecorder()
	server.ServeHTTP(response, req)
	assertStatus(t, response, http.StatusForbidden)
	requireImageResult(t, upload(t, server, route, phoneToken, "photo.png", make([]byte, maxImageBytes+1)),
		http.StatusRequestEntityTooLarge, imageTooLarge)
	requireImageResult(t, upload(t, server, route, phoneToken, "photo.png", []byte("not an image")),
		http.StatusOK, imageUnsupported)
	requireImageResult(t, upload(t, server, "/api/images/2?target=folder&folderRevision=1", phoneToken, "photo.png", imageBytes[:36]),
		http.StatusOK, imageInvalid)
	if _, err := os.Stat(settings.Folder().Path); !os.IsNotExist(err) {
		t.Fatalf("invalid uploads produced files: %v", err)
	}
}

func TestImagePasteUsesCapturedTargetAndReportsUncertainOnlyOnce(t *testing.T) {
	imageTestSettings(t)
	server := newServer(testAddress, "PC", nil, nil)
	var captures, pastes int
	server.options.Images.CapturePaste = func(_ context.Context, manual bool) (PrepareImagePaste, ImageResult) {
		captures++
		return func(img image.Image) (func(context.Context) ImageResult, ImageResult) {
			if img.Bounds().Size() != image.Pt(2, 1) {
				t.Fatal(img.Bounds())
			}
			return func(context.Context) ImageResult {
				pastes++
				if manual {
					return ImageClipboardReady
				}
				return ImagePasteUncertain
			}, ""
		}, ""
	}
	assertStatus(t, pairRequest(server, qrCode(t, server), phoneToken), http.StatusOK)
	data := testPNG(t, 40)
	const route = "/api/images/1?target=chat"
	requireImageResult(t, upload(t, server, route, phoneToken, "photo.png", data), http.StatusOK, ImagePasteUncertain)
	requireImageResult(t, upload(t, server, route, phoneToken, "photo.png", data), http.StatusOK, ImagePasteUncertain)
	requireImageResult(t, upload(t, server, route+"&paste=manual", phoneToken, "photo.png", data), http.StatusConflict, imageConflict)
	requireImageResult(t, request(server, "GET", "/api/images/1", phoneToken, ""), http.StatusOK, ImagePasteUncertain)
	if captures != 1 || pastes != 1 {
		t.Fatalf("replayed paste: captured %d times, pasted %d times", captures, pastes)
	}
	requireImageResult(t, upload(t, server, "/api/images/2?target=chat&paste=manual", phoneToken, "photo.png", data),
		http.StatusOK, ImageClipboardReady)
}

func TestImageSlowUploadAllowsTextAndStopsAfterDisconnect(t *testing.T) {
	settings := imageTestSettings(t)
	receiver, err := Listen(netip.MustParseAddr("127.0.0.1"), "PC", func(string) Delivery { return Sent }, nil,
		SendOptions{Images: ImageOptions{Folder: settings.Folder}})
	if err != nil {
		t.Fatal(err)
	}
	defer receiver.Close()
	address, _ := receiver.NewPairing()
	parsed, err := url.Parse(address)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Timeout: 15 * time.Second, Transport: &http.Transport{}}
	defer client.CloseIdleConnections()
	endpoint := parsed.Scheme + "://" + parsed.Host
	request := func(method, path, token, contentType string, body io.Reader) (*http.Response, error) {
		req, err := http.NewRequest(method, endpoint+path, body)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", contentType)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		return client.Do(req)
	}
	paired, err := request("POST", "/api/pair", "", "application/json",
		strings.NewReader(`{"code":"`+parsed.Fragment+`","token":"`+phoneToken+`"}`))
	if err != nil {
		t.Fatal(err)
	}
	paired.Body.Close()
	if paired.StatusCode != http.StatusOK {
		t.Fatalf("pair status = %d", paired.StatusCode)
	}

	body, contentType := imageForm(t, "slow.png", testPNG(t, 65))
	for _, disconnect := range []bool{false, true} {
		read, write := io.Pipe()
		result := make(chan error, 1)
		seq, want := "1", http.StatusOK
		if disconnect {
			seq, want = "2", http.StatusUnauthorized
		}
		go func() {
			response, err := request("POST", "/api/images/"+seq+"?target=folder&folderRevision=1", phoneToken, contentType, read)
			if err == nil {
				response.Body.Close()
				if response.StatusCode != want {
					err = &statusError{got: response.StatusCode, want: want}
				}
			}
			result <- err
		}()
		t.Cleanup(func() { write.Close() })

		deadline := time.Now().Add(2 * time.Second)
		for {
			status, err := request("GET", "/api/images/"+seq, phoneToken, "", nil)
			if err != nil {
				t.Fatal(err)
			}
			status.Body.Close()
			if status.StatusCode == http.StatusAccepted {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("upload was never reserved")
			}
			time.Sleep(10 * time.Millisecond)
		}
		if disconnect {
			receiver.Disconnect(receiver.Devices()[0].ID)
		} else {
			text, err := request("POST", "/api/send", phoneToken, "application/json",
				strings.NewReader(`{"sequence":1,"text":"ảnh đang tải"}`))
			if err != nil {
				t.Fatal(err)
			}
			var sent sendInfo
			json.NewDecoder(text.Body).Decode(&sent)
			text.Body.Close()
			if sent.Result != Sent {
				t.Fatalf("text send while uploading = %+v", sent)
			}
			time.Sleep(6500 * time.Millisecond)
			if _, err := write.Write(body.Bytes()); err != nil {
				t.Fatal(err)
			}
			write.Close()
		}
		select {
		case err := <-result:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("image request did not finish")
		}
	}
	entries, err := os.ReadDir(settings.Folder().Path)
	if err != nil || len(entries) != 1 {
		t.Fatalf("files after revocation: %v, %v", entries, err)
	}
}

type statusError struct{ got, want int }

func (e *statusError) Error() string {
	return "unexpected HTTP status " + http.StatusText(e.got) + ", want " + http.StatusText(e.want)
}

func TestJPEGOrientationUsesDisplayDimensionsAndPixels(t *testing.T) {
	source := image.NewNRGBA(image.Rect(0, 0, 3, 2))
	source.SetNRGBA(0, 0, color.NRGBA{R: 252, A: 255})
	source.SetNRGBA(0, 1, color.NRGBA{B: 240, A: 255})
	var jpegData bytes.Buffer
	if err := jpeg.Encode(&jpegData, source, nil); err != nil {
		t.Fatal(err)
	}
	tiff := []byte{'I', 'I', 42, 0, 8, 0, 0, 0, 1, 0, 0x12, 1, 3, 0, 1, 0, 0, 0, 6, 0, 0, 0}
	exif := append([]byte("Exif\x00\x00"), tiff...)
	header := binary.BigEndian.AppendUint16([]byte{0xff, 0xd8, 0xff, 0xe1}, uint16(len(exif)+2))
	oriented := rotateJPEG(bytes.NewReader(append(header, exif...)), source)
	if oriented.Bounds().Size() != image.Pt(2, 3) || oriented.At(1, 0) != source.At(0, 0) ||
		oriented.At(0, 0) != source.At(0, 1) || jpegOrientation(bytes.NewReader(jpegData.Bytes())) != 1 {
		t.Fatal("incorrect handling of EXIF orientation 6")
	}
}
