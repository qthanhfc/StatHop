package overview

import (
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

var amdADL = windows.NewLazySystemDLL("atiadlxx.dll")
var amdMalloc = windows.NewLazySystemDLL("msvcrt.dll").NewProc("malloc")

const adlAMDVendorID = 1002

var amdAllocCallback = sync.OnceValue(func() uintptr {
	return windows.NewCallbackCDecl(func(size uintptr) uintptr {
		p, _, _ := amdMalloc.Call(size)
		return p
	})
})

// These layouts follow the Windows structures in the AMD Display Library SDK.
type adlAdapterInfo struct {
	Size, Index               int32
	UDID                      [256]byte
	Bus, Device, Function     int32
	Vendor                    int32
	Name, DisplayName         [256]byte
	Present, Exists           int32
	DriverPath, DriverPathExt [256]byte
	PNPString                 [256]byte
	OSDisplayIndex            int32
}

type adlActivity struct {
	Size, EngineClock, MemoryClock, Voltage int32
	Activity, PerformanceLevel              int32
	BusSpeed, BusLanes, MaxBusLanes         int32
	Reserved                                int32
}

type adlTemperature struct{ Size, Millidegrees int32 }
type adlFanSpeed struct{ Size, SpeedType, RPM, Flags int32 }
type adlMemoryInfo struct {
	Bytes     int64
	Type      [256]byte
	Bandwidth int64
}

type adlSensor struct{ Supported, Value int32 }
type adlMetrics struct {
	Size    int32
	Sensors [256]adlSensor
}

func readAMDPhoneSensors() PhoneSensors {
	var out PhoneSensors
	create := amdADL.NewProc("ADL2_Main_Control_Create")
	destroy := amdADL.NewProc("ADL2_Main_Control_Destroy")
	count := amdADL.NewProc("ADL2_Adapter_NumberOfAdapters_Get")
	list := amdADL.NewProc("ADL2_Adapter_AdapterInfo_Get")
	for _, proc := range []*windows.LazyProc{create, destroy, count, list, amdMalloc} {
		if proc.Find() != nil {
			return out
		}
	}
	var context uintptr
	if rc, _, _ := create.Call(amdAllocCallback(), 0, uintptr(unsafe.Pointer(&context))); rc != 0 || context == 0 {
		return out
	}
	defer destroy.Call(context)
	var n int32
	if rc, _, _ := count.Call(context, uintptr(unsafe.Pointer(&n))); rc != 0 || n <= 0 || n > 64 {
		return out
	}
	var adapter adlAdapterInfo
	size := unsafe.Sizeof(adapter)
	adapters := make([]adlAdapterInfo, n)
	for i := range adapters {
		adapters[i].Size = int32(size)
	}
	if rc, _, _ := list.Call(context, uintptr(unsafe.Pointer(&adapters[0])), size*uintptr(n)); rc != 0 {
		return out
	}
	seen := make(map[[3]int32]bool)
	for _, adapter := range adapters {
		if adapter.Vendor != adlAMDVendorID || adapter.Index < 0 {
			continue
		}
		bus := [3]int32{adapter.Bus, adapter.Device, adapter.Function}
		if adapter.Bus >= 0 && seen[bus] {
			continue
		}
		reading := readAMDAdapter(context, uintptr(adapter.Index))
		if reading.GPU == nil && reading.Temperature == nil && reading.FanRPM == nil {
			continue
		}
		seen[bus] = true
		if (out.GPU == nil && out.Temperature == nil && out.FanRPM == nil) ||
			(reading.GPU != nil && (out.GPU == nil || *reading.GPU > *out.GPU)) {
			out = reading
		}
	}
	return out
}

func adlRead(name string, ctx, adapter uintptr, result unsafe.Pointer) bool {
	proc := amdADL.NewProc(name)
	if proc.Find() != nil {
		return false
	}
	rc, _, _ := proc.Call(ctx, adapter, uintptr(result))
	return rc == 0
}

func adlReadThermal(name string, ctx, adapter uintptr, result unsafe.Pointer) bool {
	proc := amdADL.NewProc(name)
	if proc.Find() != nil {
		return false
	}
	rc, _, _ := proc.Call(ctx, adapter, 0, uintptr(result))
	return rc == 0
}

func readAMDAdapter(ctx, adapter uintptr) PhoneSensors {
	var out PhoneSensors
	var metrics adlMetrics
	metrics.Size = int32(unsafe.Sizeof(metrics))
	if adlRead("ADL2_New_QueryPMLogData_Get", ctx, adapter, unsafe.Pointer(&metrics)) {
		const edgeTemperature, fanRPM, graphicsActivity = 8, 14, 19
		out.Temperature = adlMetric(metrics.Sensors[edgeTemperature], 1, 150)
		out.FanRPM = adlMetric(metrics.Sensors[fanRPM], 0, 30000)
		out.GPU = adlMetric(metrics.Sensors[graphicsActivity], 0, 100)
	}
	if out.GPU == nil {
		var activity adlActivity
		activity.Size = int32(unsafe.Sizeof(activity))
		if adlRead("ADL2_Overdrive5_CurrentActivity_Get", ctx, adapter, unsafe.Pointer(&activity)) {
			out.GPU = adlValue(activity.Activity, 0, 100)
		}
	}
	if out.Temperature == nil {
		var temperature adlTemperature
		temperature.Size = int32(unsafe.Sizeof(temperature))
		if adlReadThermal("ADL2_Overdrive5_Temperature_Get", ctx, adapter, unsafe.Pointer(&temperature)) &&
			temperature.Millidegrees > 0 && temperature.Millidegrees <= 150000 {
			degrees := float64(temperature.Millidegrees) / 1000
			out.Temperature = &degrees
		}
	}
	if out.FanRPM == nil {
		const rpm = 2
		var fan adlFanSpeed
		fan.Size, fan.SpeedType = int32(unsafe.Sizeof(fan)), rpm
		if adlReadThermal("ADL2_Overdrive5_FanSpeed_Get", ctx, adapter, unsafe.Pointer(&fan)) && fan.SpeedType == rpm {
			out.FanRPM = adlValue(fan.RPM, 0, 30000)
		}
	}
	if out.GPU != nil {
		var total adlMemoryInfo
		var usedMB int32
		if adlRead("ADL2_Adapter_MemoryInfo_Get", ctx, adapter, unsafe.Pointer(&total)) && total.Bytes > 0 &&
			adlRead("ADL2_Adapter_DedicatedVRAMUsage_Get", ctx, adapter, unsafe.Pointer(&usedMB)) && usedMB >= 0 {
			used := uint64(usedMB) << 20
			if used <= uint64(total.Bytes) {
				out.GPUMemory = &PhoneSpace{Used: used, Total: uint64(total.Bytes)}
			}
		}
	}
	return out
}

func adlMetric(sensor adlSensor, low, high int32) *float64 {
	if sensor.Supported == 0 {
		return nil
	}
	return adlValue(sensor.Value, low, high)
}

func adlValue(value, low, high int32) *float64 {
	if value < low || value > high {
		return nil
	}
	number := float64(value)
	return &number
}
