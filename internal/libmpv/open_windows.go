package libmpv

import (
	"syscall"
	"unsafe"
)

var (
	kernel          = syscall.NewLazyDLL("kernel32.dll")
	loadEx          = kernel.NewProc("LoadLibraryExW")
	moduleByAddress = kernel.NewProc("GetModuleHandleExW")
	moduleFilename  = kernel.NewProc("GetModuleFileNameW")
)

func openLibrary(path string) (uintptr, error) {
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	// Search the library's directory and the default safe DLL directories.
	h, _, e := loadEx.Call(uintptr(unsafe.Pointer(name)), 0, 0x100|0x1000)
	if h == 0 {
		return 0, e
	}
	return h, nil
}

func closeLibrary(h uintptr) { syscall.FreeLibrary(syscall.Handle(h)) }
func lookupSymbol(h uintptr, name string) (uintptr, error) {
	return syscall.GetProcAddress(syscall.Handle(h), name)
}

func libraryPath(addr uintptr) (string, error) {
	var h uintptr
	// FROM_ADDRESS | UNCHANGED_REFCOUNT. The loader owns the module.
	ok, _, e := moduleByAddress.Call(4|2, addr, uintptr(unsafe.Pointer(&h)))
	if ok == 0 {
		return "", e
	}
	buf := make([]uint16, 32768)
	n, _, e := moduleFilename.Call(h, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 || n >= uintptr(len(buf)) {
		return "", e
	}
	return syscall.UTF16ToString(buf[:n]), nil
}
