package testutil

import (
	"os"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"

	"github.com/Gumplefik/mediakit-go/internal/cv"
)

var (
	ioBindOnce        sync.Once
	ioSurfaceUseCount func(s uintptr) int32
	procPidRusage     func(pid int32, flavor int32, buf unsafe.Pointer) int32
)

func bindIO() {
	ioBindOnce.Do(func() {
		io, err := purego.Dlopen("/System/Library/Frameworks/IOSurface.framework/IOSurface", purego.RTLD_NOW)
		if err != nil {
			panic(err)
		}
		purego.RegisterLibFunc(&ioSurfaceUseCount, io, "IOSurfaceGetUseCount")
		sys, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_NOW)
		if err != nil {
			panic(err)
		}
		purego.RegisterLibFunc(&procPidRusage, sys, "proc_pid_rusage")
	})
}

// IOSurfaceUseCount returns IOSurfaceGetUseCount of pb's IOSurface, or -1 if
// pb has none.
func IOSurfaceUseCount(pb uintptr) int32 {
	bindIO()
	s := cv.PixelBufferGetIOSurface(pb)
	if s == 0 {
		return -1
	}
	return ioSurfaceUseCount(s)
}

// PhysFootprint returns the process's phys_footprint in bytes (what Activity
// Monitor shows as Memory), which includes IOSurface memory.
func PhysFootprint() uint64 {
	bindIO()
	// rusage_info_v2: uuid[16], then uint64 user_time, system_time,
	// pkg_idle_wkups, interrupt_wkups, pageins, wired_size, resident_size,
	// phys_footprint, ...
	var buf [64]uint64
	const rusageInfoV2 = 2
	if procPidRusage(int32(os.Getpid()), rusageInfoV2, unsafe.Pointer(&buf[0])) != 0 {
		return 0
	}
	return buf[2+7]
}
