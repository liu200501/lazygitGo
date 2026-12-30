package app

import (
	"sync"
	"syscall"
	"unsafe"
)

// separateVideoMemory says that graphicsDriverMemory is the graphics card's
// own, and no part of what the process holds of the computer's.
const separateVideoMemory = true

// The methods called, by their place in the vtables of IUnknown,
// IDXGIFactory1 and IDXGIAdapter3.
const (
	comQueryInterface    = 0
	comRelease           = 2
	dxgiEnumAdapters1    = 12
	dxgiQueryVideoMemory = 14
)

var (
	iidDXGIFactory1 = syscall.GUID{Data1: 0x770aae78, Data2: 0xf26f, Data3: 0x4dba, Data4: [8]byte{0xa8, 0x29, 0x25, 0x3c, 0x83, 0xd1, 0xb3, 0x87}}
	iidDXGIAdapter3 = syscall.GUID{Data1: 0x645967a4, Data2: 0x1392, Data3: 0x4310, Data4: [8]byte{0xa7, 0x98, 0x80, 0x53, 0xce, 0x3e, 0x93, 0xfd}}
)

func comCall(object uintptr, method int, args ...uintptr) (ok bool) {
	vtable := *(*uintptr)(*(*unsafe.Pointer)(unsafe.Pointer(&object)))
	address := *(*uintptr)(unsafe.Add(*(*unsafe.Pointer)(unsafe.Pointer(&vtable)), uintptr(method)*unsafe.Sizeof(object)))
	result, _, _ := syscall.SyscallN(address, append([]uintptr{object}, args...)...)
	return int32(uint32(result)) >= 0
}

// videoAdapters are the computer's graphics cards, as IDXGIAdapter3, kept for
// as long as the app runs. There are none before Windows 10.
var videoAdapters = sync.OnceValue(func() (adapters []uintptr) {
	create := syscall.NewLazyDLL("dxgi.dll").NewProc("CreateDXGIFactory1")
	if create.Find() != nil {
		return nil
	}
	var factory uintptr
	if result, _, _ := create.Call(uintptr(unsafe.Pointer(&iidDXGIFactory1)), uintptr(unsafe.Pointer(&factory))); int32(uint32(result)) < 0 {
		return nil
	}
	defer comCall(factory, comRelease)
	for i := uintptr(0); ; i++ {
		var adapter, versioned uintptr
		if !comCall(factory, dxgiEnumAdapters1, i, uintptr(unsafe.Pointer(&adapter))) {
			return adapters
		}
		if comCall(adapter, comQueryInterface, uintptr(unsafe.Pointer(&iidDXGIAdapter3)), uintptr(unsafe.Pointer(&versioned))) {
			adapters = append(adapters, versioned)
		}
		comCall(adapter, comRelease)
	}
})

// graphicsDriverMemory is what this process holds of the graphics cards'
// memory, which Task Manager calls dedicated GPU memory.
func graphicsDriverMemory() (held uint64) {
	for _, adapter := range videoAdapters() {
		// DXGI_QUERY_VIDEO_MEMORY_INFO
		var info struct{ budget, usage, reservable, reserved uint64 }
		if comCall(adapter, dxgiQueryVideoMemory, 0, 0, uintptr(unsafe.Pointer(&info))) {
			held += info.usage
		}
	}
	return held
}
