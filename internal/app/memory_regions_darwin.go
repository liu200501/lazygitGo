package app

import (
	"os"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

// The fields read from macOS's struct vm_region_submap_info_64, as offsets in
// 32-bit words, and the tag its window buffers carry.
const (
	regionInfoCount    = 21
	regionUserTag      = 20 / 4
	regionSwappedOut   = 32 / 4
	regionDirtied      = 36 / 4
	regionIsSubmap     = 48 / 4
	regionReusable     = 64 / 4
	regionTagIOSurface = 88
)

var regionRecurse = sync.OnceValue(func() func(address, size *uint64, depth *uint32, info *[regionInfoCount]uint32) bool {
	lib, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return nil
	}
	symbol, err := purego.Dlsym(lib, "mach_vm_region_recurse")
	if err != nil {
		return nil
	}
	self, err := purego.Dlsym(lib, "mach_task_self_")
	if err != nil {
		return nil
	}
	task := **(**uint32)(unsafe.Pointer(&self))
	var call func(uint32, *uint64, *uint64, *uint32, unsafe.Pointer, *uint32) int32
	purego.RegisterFunc(&call, symbol)
	return func(address, size *uint64, depth *uint32, info *[regionInfoCount]uint32) bool {
		count := uint32(regionInfoCount)
		return call(task, address, size, depth, unsafe.Pointer(info), &count) == 0
	}
})

// heapMarker is allocated on the Go heap, to tell where the heap's regions are.
var heapMarker = new([64]byte)

// chargedRegions sums what the system counts against this process for the Go
// heap and for the window's buffers. Both are zero when it cannot be read.
func chargedRegions() (goHeap, windowBuffers uint64) {
	recurse := regionRecurse()
	if recurse == nil {
		return 0, 0
	}
	page := uint64(os.Getpagesize())
	// The heap's arenas sit together, far from everything the system maps.
	heapAt := uint64(uintptr(unsafe.Pointer(heapMarker))) >> 36
	var address, size uint64
	var depth uint32
	// The bound only guards against a walk that stops advancing.
	for range 1 << 20 {
		var info [regionInfoCount]uint32
		if !recurse(&address, &size, &depth, &info) {
			break
		}
		if info[regionIsSubmap] != 0 {
			depth++
			continue
		}
		pages := uint64(info[regionDirtied]) + uint64(info[regionSwappedOut])
		pages -= min(pages, uint64(info[regionReusable]))
		switch tag := info[regionUserTag]; {
		case tag == regionTagIOSurface:
			windowBuffers += pages * page
		case tag == 0 && address>>36 == heapAt:
			goHeap += pages * page
		}
		address += size
	}
	return goHeap, windowBuffers
}
