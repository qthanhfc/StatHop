package adblock

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

//go:embed dns_windows.ps1
var settingsScript string

type adapterDNS struct {
	Adapter   string   `json:"adapter"`
	Index     uint32   `json:"index"`
	Family    string   `json:"family"`
	Manual    []string `json:"manual"`
	Effective []string `json:"effective"`
}

type dnsPlan struct {
	entries   []adapterDNS
	upstreams []string
	loopbacks []netip.AddrPort
}

func windowsPowerShell() (string, error) {
	system, err := windows.GetSystemDirectory()
	if err != nil {
		return "", err
	}
	return filepath.Join(system, "WindowsPowerShell", "v1.0", "powershell.exe"), nil
}

func inspectDNS(ctx context.Context) ([]adapterDNS, error) {
	path, err := windowsPowerShell()
	if err != nil {
		return nil, err
	}
	code := encodeScript("$mode='inspect'\n" + settingsScript)
	cmd := exec.CommandContext(ctx, path, "-NoLogo", "-NoProfile", "-NonInteractive", "-EncodedCommand", code)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	out, err := cmd.Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && len(exit.Stderr) != 0 {
			err = fmt.Errorf("%w: %s", err, strings.TrimSpace(string(exit.Stderr)))
		}
		return nil, fmt.Errorf("read Windows DNS: %w", err)
	}
	var entries []adapterDNS
	if err := json.Unmarshal(bytes.TrimPrefix(out, []byte{0xef, 0xbb, 0xbf}), &entries); err != nil {
		return nil, fmt.Errorf("read DNS snapshot: %w", err)
	}
	return entries, nil
}

func preparePlan(entries []adapterDNS) (dnsPlan, error) {
	var plan dnsPlan
	for _, entry := range entries {
		usable := false
		for _, raw := range entry.Effective {
			addr, err := netip.ParseAddr(raw)
			if err != nil || addr.IsUnspecified() || addr.IsMulticast() {
				continue
			}
			if addr.IsLoopback() {
				return dnsPlan{}, errors.New("Windows already uses a local DNS resolver")
			}
			// Windows may list deprecated site-local placeholder addresses.
			if addr.Is6() && netip.MustParsePrefix("fec0::/10").Contains(addr.WithZone("")) {
				continue
			}
			if addr.Is6() && addr.IsLinkLocalUnicast() && addr.Zone() == "" {
				addr = addr.WithZone(strconv.FormatUint(uint64(entry.Index), 10))
			}
			upstream := netip.AddrPortFrom(addr, 53).String()
			if !slices.Contains(plan.upstreams, upstream) {
				plan.upstreams = append(plan.upstreams, upstream)
			}
			usable = true
		}
		if usable {
			plan.entries = append(plan.entries, entry)
			loopback := netip.MustParseAddrPort("127.0.0.1:53")
			if entry.Family == "IPv6" {
				loopback = netip.MustParseAddrPort("[::1]:53")
			}
			if !slices.Contains(plan.loopbacks, loopback) {
				plan.loopbacks = append(plan.loopbacks, loopback)
			}
		}
	}
	if len(plan.entries) == 0 {
		return dnsPlan{}, errDNSNetwork
	}
	return plan, nil
}

type guard struct {
	process windows.Handle
	ready   windows.Handle
	stop    windows.Handle
	flush   windows.Handle
}

func launchGuard(owner uintptr, plan dnsPlan) (*guard, error) {
	snapshot, err := json.Marshal(plan.entries)
	if err != nil {
		return nil, err
	}
	planInit := "$plan=@(ConvertFrom-Json -InputObject ([Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('" +
		base64.StdEncoding.EncodeToString(snapshot) + "'))))\n"
	rollback := commandArguments("$mode='restore'\n" + planInit + settingsScript)
	script := "$mode='guard'\n$restoreArguments='" + strings.ReplaceAll(rollback, "'", "''") + "'\n" + planInit + settingsScript
	return launchNetworkGuard(owner, "DNS", script)
}

func launchNetworkGuard(owner uintptr, scope, script string) (*guard, error) {
	name := `Local\SyncVoice.` + scope + "." + rand.Text()
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, err
	}
	descriptor, err := windows.SecurityDescriptorFromString("D:P(A;;GA;;;SY)(A;;GA;;;BA)(A;;GA;;;" + user.User.Sid.String() + ")")
	if err != nil {
		return nil, err
	}
	attributes := windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: descriptor}
	g := new(guard)
	for _, event := range []struct {
		handle *windows.Handle
		suffix string
		manual uint32
	}{{&g.ready, ".Ready", 1}, {&g.stop, ".Stop", 1}, {&g.flush, ".Flush", 0}} {
		*event.handle, err = windows.CreateEvent(&attributes, event.manual, 0, windows.StringToUTF16Ptr(name+event.suffix))
		if err != nil {
			g.close()
			return nil, err
		}
	}
	var created, exited, kernel, userTime windows.Filetime
	if err = windows.GetProcessTimes(windows.CurrentProcess(), &created, &exited, &kernel, &userTime); err != nil {
		g.close()
		return nil, err
	}
	ticks := uint64(created.HighDateTime)<<32 | uint64(created.LowDateTime)
	start := fmt.Sprintf("$processId=%d\n$processCreated=%dL\n$eventName='%s'\n", windows.GetCurrentProcessId(), ticks, name)
	g.process, err = elevatedPowerShell(owner, commandArguments(start+script))
	if err != nil {
		g.close()
		return nil, err
	}
	return g, nil
}

func (g *guard) awaitReady() error {
	event, err := windows.WaitForMultipleObjects([]windows.Handle{g.ready, g.process}, false, 35_000)
	if err != nil {
		return err
	}
	switch event {
	case windows.WAIT_OBJECT_0:
		return nil
	case windows.WAIT_OBJECT_0 + 1:
		return guardResult(g.process)
	default:
		return errors.New("Windows did not apply DNS in time")
	}
}

func (g *guard) stopped() bool {
	code, err := windows.WaitForSingleObject(g.process, 0)
	return err == nil && code == windows.WAIT_OBJECT_0
}

func (g *guard) restore() error {
	_ = windows.SetEvent(g.stop)
	result, err := windows.WaitForSingleObject(g.process, 25_000)
	if err != nil {
		return err
	}
	if result != windows.WAIT_OBJECT_0 {
		return errors.New("Windows is still restoring the previous DNS settings")
	}
	return guardResult(g.process)
}

func (g *guard) close() {
	for _, handle := range []windows.Handle{g.process, g.ready, g.stop, g.flush} {
		if handle != 0 {
			_ = windows.CloseHandle(handle)
		}
	}
}

var (
	errDNSNetwork = errors.New("no reachable Windows DNS server yet")
	errGuardBusy  = errors.New("another SyncVoice DNS session is running")
	errPending    = errors.New("a previous DNS snapshot still needs to be restored")
	errApply      = errors.New("Windows rejected the DNS changes or its network settings changed")
	errRestore    = errors.New("Windows could not restore all previous DNS settings")
)

func guardResult(process windows.Handle) error {
	var code uint32
	if err := windows.GetExitCodeProcess(process, &code); err != nil {
		return err
	}
	switch code {
	case 0:
		return nil
	case 20:
		return errGuardBusy
	case 21:
		return errPending
	case 22:
		return errApply
	case 23:
		return errRestore
	case 30:
		return ErrWiFiPrivateNetwork
	case 31:
		return errors.New("Windows could not allow Wi-Fi DNS through the firewall")
	case 32:
		return errors.New("Windows could not remove the SyncVoice Wi-Fi DNS firewall rules")
	default:
		return fmt.Errorf("Windows DNS helper stopped with status %d", code)
	}
}

func recoverDNS(owner uintptr) error {
	handle, err := elevatedPowerShell(owner, commandArguments("$mode='recover'\n"+settingsScript))
	if err != nil {
		return err
	}
	defer windows.CloseHandle(handle)
	status, err := windows.WaitForSingleObject(handle, 25_000)
	if err != nil {
		return err
	}
	if status != windows.WAIT_OBJECT_0 {
		return errRestore
	}
	return guardResult(handle)
}

type shellExecuteInfo struct {
	size, mask       uint32
	window           uintptr
	verb, file, args *uint16
	directory        *uint16
	show             int32
	instance         uintptr
	idList           unsafe.Pointer
	class            *uint16
	classKey         windows.Handle
	hotkey           uint32
	iconOrMonitor    windows.Handle
	process          windows.Handle
}

var shellExecute = windows.NewLazySystemDLL("shell32.dll").NewProc("ShellExecuteExW")

func elevatedPowerShell(owner uintptr, arguments string) (windows.Handle, error) {
	program, err := windowsPowerShell()
	if err != nil {
		return 0, err
	}
	if len(arguments) > 30_000 {
		return 0, errors.New("Windows DNS snapshot exceeds command limit")
	}
	info := shellExecuteInfo{
		mask:   0x40 | 0x100 | 0x400, // retain process handle, wait for launch, suppress shell errors
		window: owner, verb: windows.StringToUTF16Ptr("runas"), file: windows.StringToUTF16Ptr(program),
		args: windows.StringToUTF16Ptr(arguments),
	}
	info.size = uint32(unsafe.Sizeof(info))
	ok, _, shellErr := shellExecute.Call(uintptr(unsafe.Pointer(&info)))
	runtime.KeepAlive(&info)
	if ok == 0 {
		return 0, shellErr
	}
	if info.process == 0 {
		return 0, errors.New("Windows did not return the DNS helper process")
	}
	return info.process, nil
}

func commandArguments(script string) string {
	// Compress the two embedded scripts so their arguments stay below Windows'
	// command limit even with a saved configuration for multiple adapters.
	var data bytes.Buffer
	writer := gzip.NewWriter(&data)
	_, _ = writer.Write([]byte(script))
	_ = writer.Close()
	loader := "$d=[IO.Compression.GZipStream]::new([IO.MemoryStream]::new([Convert]::FromBase64String('" +
		base64.StdEncoding.EncodeToString(data.Bytes()) +
		"')),[IO.Compression.CompressionMode]::Decompress);& ([scriptblock]::Create(([IO.StreamReader]::new($d)).ReadToEnd()))"
	// Only the loader goes on the command line. Its payload contains no
	// quotes, whitespace, or PowerShell syntax outside the fixed wrapper.
	return `-NoLogo -NoProfile -NonInteractive -Command "` + loader + `"`
}

func encodeScript(script string) string {
	data := make([]byte, 0, 2*len(script))
	for _, character := range utf16.Encode([]rune(script)) {
		data = binary.LittleEndian.AppendUint16(data, character)
	}
	return base64.StdEncoding.EncodeToString(data)
}

const pauseDuration = 15 * time.Minute
