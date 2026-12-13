package angle

import (
	"syscall"
	"testing"
)

func TestMissingD3DEntryPoint(t *testing.T) {
	old := createDevice
	defer func() { createDevice = old }()
	createDevice = syscall.NewLazyDLL("kernel32.dll").NewProc("MissingD3D11CreateDeviceForTest")
	var s Surface
	if err := s.deviceInit(0); err == nil {
		t.Fatal("missing DLL entry point accepted")
	}
}
