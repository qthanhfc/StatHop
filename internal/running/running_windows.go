package running

import (
	"fmt"
	"os"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32                = windows.NewLazySystemDLL("user32.dll")
	getWindowText         = user32.NewProc("GetWindowTextW")
	getWindow             = user32.NewProc("GetWindow")
	getWindowLong         = user32.NewProc("GetWindowLongW")
	dwmGetWindowAttribute = windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmGetWindowAttribute")
	enumerate             sync.Mutex
	enumerated            []window
	enumerateCallback     = sync.OnceValue(func() uintptr { return syscall.NewCallback(keepWindow) })
	descriptions          sync.Map      // by path
	processCommandLine    int32    = 60 // ProcessCommandLineInformation, since Windows 8.1
)

// Now reads what is open for the signed-in person.
func Now() (Report, error) {
	processes, err := readProcesses()
	if err != nil {
		return Report{}, err
	}
	enumerate.Lock()
	defer enumerate.Unlock()
	enumerated = nil
	if err := windows.EnumWindows(enumerateCallback(), nil); err != nil {
		return Report{}, err
	}
	paths := make(map[uint32]bool)
	for _, w := range enumerated {
		paths[w.process] = true
	}
	for i := range processes {
		if paths[processes[i].id] {
			processes[i].title = description(processes[i].id)
		}
	}
	return analyze(processes, enumerated, uint32(os.Getpid()), time.Now()), nil
}

// keepWindow collects the windows that the taskbar would show.
func keepWindow(handle windows.HWND, _ uintptr) uintptr {
	const (
		next, ownerOf    = 1, 4 // GW_OWNER
		extendedStyle    = ^uintptr(19)
		toolWindow       = 0x80
		appWindow        = 0x40000
		cloakedAttribute = 14
	)
	if !windows.IsWindowVisible(handle) {
		return next
	}
	style, _, _ := getWindowLong.Call(uintptr(handle), extendedStyle)
	owner, _, _ := getWindow.Call(uintptr(handle), ownerOf)
	if style&appWindow == 0 && (style&toolWindow != 0 || owner != 0) {
		return next
	}
	var cloaked uint32
	dwmGetWindowAttribute.Call(uintptr(handle), cloakedAttribute, uintptr(unsafe.Pointer(&cloaked)), unsafe.Sizeof(cloaked))
	// 2 is the shell, which also hides the windows on other virtual desktops.
	if cloaked&^2 != 0 {
		return next
	}
	w := window{}
	var text [512]uint16
	getWindowText.Call(uintptr(handle), uintptr(unsafe.Pointer(&text[0])), uintptr(len(text)))
	w.title = windows.UTF16ToString(text[:])
	if n, err := windows.GetClassName(handle, &text[0], int32(len(text))); err == nil {
		w.class = windows.UTF16ToString(text[:n])
	}
	if cloaked != 0 && w.class == "ApplicationFrameWindow" {
		return next // a Store app that is suspended in the background
	}
	if _, err := windows.GetWindowThreadProcessId(handle, &w.process); err == nil && w.process != 0 && w.title != "" {
		enumerated = append(enumerated, w)
	}
	return next
}

func readProcesses() ([]process, error) {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(snapshot)
	var own uint32
	if err := windows.ProcessIdToSessionId(uint32(os.Getpid()), &own); err != nil {
		return nil, err
	}
	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	var all []process
	for err = windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		var session uint32
		if entry.ProcessID == 0 || windows.ProcessIdToSessionId(entry.ProcessID, &session) != nil || session != own {
			continue // services and other people
		}
		p := process{id: entry.ProcessID, parent: entry.ParentProcessID, name: windows.UTF16ToString(entry.ExeFile[:])}
		if handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, p.id); err == nil {
			var created, exited, kernel, user windows.Filetime
			if windows.GetProcessTimes(handle, &created, &exited, &kernel, &user) == nil {
				p.started = time.Unix(0, created.Nanoseconds())
			}
			if interpreter(p.name) {
				p.command = commandLine(handle)
				p.args, _ = windows.DecomposeCommandLine(p.command)
			}
			windows.CloseHandle(handle)
		}
		all = append(all, p)
	}
	if err != windows.ERROR_NO_MORE_FILES {
		return nil, err
	}
	return all, nil
}

func commandLine(handle windows.Handle) string {
	var size uint32
	_ = windows.NtQueryInformationProcess(handle, processCommandLine, nil, 0, &size)
	if size < uint32(unsafe.Sizeof(windows.NTUnicodeString{})) || size > 1<<17 {
		return ""
	}
	buffer := make([]uint64, size/8+1) // aligned for the header
	if windows.NtQueryInformationProcess(handle, processCommandLine, unsafe.Pointer(&buffer[0]), size, &size) != nil {
		return ""
	}
	// The text follows its header in the same buffer.
	return (*windows.NTUnicodeString)(unsafe.Pointer(&buffer[0])).String()
}

// description returns the name that a program gives itself, such as "Notepad".
func description(id uint32) string {
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, id)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(handle)
	var text [windows.MAX_LONG_PATH]uint16
	size := uint32(len(text))
	if windows.QueryFullProcessImageName(handle, 0, &text[0], &size) != nil {
		return ""
	}
	file := windows.UTF16ToString(text[:size])
	if known, ok := descriptions.Load(file); ok {
		return known.(string)
	}
	found := fileDescription(file)
	descriptions.Store(file, found)
	return found
}

func fileDescription(file string) string {
	var zero windows.Handle
	size, err := windows.GetFileVersionInfoSize(file, &zero)
	if err != nil || size == 0 || size > 1<<20 {
		return ""
	}
	info := make([]byte, size)
	if windows.GetFileVersionInfo(file, 0, size, unsafe.Pointer(&info[0])) != nil {
		return ""
	}
	var codes *[2]uint16
	var length uint32
	if windows.VerQueryValue(unsafe.Pointer(&info[0]), `\VarFileInfo\Translation`, unsafe.Pointer(&codes), &length) != nil || length < 4 {
		return ""
	}
	for _, field := range []string{"FileDescription", "ProductName"} {
		var value *uint16
		query := fmt.Sprintf(`\StringFileInfo\%04x%04x\%s`, codes[0], codes[1], field)
		if windows.VerQueryValue(unsafe.Pointer(&info[0]), query, unsafe.Pointer(&value), &length) == nil && length > 1 && value != nil {
			if name := clean(windows.UTF16ToString(unsafe.Slice(value, length))); name != "" {
				return name
			}
		}
	}
	return ""
}
