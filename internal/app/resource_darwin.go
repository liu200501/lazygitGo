package app

import (
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

// The offsets, in 64-bit words, of the fields read from macOS's struct
// task_vm_info, and the struct's size in 32-bit words.
const (
	taskVMInfo                = 22
	taskVMInfoCount           = 93
	vmInfoFootprint           = 144 / 8
	vmInfoGraphics            = 272 / 8
	vmInfoGraphicsCompressed  = 280 / 8
	taskVMInfoCountToGraphics = (280 + 8) / 4
)

var taskVMInfoCall = sync.OnceValue(func() func(*[(taskVMInfoCount + 1) / 2]uint64, *uint32) bool {
	lib, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return nil
	}
	symbol, err := purego.Dlsym(lib, "task_info")
	if err != nil {
		return nil
	}
	self, err := purego.Dlsym(lib, "mach_task_self_")
	if err != nil {
		return nil
	}
	task := **(**uint32)(unsafe.Pointer(&self))
	var call func(uint32, uint32, unsafe.Pointer, *uint32) int32
	purego.RegisterFunc(&call, symbol)
	return func(info *[(taskVMInfoCount + 1) / 2]uint64, count *uint32) bool {
		return call(task, taskVMInfo, unsafe.Pointer(info), count) == 0
	}
})

// selfMemory reads this process's physical footprint and the part of it the
// graphics driver holds, in one measurement. Both are zero when the system does
// not answer.
func selfMemory() (footprint, graphics uint64) {
	read := taskVMInfoCall()
	if read == nil {
		return 0, 0
	}
	var info [(taskVMInfoCount + 1) / 2]uint64
	count := uint32(taskVMInfoCount)
	if !read(&info, &count) {
		return 0, 0
	}
	footprint = info[vmInfoFootprint]
	if count >= taskVMInfoCountToGraphics {
		graphics = info[vmInfoGraphics] + info[vmInfoGraphicsCompressed]
	}
	return footprint, min(graphics, footprint)
}

// privateMemoryOfSelf is this process's physical footprint without the graphics
// driver's part. Apple's driver holds about 100 MB for any window that is
// drawing, however little it draws, so that part is shown apart rather than
// counted as the app's. It is zero when the system does not answer.
func privateMemoryOfSelf() uint64 {
	footprint, graphics := selfMemory()
	return footprint - graphics
}

const separateVideoMemory = false

// graphicsDriverMemory is what privateMemoryOfSelf leaves out.
func graphicsDriverMemory() uint64 {
	_, graphics := selfMemory()
	return graphics
}

// rusageInfo is struct rusage_info_v0. Its times are in the units of
// mach_timebase_info.
type rusageInfo struct {
	uuid                                     [16]byte
	user, system                             uint64
	idleWakeups, interruptWakeups, pageins   uint64
	wired, resident, footprint, start, ended uint64
}

var processUseCall = sync.OnceValue(func() func(int) (processUse, bool) {
	lib, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return nil
	}
	usage, err := purego.Dlsym(lib, "proc_pid_rusage")
	if err != nil {
		return nil
	}
	timebase, err := purego.Dlsym(lib, "mach_timebase_info")
	if err != nil {
		return nil
	}
	var readTimebase func(*[2]uint32) int32
	purego.RegisterFunc(&readTimebase, timebase)
	var units [2]uint32
	if readTimebase(&units) != 0 || units[1] == 0 {
		return nil
	}
	second := 1e9 * float64(units[1]) / float64(units[0])
	var read func(pid, flavor int32, info *rusageInfo) int32
	purego.RegisterFunc(&read, usage)
	return func(pid int) (processUse, bool) {
		var info rusageInfo
		if read(int32(pid), 0, &info) != 0 {
			return processUse{}, false
		}
		return processUse{cpuSeconds: float64(info.user+info.system) / second, memory: info.footprint}, true
	}
})

// readProcessUse is what Activity Monitor shows of a process. The system does
// not tell of another user's, as of one started with sudo.
func readProcessUse(pid int) (processUse, bool) {
	read := processUseCall()
	if read == nil {
		return processUse{}, false
	}
	return read(pid)
}
