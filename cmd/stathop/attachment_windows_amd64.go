package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"syscall"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

var attachmentClass = win.CLSID{Data1: 0x4125dd96, Data2: 0xe03a, Data3: 0x4103, Data4: [8]byte{0x8f, 0x70, 0xe0, 0x59, 0x7d, 0x80, 0x3b, 0x9c}}
var attachmentInterface = win.IID{Data1: 0x73db1241, Data2: 0x1e85, Data3: 0x4581, Data4: [8]byte{0x8e, 0x4f, 0xa8, 0x1e, 0x1d, 0x0f, 0x8c, 0x57}}

// IAttachmentExecute::Save lets Windows apply its attachment policy before
// the staged file is published or passed to a chat application.
// https://learn.microsoft.com/windows/win32/api/shobjidl_core/nf-shobjidl_core-iattachmentexecute-save
func protectReceivedDocument(path, name string) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hr := win.CoInitializeEx(nil, win.COINIT_APARTMENTTHREADED)
	if win.FAILED(hr) {
		return fmt.Errorf("attachment COM initialization: %#x", uint32(hr))
	}
	defer win.CoUninitialize()
	var object unsafe.Pointer
	hr = win.CoCreateInstance(&attachmentClass, nil, win.CLSCTX_INPROC_SERVER, &attachmentInterface, &object)
	if win.FAILED(hr) || object == nil {
		return fmt.Errorf("attachment services: %#x", uint32(hr))
	}
	defer releaseCOM(object)
	const setLocalPath, setFileName, setReferrer, save = 5, 6, 8, 11
	for _, field := range []struct {
		index uintptr
		text  string
	}{{setLocalPath, path}, {setFileName, name}, {setReferrer, "about:internet"}} {
		ptr, err := windows.UTF16PtrFromString(field.text)
		if err != nil {
			return err
		}
		result, _, _ := syscall.SyscallN(comMethod(object, field.index), uintptr(object), uintptr(unsafe.Pointer(ptr)))
		runtime.KeepAlive(ptr)
		if win.FAILED(win.HRESULT(result)) {
			return fmt.Errorf("attachment policy: %#x", uint32(result))
		}
	}
	result, _, _ := syscall.SyscallN(comMethod(object, save), uintptr(object))
	if win.FAILED(win.HRESULT(result)) {
		return fmt.Errorf("attachment scan: %#x", uint32(result))
	}
	return nil
}

func copyAttachmentZone(source, destination string) error {
	input, err := os.Open(source + ":Zone.Identifier")
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, windows.ERROR_INVALID_NAME) {
		return nil
	}
	if err != nil {
		return err
	}
	defer input.Close()
	// An alternate data stream may include a URL. Preserve only the stream
	// Windows supplied and place it on the completed copy before replacement.
	out, err := os.OpenFile(destination+":Zone.Identifier", os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, input)
	return errors.Join(err, out.Close())
}
