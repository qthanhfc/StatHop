package main

import (
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The system media session supplies only the title apps publish to Windows.
// ABI: Microsoft Windows.Media.Control and Windows.Foundation metadata.
var (
	mediaCOMBase        = windows.NewLazySystemDLL("combase.dll")
	mediaRoInitialize   = mediaCOMBase.NewProc("RoInitialize")
	mediaRoUninitialize = mediaCOMBase.NewProc("RoUninitialize")
	mediaRoGetFactory   = mediaCOMBase.NewProc("RoGetActivationFactory")
	mediaCreateString   = mediaCOMBase.NewProc("WindowsCreateString")
	mediaDeleteString   = mediaCOMBase.NewProc("WindowsDeleteString")
	mediaRawString      = mediaCOMBase.NewProc("WindowsGetStringRawBuffer")
	mediaManagerStatics = windows.GUID{Data1: 0x2050c4ee, Data2: 0x11a0, Data3: 0x57de, Data4: [8]byte{0xae, 0xd7, 0xc9, 0x7c, 0x70, 0x33, 0x82, 0x45}}
	mediaAsyncInfo      = windows.GUID{Data1: 0x36, Data4: [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
	mediaTitleCache     struct {
		sync.Mutex
		until time.Time
		track windowsMediaTrack
	}
)

const (
	mediaManagerClass      = "Windows.Media.Control.GlobalSystemMediaTransportControlsSessionManager"
	inspectableFirst       = 6
	managerRequestAsync    = inspectableFirst
	managerCurrentSession  = inspectableFirst
	sessionPropertiesAsync = inspectableFirst + 1
	sessionPlaybackInfo    = inspectableFirst + 3
	propertiesTitle        = inspectableFirst
	propertiesArtist       = inspectableFirst + 3
	playbackStatusSlot     = inspectableFirst + 1
	asyncStatusSlot        = inspectableFirst + 1
	asyncCancelSlot        = inspectableFirst + 3
	asyncResultsSlot       = inspectableFirst + 2
)

type windowsMediaTrack struct {
	Title, Artist, Playback string
	Source                  string
	Position, Duration      int64
	CanSeek                 bool
	HasPosition             bool
}

func windowsNowPlayingTitle() string { return windowsNowPlaying().Title }

func windowsNowPlaying() windowsMediaTrack {
	mediaTitleCache.Lock()
	defer mediaTitleCache.Unlock()
	if time.Now().Before(mediaTitleCache.until) {
		return mediaTitleCache.track
	}
	mediaTitleCache.track = readWindowsNowPlaying()
	mediaTitleCache.until = time.Now().Add(time.Second)
	return mediaTitleCache.track
}

func mediaGetObject(object unsafe.Pointer, slot uintptr) unsafe.Pointer {
	var result unsafe.Pointer
	hr, _, _ := syscall.SyscallN(comMethod(object, slot), uintptr(object), uintptr(unsafe.Pointer(&result)))
	if int32(hr) < 0 {
		return nil
	}
	return result
}

func waitMediaObject(operation unsafe.Pointer, deadline time.Time) unsafe.Pointer {
	if operation == nil {
		return nil
	}
	defer releaseCOM(operation)
	var info unsafe.Pointer
	hr, _, _ := syscall.SyscallN(comMethod(operation, 0), uintptr(operation), uintptr(unsafe.Pointer(&mediaAsyncInfo)), uintptr(unsafe.Pointer(&info)))
	if int32(hr) < 0 || info == nil {
		return nil
	}
	defer releaseCOM(info)
	for {
		var status int32
		hr, _, _ = syscall.SyscallN(comMethod(info, asyncStatusSlot), uintptr(info), uintptr(unsafe.Pointer(&status)))
		if int32(hr) < 0 {
			return nil
		}
		switch status {
		case 1:
			return mediaGetObject(operation, asyncResultsSlot) // Completed
		case 0: // Started
		default:
			return nil
		}
		if !time.Now().Before(deadline) {
			syscall.SyscallN(comMethod(info, asyncCancelSlot), uintptr(info))
			return nil
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func readWindowsNowPlaying() windowsMediaTrack {
	return readWindowsMedia("")
}

func mediaManager() unsafe.Pointer {
	name, err := windows.UTF16FromString(mediaManagerClass)
	if err != nil {
		return nil
	}
	var class uintptr
	hr, _, _ := mediaCreateString.Call(uintptr(unsafe.Pointer(&name[0])), uintptr(len(name)-1), uintptr(unsafe.Pointer(&class)))
	runtime.KeepAlive(name)
	if int32(hr) < 0 {
		return nil
	}
	defer mediaDeleteString.Call(class)
	var factory unsafe.Pointer
	hr, _, _ = mediaRoGetFactory.Call(class, uintptr(unsafe.Pointer(&mediaManagerStatics)), uintptr(unsafe.Pointer(&factory)))
	if int32(hr) < 0 || factory == nil {
		return nil
	}
	defer releaseCOM(factory)
	return waitMediaObject(mediaGetObject(factory, managerRequestAsync), time.Now().Add(450*time.Millisecond))
}

func mediaSession(manager unsafe.Pointer, source string) unsafe.Pointer {
	if source == "" {
		return mediaGetObject(manager, managerCurrentSession)
	}
	list := mediaGetObject(manager, 7)
	if list == nil {
		return nil
	}
	defer releaseCOM(list)
	var count uint32
	hr, _, _ := syscall.SyscallN(comMethod(list, 7), uintptr(list), uintptr(unsafe.Pointer(&count)))
	if int32(hr) < 0 {
		return nil
	}
	for i := uint32(0); i < count && i < 256; i++ {
		var item unsafe.Pointer
		hr, _, _ = syscall.SyscallN(comMethod(list, 6), uintptr(list), uintptr(i), uintptr(unsafe.Pointer(&item)))
		if int32(hr) < 0 || item == nil {
			continue
		}
		if mediaString(item, 6) == source {
			return item
		}
		releaseCOM(item)
	}
	return nil
}

func readWindowsMedia(source string) windowsMediaTrack {
	var track windowsMediaTrack
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hr, _, _ := mediaRoInitialize.Call(1) // RO_INIT_MULTITHREADED
	if int32(hr) < 0 {
		return track
	}
	defer mediaRoUninitialize.Call()
	deadline := time.Now().Add(450 * time.Millisecond)
	manager := mediaManager()
	if manager == nil {
		return track
	}
	defer releaseCOM(manager)
	session := mediaSession(manager, source)
	if session == nil {
		return track
	}
	defer releaseCOM(session)
	track.Source = mediaString(session, 6)
	playback := mediaGetObject(session, sessionPlaybackInfo)
	if playback == nil {
		return track
	}
	defer releaseCOM(playback)
	controls := mediaGetObject(playback, 6)
	if controls != nil {
		var enabled uint8
		status, _, _ := syscall.SyscallN(comMethod(controls, 20), uintptr(controls), uintptr(unsafe.Pointer(&enabled)))
		track.CanSeek = int32(status) >= 0 && enabled != 0
		releaseCOM(controls)
	}
	var status int32
	hr, _, _ = syscall.SyscallN(comMethod(playback, playbackStatusSlot), uintptr(playback), uintptr(unsafe.Pointer(&status)))
	if int32(hr) < 0 || (status != 4 && status != 5) {
		return track
	}
	timeline := mediaGetObject(session, 8)
	if timeline != nil {
		var end, position, updated int64
		h1, _, _ := syscall.SyscallN(comMethod(timeline, 7), uintptr(timeline), uintptr(unsafe.Pointer(&end)))
		h2, _, _ := syscall.SyscallN(comMethod(timeline, 10), uintptr(timeline), uintptr(unsafe.Pointer(&position)))
		h3, _, _ := syscall.SyscallN(comMethod(timeline, 11), uintptr(timeline), uintptr(unsafe.Pointer(&updated)))
		if int32(h1) >= 0 && end > 0 {
			track.Duration = end / 10000000
		}
		if int32(h2) >= 0 && position >= 0 {
			track.HasPosition = true
			track.Position = mediaTimelinePosition(position, updated, int32(h3) >= 0, status == 4, track.Duration, time.Now())
		}
		track.CanSeek = track.CanSeek && track.Duration > 0
		releaseCOM(timeline)
	} else {
		track.CanSeek = false
	}
	properties := waitMediaObject(mediaGetObject(session, sessionPropertiesAsync), deadline)
	if properties == nil {
		return track
	}
	defer releaseCOM(properties)
	track.Title = mediaString(properties, propertiesTitle)
	track.Artist = mediaString(properties, propertiesArtist)
	track.Playback = "playing"
	if status == 5 {
		track.Playback = "paused"
	}
	return track
}

func mediaTimelinePosition(position, updated int64, validUpdate, playing bool, duration int64, now time.Time) int64 {
	const ticksPerSecond = int64(10000000)
	const windowsEpochSeconds = int64(11644473600)
	seconds := position / ticksPerSecond
	if playing && validUpdate && updated > 0 {
		lastUpdate := time.Unix(updated/ticksPerSecond-windowsEpochSeconds, (updated%ticksPerSecond)*100)
		if elapsed := now.Sub(lastUpdate); elapsed > 0 && elapsed <= 24*time.Hour {
			seconds += int64(elapsed / time.Second)
		}
	}
	if duration > 0 && seconds > duration {
		return duration
	}
	return seconds
}

func mediaString(object unsafe.Pointer, slot uintptr) string {
	var value uintptr
	hr, _, _ := syscall.SyscallN(comMethod(object, slot), uintptr(object), uintptr(unsafe.Pointer(&value)))
	if int32(hr) < 0 || value == 0 {
		return ""
	}
	defer mediaDeleteString.Call(value)
	var length uint32
	raw, _, _ := mediaRawString.Call(value, uintptr(unsafe.Pointer(&length)))
	if raw == 0 || length == 0 {
		return ""
	}
	if length > 4096 {
		length = 4096
	}
	text := *(**uint16)(unsafe.Pointer(&raw)) // The HSTRING owns this buffer until the deferred delete.
	return windows.UTF16ToString(unsafe.Slice(text, int(length)))
}
