package main

import (
	"fmt"
	"syscall"
	"time"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

// Desktop Duplication gives the picture straight from the graphics card and
// tells when nothing changed. GDI needs 50 ms and more for that on some PCs.
// Everything here may fail at any time, for example while the resolution
// changes. The caller then uses GDI and tries again later.

var (
	dxgiCreateFactory = windows.NewLazySystemDLL("dxgi.dll").NewProc("CreateDXGIFactory1")
	d3dCreateDevice   = windows.NewLazySystemDLL("d3d11.dll").NewProc("D3D11CreateDevice")

	iidDXGIFactory1 = windows.GUID{Data1: 0x770aae78, Data2: 0xf26f, Data3: 0x4dba, Data4: [8]byte{0xa8, 0x29, 0x25, 0x3c, 0x83, 0xd1, 0xb3, 0x87}}
	iidDXGIOutput1  = windows.GUID{Data1: 0x00cddea8, Data2: 0x939b, Data3: 0x4b83, Data4: [8]byte{0xa3, 0x40, 0xa6, 0x85, 0x22, 0x66, 0x66, 0xcc}}
	iidD3DTexture2D = windows.GUID{Data1: 0x6f15aaf2, Data2: 0xd208, Data3: 0x4e89, Data4: [8]byte{0x9a, 0xb4, 0x48, 0x95, 0x35, 0xd3, 0x4f, 0x9c}}
)

// Positions of the used functions in the tables of their interfaces.
const (
	comQueryInterface       = 0
	comRelease              = 2
	dxgiAdapterEnumOutputs  = 7
	dxgiFactoryEnumAdapters = 12 // EnumAdapters1
	dxgiOutputGetDesc       = 7
	dxgiOutputDuplicate     = 22
	duplicationGetDesc      = 7
	duplicationAcquire      = 8
	duplicationRelease      = 14
	d3dDeviceCreateTexture  = 5
	d3dContextMap           = 14
	d3dContextUnmap         = 15
	d3dContextCopyResource  = 47
)

const (
	dxgiFormatBGRA   = 87
	dxgiErrorTimeout = 0x887a0027
)

type comError uint32

func (e comError) Error() string { return fmt.Sprintf("0x%08x", uint32(e)) }

type comObject struct{ functions *[64]uintptr }

// call keeps the arguments in place while Windows uses them, like Proc.Call.
//
//go:uintptrescapes
func (o *comObject) call(function int, arguments ...uintptr) error {
	result, _, _ := syscall.SyscallN(o.functions[function], append([]uintptr{uintptr(unsafe.Pointer(o))}, arguments...)...)
	if int32(result) < 0 {
		return comError(result)
	}
	return nil
}

func (o *comObject) release() {
	if o != nil {
		syscall.SyscallN(o.functions[comRelease], uintptr(unsafe.Pointer(o)))
	}
}

func (o *comObject) query(id *windows.GUID) (found *comObject, err error) {
	err = o.call(comQueryInterface, uintptr(unsafe.Pointer(id)), uintptr(unsafe.Pointer(&found)))
	return found, err
}

type dxgiOutputDesc struct {
	name     [32]uint16
	area     win.RECT
	attached int32
	rotation uint32
	monitor  uintptr
}

type dxgiDuplicationDesc struct {
	width, height              uint32
	refresh                    [2]uint32
	format, scanlines, scaling uint32
	rotation                   uint32
	inMemory                   int32
}

type dxgiFrameInfo struct {
	presented, mouseMoved      int64
	frames                     uint32
	coalesced, masked          int32
	pointer                    win.POINT
	pointerVisible             int32
	metadataSize, pointerShape uint32
}

type d3dTextureDesc struct {
	width, height, mips, layers, format, samples, quality uint32
	usage, bind, access, misc                             uint32
}

type d3dMapped struct {
	pixels          *byte
	pitch, layerGap uint32
}

// screenDuplication belongs to the thread that opened it.
type screenDuplication struct {
	area        win.RECT
	device      *comObject
	context     *comObject
	copy        *comObject // a texture that the processor can read
	duplication *comObject
	ready       bool // a complete picture has arrived
}

func openScreenDuplication(area win.RECT) (*screenDuplication, error) {
	adapter, output, err := findScreenOutput(area)
	if err != nil {
		return nil, err
	}
	defer adapter.release()
	defer output.release()
	d := &screenDuplication{area: area}
	if err := d.open(adapter); err != nil {
		d.close()
		return nil, err
	}
	if err := output.call(dxgiOutputDuplicate, uintptr(unsafe.Pointer(d.device)), uintptr(unsafe.Pointer(&d.duplication))); err != nil {
		d.close()
		return nil, fmt.Errorf("duplicate: %w", err)
	}
	var desc dxgiDuplicationDesc
	d.duplication.call(duplicationGetDesc, uintptr(unsafe.Pointer(&desc)))
	// A turned screen arrives unturned. GDI handles that case.
	if desc.rotation > 1 || desc.format != dxgiFormatBGRA || desc.width != uint32(area.Right-area.Left) || desc.height != uint32(area.Bottom-area.Top) {
		d.close()
		return nil, fmt.Errorf("picture %dx%d, format %d, rotation %d", desc.width, desc.height, desc.format, desc.rotation)
	}
	return d, nil
}

// findScreenOutput looks for the graphics card that shows this part of the desktop.
func findScreenOutput(area win.RECT) (adapter, output *comObject, err error) {
	for _, proc := range []*windows.LazyProc{dxgiCreateFactory, d3dCreateDevice} {
		if err := proc.Find(); err != nil {
			return nil, nil, err
		}
	}
	var factory *comObject
	if result, _, _ := dxgiCreateFactory.Call(uintptr(unsafe.Pointer(&iidDXGIFactory1)), uintptr(unsafe.Pointer(&factory))); int32(result) < 0 {
		return nil, nil, fmt.Errorf("factory: %w", comError(result))
	}
	defer factory.release()
	for a := uintptr(0); ; a++ {
		var adapter *comObject
		if factory.call(dxgiFactoryEnumAdapters, a, uintptr(unsafe.Pointer(&adapter))) != nil {
			return nil, nil, fmt.Errorf("no graphics card shows this screen")
		}
		for o := uintptr(0); ; o++ {
			var plain *comObject
			if adapter.call(dxgiAdapterEnumOutputs, o, uintptr(unsafe.Pointer(&plain))) != nil {
				break
			}
			var desc dxgiOutputDesc
			err := plain.call(dxgiOutputGetDesc, uintptr(unsafe.Pointer(&desc)))
			if err != nil || desc.attached == 0 || desc.area != area {
				plain.release()
				continue
			}
			output, err := plain.query(&iidDXGIOutput1)
			plain.release()
			if err != nil {
				adapter.release()
				return nil, nil, fmt.Errorf("output: %w", err)
			}
			return adapter, output, nil
		}
		adapter.release()
	}
}

func (d *screenDuplication) open(adapter *comObject) error {
	const sdkVersion = 7
	var level uint32
	result, _, _ := d3dCreateDevice.Call(uintptr(unsafe.Pointer(adapter)), 0, 0, 0, 0, 0, sdkVersion,
		uintptr(unsafe.Pointer(&d.device)), uintptr(unsafe.Pointer(&level)), uintptr(unsafe.Pointer(&d.context)))
	if int32(result) < 0 {
		return fmt.Errorf("device: %w", comError(result))
	}
	const staging, read = 3, 0x20000
	desc := d3dTextureDesc{width: uint32(d.area.Right - d.area.Left), height: uint32(d.area.Bottom - d.area.Top),
		mips: 1, layers: 1, format: dxgiFormatBGRA, samples: 1, usage: staging, access: read}
	if err := d.device.call(d3dDeviceCreateTexture, uintptr(unsafe.Pointer(&desc)), 0, uintptr(unsafe.Pointer(&d.copy))); err != nil {
		return fmt.Errorf("texture: %w", err)
	}
	return nil
}

// update brings pixels up to date. It reports false while Windows has not sent
// a picture yet. After an error the duplication is useless.
func (d *screenDuplication) update(pixels []byte) (bool, error) {
	var info dxgiFrameInfo
	var resource *comObject
	err := d.duplication.call(duplicationAcquire, 0, uintptr(unsafe.Pointer(&info)), uintptr(unsafe.Pointer(&resource)))
	if err == comError(dxgiErrorTimeout) {
		return d.ready, nil // Nothing changed.
	} else if err != nil {
		return false, fmt.Errorf("frame: %w", err)
	}
	if info.presented != 0 { // Otherwise only the mouse moved.
		if err = d.read(resource, pixels); err == nil {
			d.ready = true
		}
	}
	resource.release()
	if released := d.duplication.call(duplicationRelease); err == nil && released != nil {
		err = fmt.Errorf("release: %w", released)
	}
	return d.ready && err == nil, err
}

func (d *screenDuplication) read(resource *comObject, pixels []byte) error {
	if resource == nil {
		return fmt.Errorf("no picture")
	}
	texture, err := resource.query(&iidD3DTexture2D)
	if err != nil {
		return fmt.Errorf("picture: %w", err)
	}
	defer texture.release()
	d.context.call(d3dContextCopyResource, uintptr(unsafe.Pointer(d.copy)), uintptr(unsafe.Pointer(texture)))
	const read = 1
	var mapped d3dMapped
	if err := d.context.call(d3dContextMap, uintptr(unsafe.Pointer(d.copy)), 0, read, 0, uintptr(unsafe.Pointer(&mapped))); err != nil {
		return fmt.Errorf("read: %w", err)
	}
	defer d.context.call(d3dContextUnmap, uintptr(unsafe.Pointer(d.copy)), 0)
	row, height := int(d.area.Right-d.area.Left)*4, int(d.area.Bottom-d.area.Top)
	if mapped.pixels == nil || int(mapped.pitch) < row || len(pixels) < row*height {
		return fmt.Errorf("a row has %d bytes", mapped.pitch)
	}
	source := unsafe.Slice(mapped.pixels, int(mapped.pitch)*(height-1)+row)
	for y := range height {
		copy(pixels[y*row:][:row], source[y*int(mapped.pitch):])
	}
	return nil
}

func (d *screenDuplication) close() {
	for _, object := range []*comObject{d.duplication, d.copy, d.context, d.device} {
		object.release()
	}
	*d = screenDuplication{}
}

// screenDuplicator opens and reopens the duplication as needed.
type screenDuplicator struct {
	current *screenDuplication
	retry   time.Time
	failed  int // times in a row, so a PC that cannot do it is not asked often
	open    func(win.RECT) (*screenDuplication, error)
	problem error // the latest one, for the log
}

const duplicationRetry = 500 * time.Millisecond

func (d *screenDuplicator) wait(problem error) {
	d.problem, d.retry = problem, time.Now().Add(duplicationRetry<<min(d.failed, 6))
	d.failed++
}

// update reports whether pixels now show the screen.
func (d *screenDuplicator) update(area win.RECT, pixels []byte) bool {
	if d.current != nil && d.current.area != area {
		d.close()
	}
	if d.current == nil {
		if time.Now().Before(d.retry) {
			return false
		}
		open := d.open
		if open == nil {
			open = openScreenDuplication
		}
		current, err := open(area)
		if err != nil {
			d.wait(err)
			return false
		}
		d.current = current
	}
	ok, err := d.current.update(pixels)
	if err != nil {
		// Usually the resolution or the desktop changed. Try again soon.
		d.close()
		d.wait(err)
	}
	if ok {
		d.failed, d.problem = 0, nil
	}
	return ok
}

func (d *screenDuplicator) close() {
	if d.current != nil {
		d.current.close()
		d.current = nil
	}
}
