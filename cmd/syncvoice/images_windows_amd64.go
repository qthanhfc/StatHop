package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"image"
	"image/draw"
	"image/png"
	"path/filepath"
	"runtime"
	"sync"
	"time"
	"unsafe"

	"github.com/lxn/walk"
	"github.com/lxn/win"
	"golang.org/x/sys/windows"

	"syncvoice/internal/imagestore"
	"syncvoice/internal/receiver"
)

var (
	getClipboardSequence    = user32.NewProc("GetClipboardSequenceNumber")
	getClipboardOwner       = user32.NewProc("GetClipboardOwner")
	registerClipboardFormat = user32.NewProc("RegisterClipboardFormatW")
	getImageWindowTitle     = user32.NewProc("GetWindowTextW")
)

type windowsFilePaste struct {
	editor *windowsEditTracker
	mu     sync.Mutex
	until  time.Time
}

type imageWindow struct {
	window win.HWND
	focus  uintptr
	title  string
}

func currentImageWindow() imageWindow {
	window := win.GetForegroundWindow()
	focus := foregroundFocus()
	if window == 0 || focus == 0 {
		return imageWindow{}
	}
	var name [1024]uint16
	getImageWindowTitle.Call(uintptr(window), uintptr(unsafe.Pointer(&name[0])), uintptr(len(name)))
	return imageWindow{window, focus, windows.UTF16ToString(name[:])}
}

func clipboardSequence() uintptr {
	sequence, _, _ := getClipboardSequence.Call()
	return sequence
}

type filePasteTarget struct {
	window   imageWindow
	editorID string
	sequence uintptr
	manual   bool
}

func (p *windowsFilePaste) captureTarget(ctx context.Context, manual bool) (filePasteTarget, bool) {
	target := filePasteTarget{sequence: clipboardSequence(), manual: manual}
	if manual {
		return target, true
	}
	target.window = currentImageWindow()
	if target.window.focus == 0 || modifierHeld() || ctx.Err() != nil {
		return target, false
	}
	target.editorID = p.editor.focusedImageEditor()
	return target, target.editorID != "" && target.window == currentImageWindow()
}

func (p *windowsFilePaste) captureImage(ctx context.Context, manual bool) (receiver.PrepareImagePaste, receiver.ImageResult) {
	target, ok := p.captureTarget(ctx, manual)
	if !ok {
		return nil, receiver.ImageFocusChanged
	}
	return func(src image.Image) (func(context.Context) receiver.ImageResult, receiver.ImageResult) {
		// Normalize JPEG orientation for both formats and preserve PNG alpha.
		rgba := image.NewNRGBA(image.Rectangle{Max: src.Bounds().Size()})
		draw.Draw(rgba, rgba.Bounds(), src, src.Bounds().Min, draw.Src)
		var encoded bytes.Buffer
		encoder := png.Encoder{CompressionLevel: png.BestSpeed}
		if err := encoder.Encode(&encoded, rgba); err != nil {
			return nil, receiver.ImagePasteBlocked
		}
		pngFormat, _, _ := registerClipboardFormat.Call(uintptr(unsafe.Pointer(windows.StringToUTF16Ptr("PNG"))))
		formats := []clipboardFormat{
			{id: uint32(pngFormat), data: encoded.Bytes()},
			{id: win.CF_DIBV5, data: imageDIB(rgba)},
		}
		return func(ctx context.Context) receiver.ImageResult {
			return p.commit(ctx, target, formats)
		}, ""
	}, ""
}

func (p *windowsFilePaste) commit(ctx context.Context, target filePasteTarget, formats []clipboardFormat) receiver.FileResult {
	p.mu.Lock()
	defer p.mu.Unlock()
	if time.Now().Before(p.until) {
		return receiver.ImageClipboardBusy
	}
	if !target.manual && (target.window != currentImageWindow() || modifierHeld() ||
		p.editor.focusedImageEditor() != target.editorID || target.window != currentImageWindow()) {
		return receiver.ImageFocusChanged
	}
	if ctx.Err() != nil {
		return receiver.ImagePasteBlocked
	}
	stable := func() bool {
		return ctx.Err() == nil && (target.manual || (!modifierHeld() && target.window == currentImageWindow()))
	}
	var paste func() receiver.FileResult
	if !target.manual {
		format, _, _ := registerClipboardFormat.Call(uintptr(unsafe.Pointer(windows.StringToUTF16Ptr("ExcludeClipboardContentFromMonitorProcessing"))))
		if format == 0 {
			return receiver.ImagePasteBlocked
		}
		formats = append(formats, clipboardFormat{id: uint32(format), data: []byte{0, 0, 0, 0}})
		paste = requestClipboardPaste
	}
	result := writeFileClipboard(formats, target.sequence, stable, paste)
	if result == receiver.ImagePasteRequested || result == receiver.ImagePasteUncertain {
		// Chat apps read the clipboard asynchronously after the keypress.
		p.until = time.Now().Add(2 * time.Second)
	}
	return result
}

func imageDIB(img *image.NRGBA) []byte {
	width, height := img.Bounds().Dx(), img.Bounds().Dy()
	const headerSize = 124
	data := make([]byte, headerSize+width*height*4)
	put32 := binary.LittleEndian.PutUint32
	put16 := binary.LittleEndian.PutUint16
	put32(data[0:], headerSize)
	put32(data[4:], uint32(width))
	put32(data[8:], uint32(-int32(height))) // Top-down bitmap.
	put16(data[12:], 1)
	put16(data[14:], 32)
	put32(data[16:], win.BI_BITFIELDS)
	put32(data[20:], uint32(width*height*4))
	put32(data[40:], 0x00ff0000)
	put32(data[44:], 0x0000ff00)
	put32(data[48:], 0x000000ff)
	put32(data[52:], 0xff000000)
	put32(data[56:], 0x73524742) // LCS_sRGB.
	put32(data[108:], 4)         // LCS_GM_IMAGES.
	for y := 0; y < height; y++ {
		row := img.Pix[y*img.Stride : y*img.Stride+width*4]
		dst := data[headerSize+y*width*4:]
		for x := 0; x < len(row); x += 4 {
			dst[x], dst[x+1], dst[x+2], dst[x+3] = row[x+2], row[x+1], row[x], row[x+3]
		}
	}
	return data
}

type clipboardFormat struct {
	id   uint32
	data []byte
}

func writeFileClipboard(formats []clipboardFormat, expected uintptr, stable func() bool, paste func() receiver.FileResult) receiver.FileResult {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// An owner window on this thread avoids waiting on the main Walk UI thread.
	owner := win.CreateWindowEx(0, windows.StringToUTF16Ptr("STATIC"), nil, 0, 0, 0, 0, 0, win.HWND_MESSAGE, 0, 0, nil)
	if owner == 0 {
		return receiver.ImagePasteBlocked
	}
	defer win.DestroyWindow(owner)

	type clipboardMemory struct {
		format uint32
		handle win.HGLOBAL
	}
	memory := make([]clipboardMemory, 0, len(formats))
	for _, format := range formats {
		if format.id != 0 && len(format.data) != 0 {
			if handle := clipboardDataMemory(format.data); handle != 0 {
				memory = append(memory, clipboardMemory{format.id, handle})
			}
		}
	}
	defer func() {
		for _, block := range memory {
			if block.handle != 0 {
				win.GlobalFree(block.handle)
			}
		}
	}()
	if len(memory) == 0 {
		return receiver.ImagePasteBlocked
	}
	if !win.OpenClipboard(owner) {
		return receiver.ImageClipboardBusy
	}
	open := true
	defer func() {
		if open {
			win.CloseClipboard()
		}
	}()
	if !stable() {
		return receiver.ImageFocusChanged
	}
	if expected != clipboardSequence() {
		return receiver.ImageClipboardChanged
	}
	if !win.EmptyClipboard() {
		return receiver.ImagePasteBlocked
	}
	wrote := false
	for i, block := range memory {
		if win.SetClipboardData(block.format, win.HANDLE(block.handle)) != 0 {
			memory[i].handle = 0 // The clipboard now owns it.
			wrote = true
		}
	}
	if !wrote || !win.CloseClipboard() {
		return receiver.ImagePasteBlocked
	}
	open = false
	if paste != nil && !stable() {
		return receiver.ImageFocusChanged
	}
	// Closing the clipboard can advance the sequence number as Windows adds
	// bitmap formats. Ownership tells us whether another write replaced ours.
	currentOwner, _, _ := getClipboardOwner.Call()
	if currentOwner != uintptr(owner) {
		return receiver.ImageClipboardChanged
	}
	if paste != nil {
		return paste()
	}
	return receiver.ImageClipboardReady
}

func clipboardDataMemory(data []byte) win.HGLOBAL {
	handle := win.GlobalAlloc(win.GMEM_MOVEABLE, uintptr(len(data)))
	if handle == 0 {
		return 0
	}
	pointer := win.GlobalLock(handle)
	if pointer == nil {
		win.GlobalFree(handle)
		return 0
	}
	copy(unsafe.Slice((*byte)(pointer), len(data)), data)
	win.GlobalUnlock(handle)
	return handle
}

func requestClipboardPaste() receiver.FileResult {
	const vKey = 0x56
	keys := [...]input{
		{kind: inputKeyboard, keyboard: keyboardInput{virtualKey: win.VK_CONTROL}},
		{kind: inputKeyboard, keyboard: keyboardInput{virtualKey: vKey}},
		{kind: inputKeyboard, keyboard: keyboardInput{virtualKey: vKey, flags: keyEventUp}},
		{kind: inputKeyboard, keyboard: keyboardInput{virtualKey: win.VK_CONTROL, flags: keyEventUp}},
	}
	count := sendKeyboardInputs(keys[:])
	switch count {
	case len(keys):
		return receiver.ImagePasteRequested
	case 0:
		return receiver.ImagePasteBlocked
	default:
		// A partial SendInput may leave the injected keys down.
		sendKeyboardInputs(keys[2:])
		return receiver.ImagePasteUncertain
	}
}

func windowsImageFolder() string {
	pictures, err := windows.KnownFolderPath(windows.FOLDERID_Pictures, windows.KF_FLAG_DONT_VERIFY)
	if err == nil && pictures != "" {
		return filepath.Join(pictures, "SyncVoice")
	}
	return imagestore.DefaultFolder()
}

func (d *desktop) chooseImageFolder() {
	if _, err := d.selectReceivingFolder(d.window); err != nil {
		walk.MsgBox(d.window, "StatHop",
			d.text("Không lưu được thư mục nhận tệp.", "Could not save the receiving folder."), walk.MsgBoxOK|walk.MsgBoxIconError)
	}
}

func (d *desktop) selectReceivingFolder(owner walk.Form) (bool, error) {
	picker := walk.FileDialog{
		Title:    d.text("Chọn thư mục nhận tệp", "Choose receiving folder"),
		FilePath: d.images.Folder().Path,
	}
	accepted, err := picker.ShowBrowseFolder(owner)
	if err == nil && !accepted {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := d.images.Select(picker.FilePath); err != nil {
		return false, err
	}
	d.updateImageFolderLabel()
	return true, nil
}

func (d *desktop) updateImageFolderLabel() {
	folder := d.images.Folder()
	d.imageFolderButton.SetText(d.text("Chọn thư mục nhận tệp…", "Choose receiving folder…"))
	d.imageFolderButton.SetToolTipText(folder.Path)
	d.renderReceivingFolder()
	d.renderSettingsDetails()
}
