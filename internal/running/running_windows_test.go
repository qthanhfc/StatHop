package running

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func TestNow(t *testing.T) {
	if _, err := Now(); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "wait here.bat")
	if err := os.WriteFile(file, []byte("@echo off\r\nping -n 30 127.0.0.1 >nul\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	child := exec.Command("cmd.exe", "/c", file)
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { child.Process.Kill(); child.Wait() }()
	time.Sleep(500 * time.Millisecond)
	processes, err := readProcesses()
	if err != nil {
		t.Fatal(err)
	}
	at := slices.IndexFunc(processes, func(p process) bool { return p.id == uint32(child.Process.Pid) })
	if at < 0 {
		t.Fatal("the new program is missing")
	}
	p := processes[at]
	if p.command == "" && windows.NewLazySystemDLL("ntdll.dll").NewProc("wine_get_version").Find() == nil {
		t.Skip("this version of Wine does not tell command lines")
	}
	if role, name := describe(p); role != script || name != "wait here.bat" || p.parent != uint32(os.Getpid()) || time.Since(p.started) > time.Minute {
		t.Fatalf("%d %q %+v", role, name, p)
	}
	// It belongs to this program, like the helpers of StatHop.
	report := analyze(processes, nil, uint32(os.Getpid()), time.Now())
	if slices.ContainsFunc(report.Scripts, func(s Script) bool { return s.Name == name(p) }) {
		t.Fatalf("%+v", report)
	}
}

func name(p process) string { _, label := describe(p); return label }
