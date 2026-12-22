//go:build windows

package overview

import (
	"errors"
	"golang.org/x/sys/windows"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

func configureCommand(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
}

// LocateCodex looks only in PATH and the vendor binary location relative to
// the official npm Windows shim; never invokes PowerShell or a batch file.
func LocateCodex() (string, error) {
	if path, err := exec.LookPath("codex.exe"); err == nil {
		return path, nil
	}
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if !filepath.IsAbs(dir) {
			continue
		}
		for _, arch := range []string{"x64", "arm64"} {
			base := filepath.Join(dir, "node_modules", "@openai", "codex", "node_modules", "@openai", "codex-win32-"+arch, "vendor")
			paths, _ := filepath.Glob(filepath.Join(base, "*", "bin", "codex.exe"))
			if len(paths) == 1 {
				return paths[0], nil
			}
		}
	}
	return "", errors.New("Codex CLI not found")
}
func Processes() (map[string]bool, error) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(snap)
	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	if err = windows.Process32First(snap, &entry); err != nil {
		return nil, err
	}
	found := map[string]bool{}
	for {
		found[strings.ToLower(windows.UTF16ToString(entry.ExeFile[:]))] = true
		if err = windows.Process32Next(snap, &entry); err != nil {
			break
		}
	}
	if !errors.Is(err, windows.ERROR_NO_MORE_FILES) {
		return nil, err
	}
	return found, nil
}
