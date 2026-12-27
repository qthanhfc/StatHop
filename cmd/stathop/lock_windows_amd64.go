package main

import (
	"errors"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The lock hides the StatHop window after the PC was idle for a while and asks
// for Windows Hello, a PIN or the Windows password. Phones keep working. It
// keeps passers-by out; it does not protect files of the signed-in account.

var (
	lockUser32           = windows.NewLazySystemDLL("user32.dll")
	lockLastInput        = lockUser32.NewProc("GetLastInputInfo")
	lockTickCount        = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetTickCount")
	lockCredUI           = windows.NewLazySystemDLL("credui.dll")
	lockCredPrompt       = lockCredUI.NewProc("CredUIPromptForWindowsCredentialsW")
	lockCredUnpack       = lockCredUI.NewProc("CredUnPackAuthenticationBufferW")
	lockLogonUser        = windows.NewLazySystemDLL("advapi32.dll").NewProc("LogonUserW")
	lockTaskMemFree      = windows.NewLazySystemDLL("ole32.dll").NewProc("CoTaskMemFree")
	consentClass         = "Windows.Security.Credentials.UI.UserConsentVerifier"
	consentStatics       = windows.GUID{Data1: 0xaf4f3f91, Data2: 0x564c, Data3: 0x4ddc, Data4: [8]byte{0xb8, 0xb5, 0x97, 0x34, 0x47, 0x62, 0x7c, 0x65}}
	consentInterop       = windows.GUID{Data1: 0x39e050c3, Data2: 0x4e74, Data3: 0x441a, Data4: [8]byte{0x8d, 0xc0, 0xb8, 0x11, 0x04, 0xdf, 0x94, 0x9c}}
	consentResultPromise = asyncOperationID("enum(" + consentClass[:len(consentClass)-len("UserConsentVerifier")] + "UserConsentVerificationResult;i4)")
)

type ownerCheck int

const (
	ownerVerified ownerCheck = iota
	ownerCanceled
	ownerRefused
	ownerUnavailable // Windows has no PIN, Hello or password to ask for.
)

const ownerCheckTimeout = 2 * time.Minute

func idleTime() time.Duration {
	info := struct{ size, tick uint32 }{size: 8}
	if ok, _, _ := lockLastInput.Call(uintptr(unsafe.Pointer(&info))); ok == 0 {
		return 0
	}
	now, _, _ := lockTickCount.Call()
	return time.Duration(uint32(now)-info.tick) * time.Millisecond // Both wrap after 49 days.
}

func (d *desktop) tickLock() {
	if minutes := d.options.LockMinutes; minutes > 0 && !d.locked && !d.unlocking && idleTime() >= time.Duration(minutes)*time.Minute {
		d.setLocked(true)
	}
}

func (d *desktop) setLocked(locked bool) {
	if d.locked == locked {
		return
	}
	d.locked = locked
	d.logger().Info("window lock changed", "locked", locked)
	if !locked && d.pairUnlocked {
		d.pairUnlocked = false
		if d.qr == nil && d.window.Visible() {
			d.reloadNetworks()
		}
	}
	d.updateTray()
	d.studio.refresh()
}

// verifyOwner asks on its own thread, so the window and the phones stay responsive.
func (d *desktop) verifyOwner(message string, done func(ownerCheck)) {
	if d.unlocking {
		return
	}
	d.unlocking = true
	d.studio.refresh()
	window := uintptr(d.window.Handle())
	go func() {
		result := askWindowsOwner(window, message)
		d.onUI(func() {
			d.unlocking = false
			done(result)
			d.studio.refresh()
		})
	}()
}

func (d *desktop) unlock() {
	if !d.locked {
		return
	}
	d.verifyOwner(d.text("Mở khóa StatHop", "Unlock StatHop"), func(result ownerCheck) {
		if result == ownerVerified {
			d.studio.feedback = ""
			d.setLocked(false)
			return
		}
		d.studio.feedback = d.ownerProblem(result)
	})
}

// changeLock asks before every change: turning the lock on proves that it can be
// opened again, and turning it off must not be possible for a passer-by.
func (d *desktop) changeLock(value string) {
	minutes, err := strconv.Atoi(value)
	if err != nil || !slices.Contains(lockChoices, minutes) || minutes == d.options.LockMinutes {
		return
	}
	d.verifyOwner(d.text("Xác nhận để đổi khóa cửa sổ StatHop", "Confirm the change to the StatHop window lock"), func(result ownerCheck) {
		if result != ownerVerified {
			d.studio.feedback = d.ownerProblem(result)
			return
		}
		d.studio.feedback = ""
		d.options.LockMinutes = minutes
		d.savePreferences()
		if minutes == 0 {
			d.setLocked(false)
		}
	})
}

func (d *desktop) ownerProblem(result ownerCheck) string {
	switch result {
	case ownerCanceled:
		return ""
	case ownerUnavailable:
		return d.text("Windows chưa có mã PIN, Windows Hello hoặc mật khẩu để xác nhận. Hãy đặt trong Cài đặt Windows → Tài khoản → Tùy chọn đăng nhập.",
			"Windows has no PIN, Windows Hello or password to confirm with. Set one under Windows Settings → Accounts → Sign-in options.")
	}
	return d.text("Windows chưa xác nhận được bạn. Hãy thử lại.", "Windows could not confirm it is you. Try again.")
}

func askWindowsOwner(window uintptr, message string) ownerCheck {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if result, asked := askWindowsHello(window, message); asked {
		return result
	}
	return askWindowsPassword(window, message)
}

// askWindowsHello reports false when this PC has no Hello or PIN to ask for.
func askWindowsHello(window uintptr, message string) (ownerCheck, bool) {
	if hr, _, _ := mediaRoInitialize.Call(1); int32(hr) < 0 {
		return 0, false
	}
	defer mediaRoUninitialize.Call()
	statics := winRTFactory(consentClass, &consentStatics)
	if statics == nil {
		return 0, false
	}
	defer releaseCOM(statics)
	const available, busy = 0, 4
	state, ok := waitWinRTValue(mediaGetObject(statics, inspectableFirst), time.Now().Add(10*time.Second))
	if !ok || state != available && state != busy {
		return 0, false
	}
	interop := winRTFactory(consentClass, &consentInterop)
	if interop == nil {
		return 0, false
	}
	defer releaseCOM(interop)
	text := winRTString(message)
	defer mediaDeleteString.Call(text)
	var operation unsafe.Pointer
	hr, _, _ := syscall.SyscallN(comMethod(interop, inspectableFirst), uintptr(interop), window, text,
		uintptr(unsafe.Pointer(&consentResultPromise)), uintptr(unsafe.Pointer(&operation)))
	if int32(hr) < 0 || operation == nil {
		return 0, false
	}
	result, ok := waitWinRTValue(operation, time.Now().Add(ownerCheckTimeout))
	if !ok {
		return ownerCanceled, true
	}
	switch result {
	case 0:
		return ownerVerified, true
	case 1, 2, 3: // No device, not set up or turned off by a policy.
		return 0, false
	case 6:
		return ownerCanceled, true
	}
	return ownerRefused, true
}

func winRTString(text string) uintptr {
	encoded, err := windows.UTF16FromString(text)
	if err != nil || len(encoded) < 2 {
		return 0 // A null HSTRING is the empty string.
	}
	var value uintptr
	mediaCreateString.Call(uintptr(unsafe.Pointer(&encoded[0])), uintptr(len(encoded)-1), uintptr(unsafe.Pointer(&value)))
	runtime.KeepAlive(encoded)
	return value
}

func winRTFactory(class string, id *windows.GUID) unsafe.Pointer {
	name := winRTString(class)
	if name == 0 {
		return nil
	}
	defer mediaDeleteString.Call(name)
	var factory unsafe.Pointer
	hr, _, _ := mediaRoGetFactory.Call(name, uintptr(unsafe.Pointer(id)), uintptr(unsafe.Pointer(&factory)))
	if int32(hr) < 0 {
		return nil
	}
	return factory
}

// waitWinRTValue is waitMediaObject for an operation that returns an enum.
func waitWinRTValue(operation unsafe.Pointer, deadline time.Time) (int32, bool) {
	if operation == nil {
		return 0, false
	}
	defer releaseCOM(operation)
	var info unsafe.Pointer
	hr, _, _ := syscall.SyscallN(comMethod(operation, 0), uintptr(operation), uintptr(unsafe.Pointer(&mediaAsyncInfo)), uintptr(unsafe.Pointer(&info)))
	if int32(hr) < 0 || info == nil {
		return 0, false
	}
	defer releaseCOM(info)
	for {
		var status, value int32
		hr, _, _ = syscall.SyscallN(comMethod(info, asyncStatusSlot), uintptr(info), uintptr(unsafe.Pointer(&status)))
		if int32(hr) < 0 || status > 1 {
			return 0, false
		}
		if status == 1 {
			hr, _, _ = syscall.SyscallN(comMethod(operation, asyncResultsSlot), uintptr(operation), uintptr(unsafe.Pointer(&value)))
			return value, int32(hr) >= 0
		}
		if !time.Now().Before(deadline) {
			syscall.SyscallN(comMethod(info, asyncCancelSlot), uintptr(info))
			return 0, false
		}
		time.Sleep(20 * time.Millisecond)
	}
}

type credUIInfo struct {
	size             uint32
	parent           uintptr
	message, caption *uint16
	banner           uintptr
}

// askWindowsPassword is for PCs without a PIN. Windows shows the prompt and
// checks the password; StatHop clears its copy right away.
func askWindowsPassword(window uintptr, message string) ownerCheck {
	owner, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return ownerUnavailable
	}
	const (
		enumerateCurrentUser = 0x200
		errCancelled         = 1223
		accountRestriction   = windows.ERROR_ACCOUNT_RESTRICTION
	)
	info := credUIInfo{parent: window, message: windows.StringToUTF16Ptr(message), caption: windows.StringToUTF16Ptr("StatHop")}
	info.size = uint32(unsafe.Sizeof(info))
	var problem uintptr
	for range 3 {
		var auth, save uint32
		var blob uintptr
		var length uint32
		code, _, _ := lockCredPrompt.Call(uintptr(unsafe.Pointer(&info)), problem, uintptr(unsafe.Pointer(&auth)), 0, 0,
			uintptr(unsafe.Pointer(&blob)), uintptr(unsafe.Pointer(&length)), uintptr(unsafe.Pointer(&save)), enumerateCurrentUser)
		if code == errCancelled {
			return ownerCanceled
		}
		if code != 0 || blob == 0 {
			return ownerUnavailable
		}
		err := checkWindowsPassword(blob, length, owner.User.Sid)
		clear(unsafe.Slice((*byte)(*(*unsafe.Pointer)(unsafe.Pointer(&blob))), length))
		lockTaskMemFree.Call(blob)
		switch {
		case err == nil:
			return ownerVerified
		case errors.Is(err, accountRestriction):
			return ownerUnavailable // An account without a password.
		}
		problem = uintptr(windows.ERROR_LOGON_FAILURE)
	}
	return ownerRefused
}

func checkWindowsPassword(blob uintptr, length uint32, owner *windows.SID) error {
	const unprotect = 1
	user, domain, password := make([]uint16, 514), make([]uint16, 514), make([]uint16, 514)
	defer clear(password)
	userLen, domainLen, passwordLen := uint32(len(user)), uint32(len(domain)), uint32(len(password))
	if ok, _, err := lockCredUnpack.Call(unprotect, blob, uintptr(length), uintptr(unsafe.Pointer(&user[0])), uintptr(unsafe.Pointer(&userLen)),
		uintptr(unsafe.Pointer(&domain[0])), uintptr(unsafe.Pointer(&domainLen)), uintptr(unsafe.Pointer(&password[0])), uintptr(unsafe.Pointer(&passwordLen))); ok == 0 {
		return err
	}
	var domainPart *uint16
	if name := windows.UTF16ToString(domain); name != "" {
		domainPart = &domain[0]
	} else if before, after, found := strings.Cut(windows.UTF16ToString(user), `\`); found {
		domainPart = windows.StringToUTF16Ptr(before)
		user = windows.StringToUTF16(after)
	}
	const logonNetwork, providerDefault = 3, 0
	var token windows.Token
	ok, _, err := lockLogonUser.Call(uintptr(unsafe.Pointer(&user[0])), uintptr(unsafe.Pointer(domainPart)), uintptr(unsafe.Pointer(&password[0])),
		logonNetwork, providerDefault, uintptr(unsafe.Pointer(&token)))
	if ok == 0 {
		return err
	}
	defer token.Close()
	// Another account of this PC must not open the window.
	signedIn, err := token.GetTokenUser()
	if err != nil {
		return err
	}
	if !signedIn.User.Sid.Equals(owner) {
		return windows.ERROR_LOGON_FAILURE
	}
	return nil
}
