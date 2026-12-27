package main

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	"image/png"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

var (
	mediaShell32                   = windows.NewLazySystemDLL("shell32.dll")
	mediaGetKnownFolderIDList      = mediaShell32.NewProc("SHGetKnownFolderIDList")
	mediaCreateItemFromIDList      = mediaShell32.NewProc("SHCreateItemFromIDList")
	mediaCreateItemFromParsingName = mediaShell32.NewProc("SHCreateItemFromParsingName")
	iidMediaShellItem              = win.IID{Data1: 0x43826d1e, Data2: 0xe718, Data3: 0x42ee, Data4: [8]byte{0xbc, 0x55, 0xa1, 0xe2, 0x61, 0xc3, 0x7b, 0xfe}}
	bhidMediaEnumItems             = win.IID{Data1: 0x94f60519, Data2: 0x2850, Data3: 0x4924, Data4: [8]byte{0xaa, 0x5a, 0xd1, 0x5e, 0x84, 0x86, 0x80, 0x39}}
	iidMediaEnumShellItems         = win.IID{Data1: 0x70629033, Data2: 0xe363, Data3: 0x4a28, Data4: [8]byte{0xa5, 0x67, 0x0d, 0xb7, 0x80, 0x06, 0xe6, 0xd7}}
	iidMediaShellItemImageFactory  = win.IID{Data1: 0xbcc18b79, Data2: 0xba16, Data3: 0x442f, Data4: [8]byte{0x80, 0xc4, 0x8a, 0x59, 0xc3, 0x0c, 0x46, 0x3b}}
	clsidMediaActivationManager    = win.CLSID{Data1: 0x45ba127d, Data2: 0x10a8, Data3: 0x46ea, Data4: [8]byte{0x8a, 0xb7, 0x56, 0xea, 0x90, 0x78, 0x94, 0x3c}}
	iidMediaActivationManager      = win.IID{Data1: 0x2e941141, Data2: 0x7f97, Data3: 0x4756, Data4: [8]byte{0xba, 0x1d, 0x9d, 0xec, 0xde, 0x89, 0x4a, 0x3d}}
)

type windowsMediaApp struct {
	Name        string `json:"name"`
	ParsingName string `json:"parsingName"`
	PackageID   string `json:"packageId,omitempty"`
	Kind        string `json:"kind,omitempty"`
	Target      string `json:"target,omitempty"`
	Color       string `json:"color,omitempty"`
	Confirm     bool   `json:"confirm,omitempty"`
	WorkingDir  string `json:"workingDir,omitempty"`
	Arguments   string `json:"arguments,omitempty"`
}

func (app windowsMediaApp) id() string {
	digest := sha256.Sum256([]byte(strings.ToUpper(app.ParsingName)))
	return hex.EncodeToString(digest[:16])
}

func (app windowsMediaApp) shellName() string {
	if filepath.IsAbs(app.ParsingName) || strings.HasPrefix(app.ParsingName, "::") || strings.HasPrefix(app.ParsingName, "shell:") {
		return app.ParsingName
	}
	// The AppsFolder can return just its child name even for an absolute parsing request.
	return `shell:AppsFolder\` + app.ParsingName
}

func mediaCOMError(action string, result uintptr) error {
	return fmt.Errorf("%s returned HRESULT 0x%08X", action, uint32(result))
}

func windowsMediaCatalog() ([]windowsMediaApp, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if result := win.CoInitializeEx(nil, win.COINIT_APARTMENTTHREADED); win.FAILED(result) {
		return nil, mediaCOMError("CoInitializeEx", uintptr(result))
	}
	defer win.CoUninitialize()
	var pidl unsafe.Pointer
	result, _, _ := mediaGetKnownFolderIDList.Call(uintptr(unsafe.Pointer(windows.FOLDERID_AppsFolder)), 0, 0, uintptr(unsafe.Pointer(&pidl)))
	if win.FAILED(win.HRESULT(result)) || pidl == nil {
		return nil, mediaCOMError("SHGetKnownFolderIDList", result)
	}
	defer windows.CoTaskMemFree(pidl)
	var folder unsafe.Pointer
	result, _, _ = mediaCreateItemFromIDList.Call(uintptr(pidl), uintptr(unsafe.Pointer(&iidMediaShellItem)), uintptr(unsafe.Pointer(&folder)))
	if win.FAILED(win.HRESULT(result)) || folder == nil {
		return nil, mediaCOMError("SHCreateItemFromIDList", result)
	}
	defer releaseCOM(folder)
	var items unsafe.Pointer
	const bindToHandler = 3
	result, _, _ = syscall.SyscallN(comMethod(folder, bindToHandler), uintptr(folder), 0, uintptr(unsafe.Pointer(&bhidMediaEnumItems)),
		uintptr(unsafe.Pointer(&iidMediaEnumShellItems)), uintptr(unsafe.Pointer(&items)))
	if win.FAILED(win.HRESULT(result)) || items == nil {
		return nil, mediaCOMError("BindToHandler", result)
	}
	defer releaseCOM(items)

	var apps []windowsMediaApp
	seen := make(map[string]bool)
	const enumNext = 3
	for {
		var item unsafe.Pointer
		var fetched uint32
		result, _, _ = syscall.SyscallN(comMethod(items, enumNext), uintptr(items), 1, uintptr(unsafe.Pointer(&item)), uintptr(unsafe.Pointer(&fetched)))
		if win.FAILED(win.HRESULT(result)) {
			return nil, mediaCOMError("IEnumShellItems.Next", result)
		}
		if fetched == 0 || item == nil {
			break
		}
		app := mediaAppFromShellItem(item)
		releaseCOM(item)
		if app.Name != "" && app.ParsingName != "" && !seen[app.id()] {
			seen[app.id()] = true
			apps = append(apps, app)
		}
	}
	slices.SortFunc(apps, func(a, b windowsMediaApp) int {
		return cmp.Or(strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), strings.Compare(a.ParsingName, b.ParsingName))
	})
	return apps, nil
}

func mediaAppFromShellItem(item unsafe.Pointer) windowsMediaApp {
	const (
		sigdnNormalDisplay          = 0
		sigdnParentRelativeParsing  = 0x80018001
		sigdnDesktopAbsoluteParsing = 0x80028000
	)
	app := windowsMediaApp{Name: mediaShellItemName(item, sigdnNormalDisplay), ParsingName: mediaShellItemName(item, sigdnDesktopAbsoluteParsing)}
	relative := mediaShellItemName(item, sigdnParentRelativeParsing)
	if strings.Contains(relative, "!") && !strings.ContainsAny(relative, `:\/`) {
		app.PackageID = relative
	}
	return app
}

func mediaShellItemName(item unsafe.Pointer, nameType uintptr) string {
	const getDisplayName = 5
	var name *uint16
	result, _, _ := syscall.SyscallN(comMethod(item, getDisplayName), uintptr(item), nameType, uintptr(unsafe.Pointer(&name)))
	if win.FAILED(win.HRESULT(result)) || name == nil {
		return ""
	}
	defer windows.CoTaskMemFree(unsafe.Pointer(name))
	return windows.UTF16PtrToString(name)
}

func launchWindowsMediaApp(app windowsMediaApp) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if result := win.CoInitializeEx(nil, win.COINIT_APARTMENTTHREADED); win.FAILED(result) {
		return mediaCOMError("CoInitializeEx", uintptr(result))
	}
	defer win.CoUninitialize()
	if app.PackageID != "" {
		if app.WorkingDir != "" || app.Arguments != "" {
			return fmt.Errorf("packaged applications do not support launch arguments")
		}
		var manager unsafe.Pointer
		result := win.CoCreateInstance(&clsidMediaActivationManager, nil, win.CLSCTX_LOCAL_SERVER, &iidMediaActivationManager, &manager)
		if win.FAILED(result) || manager == nil {
			return mediaCOMError("IApplicationActivationManager", uintptr(result))
		}
		defer releaseCOM(manager)
		id, err := windows.UTF16PtrFromString(app.PackageID)
		if err != nil {
			return err
		}
		const activateApplication = 3
		var processID uint32
		status, _, _ := syscall.SyscallN(comMethod(manager, activateApplication), uintptr(manager), uintptr(unsafe.Pointer(id)), 0, 0, uintptr(unsafe.Pointer(&processID)))
		if win.FAILED(win.HRESULT(status)) {
			return mediaCOMError("ActivateApplication", status)
		}
		return nil
	}
	target, err := windows.UTF16PtrFromString(app.shellName())
	if err != nil {
		return err
	}
	var args, dir *uint16
	if app.Arguments != "" {
		args, err = windows.UTF16PtrFromString(app.Arguments)
		if err != nil {
			return err
		}
	}
	if app.WorkingDir != "" {
		dir, err = windows.UTF16PtrFromString(app.WorkingDir)
		if err != nil {
			return err
		}
	}
	return windows.ShellExecute(0, windows.StringToUTF16Ptr("open"), target, args, dir, win.SW_SHOWNORMAL)
}

func windowsMediaAppIcon(app windowsMediaApp) []byte {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if win.FAILED(win.CoInitializeEx(nil, win.COINIT_APARTMENTTHREADED)) {
		return nil
	}
	defer win.CoUninitialize()
	name, err := windows.UTF16PtrFromString(app.shellName())
	if err != nil {
		return nil
	}
	var factory unsafe.Pointer
	result, _, _ := mediaCreateItemFromParsingName.Call(uintptr(unsafe.Pointer(name)), 0,
		uintptr(unsafe.Pointer(&iidMediaShellItemImageFactory)), uintptr(unsafe.Pointer(&factory)))
	if win.FAILED(win.HRESULT(result)) || factory == nil {
		return nil
	}
	defer releaseCOM(factory)
	const getImage, iconOnly, iconSide = 3, 4, 96 // Sharp on a phone screen.
	var bitmap win.HBITMAP
	// SIZE is passed by value as an eight-byte argument on Windows x64.
	result, _, _ = syscall.SyscallN(comMethod(factory, getImage), uintptr(factory), iconSide|iconSide<<32, iconOnly, uintptr(unsafe.Pointer(&bitmap)))
	if win.FAILED(win.HRESULT(result)) || bitmap == 0 {
		return nil
	}
	defer win.DeleteObject(win.HGDIOBJ(bitmap))
	return encodeMediaIcon(bitmap)
}

// trimIcon removes the wide empty border that Windows adds around an old, small
// icon when a larger size was requested.
func trimIcon(icon *image.RGBA) image.Image {
	bounds := icon.Bounds()
	used := image.Rectangle{}
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			if icon.RGBAAt(x, y).A != 0 {
				used = used.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	side := max(used.Dx(), used.Dy())
	if side == 0 || side*10 > max(bounds.Dx(), bounds.Dy())*7 {
		return icon
	}
	left := max(bounds.Min.X, min(used.Min.X-(side-used.Dx())/2, bounds.Max.X-side))
	top := max(bounds.Min.Y, min(used.Min.Y-(side-used.Dy())/2, bounds.Max.Y-side))
	return icon.SubImage(image.Rect(left, top, left+side, top+side))
}

func encodeMediaIcon(bitmap win.HBITMAP) []byte {
	var description win.BITMAP
	if win.GetObject(win.HGDIOBJ(bitmap), unsafe.Sizeof(description), unsafe.Pointer(&description)) == 0 {
		return nil
	}
	width, height := int(description.BmWidth), int(description.BmHeight)
	if width <= 0 || width > 256 || height <= 0 || height > 256 {
		return nil
	}
	dc := win.CreateCompatibleDC(0)
	if dc == 0 {
		return nil
	}
	defer win.DeleteDC(dc)
	pixels := image.NewRGBA(image.Rect(0, 0, width, height))
	info := win.BITMAPINFO{BmiHeader: win.BITMAPINFOHEADER{
		BiSize: uint32(unsafe.Sizeof(win.BITMAPINFOHEADER{})), BiWidth: int32(width), BiHeight: -int32(height), BiPlanes: 1, BiBitCount: 32,
	}}
	if win.GetDIBits(dc, bitmap, 0, uint32(height), &pixels.Pix[0], &info, win.DIB_RGB_COLORS) != int32(height) {
		return nil
	}
	alpha := false
	for i := 0; i < len(pixels.Pix); i += 4 {
		pixels.Pix[i], pixels.Pix[i+2] = pixels.Pix[i+2], pixels.Pix[i]
		alpha = alpha || pixels.Pix[i+3] != 0
	}
	if !alpha {
		for i := 3; i < len(pixels.Pix); i += 4 {
			pixels.Pix[i] = 255
		}
	}
	var encoded bytes.Buffer
	if png.Encode(&encoded, trimIcon(pixels)) != nil {
		return nil
	}
	return encoded.Bytes()
}
