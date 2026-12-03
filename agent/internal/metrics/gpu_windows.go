//go:build windows

package metrics

import (
	"fmt"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	nvidiaVendorID          = 0x10DE
	microsoftVendorID       = 0x1414
	dxgiAdapterFlagSoftware = 2

	pdhFmtDouble      = 0x00000200
	pdhFmtNoCap100    = 0x00008000
	pdhMoreData       = 0x800007D2
	pdhCStatusValid   = 0x00000000
	pdhCStatusNewData = 0x00000001

	nvmlSuccess        = 0
	nvmlTemperatureGPU = 0
)

var (
	dxgiDLL              = windows.NewLazySystemDLL("dxgi.dll")
	procCreateDXGIFact1  = dxgiDLL.NewProc("CreateDXGIFactory1")
	pdhDLL               = windows.NewLazySystemDLL("pdh.dll")
	procPdhOpenQueryW    = pdhDLL.NewProc("PdhOpenQueryW")
	procPdhAddEnglishW   = pdhDLL.NewProc("PdhAddEnglishCounterW")
	procPdhCollectQuery  = pdhDLL.NewProc("PdhCollectQueryData")
	procPdhGetArrayW     = pdhDLL.NewProc("PdhGetFormattedCounterArrayW")
	procPdhCloseQuery    = pdhDLL.NewProc("PdhCloseQuery")
	iidIDXGIFactory1GUID = windows.GUID{
		Data1: 0x770aae78,
		Data2: 0xf26f,
		Data3: 0x4dba,
		Data4: [8]byte{0xa8, 0x29, 0x25, 0x3c, 0x83, 0xd1, 0xb3, 0x87},
	}
)

type dxgiAdapterDesc1 struct {
	Description           [128]uint16
	VendorID              uint32
	DeviceID              uint32
	SubSysID              uint32
	Revision              uint32
	DedicatedVideoMemory  uintptr
	DedicatedSystemMemory uintptr
	SharedSystemMemory    uintptr
	AdapterLuidLowPart    uint32
	AdapterLuidHighPart   int32
	Flags                 uint32
}

type pdhFmtCounterValueItemW struct {
	SzName      *uint16
	CStatus     uint32
	_           uint32 // 8-byte alignment padding before float64 on amd64
	DoubleValue float64
}

type gpuAdapterInfo struct {
	Name        string
	VramTotalMB *int64
	LuidToken   string
	IsNvidia    bool
}

type gpuProbe struct {
	adapterLoaded bool
	adapter       *gpuAdapterInfo

	pdhQuery      uintptr
	pdhEngine     uintptr
	pdhVram       uintptr
	pdhHasBase    bool

	nvmlAttempted bool
	nvmlReady     bool
	nvmlDLL       *windows.LazyDLL
	nvmlDevice    uintptr
	nvmlGetTemp   *windows.LazyProc
	nvmlShutdown  *windows.LazyProc
}

func newGPUProbe() *gpuProbe {
	return &gpuProbe{}
}

func (g *gpuProbe) Reset() {
	g.pdhHasBase = false
}

func (g *gpuProbe) Read(onErr func(source string, err error)) *GPUMetrics {
	g.ensureAdapterInfo(onErr)

	usage, vramUsedMB, err := g.readPDHCounters()
	if err != nil {
		onErr("gpu_pdh", err)
		g.closePDH()
	}

	var tempC *float64
	if g.adapter != nil && g.adapter.IsNvidia {
		t, tErr := g.readNvidiaTemp()
		if tErr != nil {
			onErr("gpu_nvml", tErr)
		} else {
			tempC = t
		}
	}

	var namePtr *string
	var vramTotalMB *int64
	if g.adapter != nil {
		if g.adapter.Name != "" {
			n := g.adapter.Name
			namePtr = &n
		}
		vramTotalMB = g.adapter.VramTotalMB
	}

	if namePtr == nil && usage == nil && vramUsedMB == nil && vramTotalMB == nil && tempC == nil {
		return nil
	}

	return &GPUMetrics{
		Name:        namePtr,
		Usage:       usage,
		VramUsedMB:  vramUsedMB,
		VramTotalMB: vramTotalMB,
		TempC:       tempC,
	}
}

func (g *gpuProbe) Close() {
	g.closePDH()
	g.closeNVML()
}

func (g *gpuProbe) ensureAdapterInfo(onErr func(source string, err error)) {
	if g.adapterLoaded {
		return
	}
	g.adapterLoaded = true

	info, err := queryPrimaryAdapterViaDXGI()
	if err != nil {
		onErr("gpu_dxgi", err)
	}
	if info == nil {
		info = queryPrimaryAdapterViaRegistry()
	}
	g.adapter = info
}

func queryPrimaryAdapterViaDXGI() (*gpuAdapterInfo, error) {
	if err := dxgiDLL.Load(); err != nil {
		return nil, err
	}
	if err := procCreateDXGIFact1.Find(); err != nil {
		return nil, err
	}

	var factoryPtr uintptr
	iid := iidIDXGIFactory1GUID
	hr, _, _ := procCreateDXGIFact1.Call(
		uintptr(unsafe.Pointer(&iid)),
		uintptr(unsafe.Pointer(&factoryPtr)),
	)
	if hr != 0 || factoryPtr == 0 {
		return nil, fmt.Errorf("CreateDXGIFactory1 failed: 0x%x", hr)
	}
	defer comRelease(factoryPtr)

	// IDXGIFactory1::EnumAdapters1 is vtable slot 12
	enumAdapters1 := comVTableSlot(factoryPtr, 12)

	var best *gpuAdapterInfo
	for idx := uintptr(0); idx < 16; idx++ {
		var adapterPtr uintptr
		r, _, _ := syscall.SyscallN(enumAdapters1, factoryPtr, idx, uintptr(unsafe.Pointer(&adapterPtr)))
		if r != 0 || adapterPtr == 0 {
			break
		}

		// IDXGIAdapter1::GetDesc1 is vtable slot 10
		var desc dxgiAdapterDesc1
		getDesc1 := comVTableSlot(adapterPtr, 10)
		dr, _, _ := syscall.SyscallN(getDesc1, adapterPtr, uintptr(unsafe.Pointer(&desc)))
		comRelease(adapterPtr)
		if dr != 0 {
			continue
		}

		if (desc.Flags&dxgiAdapterFlagSoftware) != 0 || desc.VendorID == microsoftVendorID {
			continue
		}

		name := strings.TrimSpace(windows.UTF16ToString(desc.Description[:]))
		var totalMB *int64
		if desc.DedicatedVideoMemory > 0 {
			mb := int64(uint64(desc.DedicatedVideoMemory) / (1024 * 1024))
			totalMB = &mb
		}

		candidate := &gpuAdapterInfo{
			Name:        name,
			VramTotalMB: totalMB,
			LuidToken:   fmt.Sprintf("luid_0x%08X_0x%08X", uint32(desc.AdapterLuidHighPart), desc.AdapterLuidLowPart),
			IsNvidia:    desc.VendorID == nvidiaVendorID || strings.Contains(strings.ToUpper(name), "NVIDIA"),
		}

		if best == nil || ptrInt64Val(candidate.VramTotalMB) > ptrInt64Val(best.VramTotalMB) {
			best = candidate
		}
	}

	return best, nil
}

func comVTableSlot(objPtr uintptr, slot uintptr) uintptr {
	vtablePtr := *(*uintptr)(unsafe.Pointer(objPtr))
	return *(*uintptr)(unsafe.Pointer(vtablePtr + slot*unsafe.Sizeof(uintptr(0))))
}

func comRelease(objPtr uintptr) {
	if objPtr == 0 {
		return
	}
	releaseFn := comVTableSlot(objPtr, 2)
	_, _, _ = syscall.SyscallN(releaseFn, objPtr)
}

func queryPrimaryAdapterViaRegistry() *gpuAdapterInfo {
	const classKeyPath = `SYSTEM\CurrentControlSet\Control\Class\{4d36e968-e325-11ce-bfc1-08002be10318}`
	root, err := registry.OpenKey(registry.LOCAL_MACHINE, classKeyPath, registry.READ)
	if err != nil {
		return nil
	}
	defer root.Close()

	names, err := root.ReadSubKeyNames(-1)
	if err != nil {
		return nil
	}

	var best *gpuAdapterInfo
	for _, subName := range names {
		if len(subName) != 4 {
			continue
		}
		sub, err := registry.OpenKey(root, subName, registry.READ)
		if err != nil {
			continue
		}
		desc, _, _ := sub.GetStringValue("DriverDesc")
		desc = strings.TrimSpace(desc)
		var totalMB *int64
		if qw, _, qErr := sub.GetIntegerValue("HardwareInformation.qwMemorySize"); qErr == nil && qw > 0 {
			mb := int64(qw / (1024 * 1024))
			totalMB = &mb
		}
		sub.Close()

		if desc == "" || strings.Contains(strings.ToLower(desc), "basic display") {
			continue
		}
		candidate := &gpuAdapterInfo{
			Name:        desc,
			VramTotalMB: totalMB,
			IsNvidia:    strings.Contains(strings.ToUpper(desc), "NVIDIA"),
		}
		if best == nil || ptrInt64Val(candidate.VramTotalMB) > ptrInt64Val(best.VramTotalMB) {
			best = candidate
		}
	}
	return best
}

func (g *gpuProbe) ensurePDH() error {
	if g.pdhQuery != 0 {
		return nil
	}
	if err := pdhDLL.Load(); err != nil {
		return err
	}

	var q uintptr
	r, _, _ := procPdhOpenQueryW.Call(0, 0, uintptr(unsafe.Pointer(&q)))
	if r != 0 {
		return fmt.Errorf("PdhOpenQueryW failed: 0x%x", r)
	}
	g.pdhQuery = q

	enginePath, _ := windows.UTF16PtrFromString(`\GPU Engine(*engtype_3D)\Utilization Percentage`)
	var cEngine uintptr
	r1, _, _ := procPdhAddEnglishW.Call(g.pdhQuery, uintptr(unsafe.Pointer(enginePath)), 0, uintptr(unsafe.Pointer(&cEngine)))
	if r1 == 0 {
		g.pdhEngine = cEngine
	}

	vramPath, _ := windows.UTF16PtrFromString(`\GPU Adapter Memory(*)\Dedicated Usage`)
	var cVram uintptr
	r2, _, _ := procPdhAddEnglishW.Call(g.pdhQuery, uintptr(unsafe.Pointer(vramPath)), 0, uintptr(unsafe.Pointer(&cVram)))
	if r2 == 0 {
		g.pdhVram = cVram
	}

	if g.pdhEngine == 0 && g.pdhVram == 0 {
		g.closePDH()
		return fmt.Errorf("GPU PDH counters unavailable (engine=0x%x, vram=0x%x)", r1, r2)
	}
	return nil
}

func (g *gpuProbe) readPDHCounters() (usage *float64, vramUsedMB *int64, err error) {
	if err := g.ensurePDH(); err != nil {
		return nil, nil, err
	}

	r, _, _ := procPdhCollectQuery.Call(g.pdhQuery)
	if r != 0 {
		return nil, nil, fmt.Errorf("PdhCollectQueryData failed: 0x%x", r)
	}

	if !g.pdhHasBase {
		g.pdhHasBase = true
		if g.pdhVram != 0 {
			vramUsedMB = g.readVramUsedMB()
		}
		return nil, vramUsedMB, nil
	}

	luid := ""
	if g.adapter != nil {
		luid = g.adapter.LuidToken
	}

	if g.pdhEngine != 0 {
		samples := readPDHDoubleArray(g.pdhEngine)
		usage = AggregateGPU3DEngineUsage(samples, luid)
		if usage == nil && luid != "" {
			usage = AggregateGPU3DEngineUsage(samples, "")
		}
	}

	if g.pdhVram != 0 {
		vramUsedMB = g.readVramUsedMB()
	}

	return usage, vramUsedMB, nil
}

func (g *gpuProbe) readVramUsedMB() *int64 {
	samples := readPDHDoubleArray(g.pdhVram)
	luid := ""
	if g.adapter != nil {
		luid = strings.ToLower(g.adapter.LuidToken)
	}

	var matched bool
	var maxBytes float64
	if luid != "" {
		for _, s := range samples {
			if strings.Contains(strings.ToLower(s.InstanceName), luid) && s.Value >= 0 {
				if !matched || s.Value > maxBytes {
					maxBytes = s.Value
					matched = true
				}
			}
		}
	}
	if !matched {
		for _, s := range samples {
			if s.Value >= 0 {
				if !matched || s.Value > maxBytes {
					maxBytes = s.Value
					matched = true
				}
			}
		}
	}
	if !matched {
		return nil
	}
	mb := int64(maxBytes / (1024.0 * 1024.0))
	return &mb
}

func readPDHDoubleArray(counter uintptr) []GPUEngineSample {
	var bufSize uint32
	var itemCount uint32

	r, _, _ := procPdhGetArrayW.Call(
		counter,
		pdhFmtDouble|pdhFmtNoCap100,
		uintptr(unsafe.Pointer(&bufSize)),
		uintptr(unsafe.Pointer(&itemCount)),
		0,
	)
	if r != pdhMoreData || bufSize == 0 || itemCount == 0 {
		return nil
	}

	buf := make([]byte, bufSize)
	r, _, _ = procPdhGetArrayW.Call(
		counter,
		pdhFmtDouble|pdhFmtNoCap100,
		uintptr(unsafe.Pointer(&bufSize)),
		uintptr(unsafe.Pointer(&itemCount)),
		uintptr(unsafe.Pointer(&buf[0])),
	)
	if r != 0 {
		return nil
	}

	itemSize := unsafe.Sizeof(pdhFmtCounterValueItemW{})
	base := unsafe.Pointer(&buf[0])
	out := make([]GPUEngineSample, 0, itemCount)
	for i := uint32(0); i < itemCount; i++ {
		item := (*pdhFmtCounterValueItemW)(unsafe.Add(base, uintptr(i)*itemSize))
		if item.CStatus != pdhCStatusValid && item.CStatus != pdhCStatusNewData {
			continue
		}
		name := ""
		if item.SzName != nil {
			name = windows.UTF16PtrToString(item.SzName)
		}
		out = append(out, GPUEngineSample{
			InstanceName: name,
			Value:        item.DoubleValue,
		})
	}
	return out
}

func (g *gpuProbe) closePDH() {
	if g.pdhQuery != 0 {
		_, _, _ = procPdhCloseQuery.Call(g.pdhQuery)
		g.pdhQuery = 0
		g.pdhEngine = 0
		g.pdhVram = 0
		g.pdhHasBase = false
	}
}

func (g *gpuProbe) readNvidiaTemp() (*float64, error) {
	if !g.nvmlAttempted {
		g.nvmlAttempted = true
		g.initNVML()
	}
	if !g.nvmlReady || g.nvmlGetTemp == nil || g.nvmlDevice == 0 {
		return nil, nil
	}
	var temp uint32
	rc, _, _ := g.nvmlGetTemp.Call(g.nvmlDevice, nvmlTemperatureGPU, uintptr(unsafe.Pointer(&temp)))
	if rc != nvmlSuccess {
		return nil, fmt.Errorf("nvmlDeviceGetTemperature returned %d", rc)
	}
	v := round1(float64(temp))
	return &v, nil
}

func (g *gpuProbe) initNVML() {
	candidates := []*windows.LazyDLL{
		windows.NewLazySystemDLL("nvml.dll"),
		windows.NewLazyDLL(filepath.Join(`C:\Program Files`, "NVIDIA Corporation", "NVSMI", "nvml.dll")),
	}

	var loaded *windows.LazyDLL
	for _, dll := range candidates {
		if err := dll.Load(); err == nil {
			loaded = dll
			break
		}
	}
	if loaded == nil {
		return
	}

	initProc := loaded.NewProc("nvmlInit_v2")
	getHandleProc := loaded.NewProc("nvmlDeviceGetHandleByIndex_v2")
	getTempProc := loaded.NewProc("nvmlDeviceGetTemperature")
	shutdownProc := loaded.NewProc("nvmlShutdown")

	if initProc.Find() != nil || getHandleProc.Find() != nil || getTempProc.Find() != nil || shutdownProc.Find() != nil {
		return
	}

	if rc, _, _ := initProc.Call(); rc != nvmlSuccess {
		return
	}

	var device uintptr
	if rc, _, _ := getHandleProc.Call(0, uintptr(unsafe.Pointer(&device))); rc != nvmlSuccess || device == 0 {
		_, _, _ = shutdownProc.Call()
		return
	}

	g.nvmlDLL = loaded
	g.nvmlDevice = device
	g.nvmlGetTemp = getTempProc
	g.nvmlShutdown = shutdownProc
	g.nvmlReady = true
}

func (g *gpuProbe) closeNVML() {
	if g.nvmlReady && g.nvmlShutdown != nil {
		_, _, _ = g.nvmlShutdown.Call()
	}
	g.nvmlReady = false
	g.nvmlDevice = 0
	g.nvmlGetTemp = nil
	g.nvmlShutdown = nil
	g.nvmlDLL = nil
}

func ptrInt64Val(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}
