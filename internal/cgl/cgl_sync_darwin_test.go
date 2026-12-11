//go:build darwin

package cgl

import (
	"runtime"
	"testing"
)

func TestFenceAndRenderers(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := LoadSync(); err != nil {
		t.Fatal(err)
	}
	attrs := pixelFormatAttributes()
	var pix uintptr
	var npix int32
	if code := ChoosePixelFormat(&attrs[0], &pix, &npix); code != 0 || pix == 0 {
		t.Fatalf("no pixel format: %d", code)
	}
	defer ReleasePixelFormat(pix)
	var nvs int32
	if e := DescribePixelFormat(pix, 0, PFAVirtualScreenCount, &nvs); e != 0 || nvs < 1 {
		t.Fatalf("virtual screens: err %d n %d", e, nvs)
	}
	var ctx uintptr
	if code := CreateContext(pix, 0, &ctx); code != 0 {
		t.Fatal(code)
	}
	defer ReleaseContext(ctx)
	SetCurrentContext(ctx)
	defer SetCurrentContext(0)

	if GetString(RENDERER) == "" {
		t.Error("GL_RENDERER is empty")
	}
	var vs, rid int32
	if e := GetVirtualScreen(ctx, &vs); e != 0 {
		t.Errorf("CGLGetVirtualScreen = %d", e)
	}
	if e := GetParameter(ctx, CPCurrentRendererID, &rid); e != 0 || rid == 0 {
		t.Errorf("current renderer: err %d id %#x", e, rid)
	}
	var want int32
	DescribePixelFormat(pix, vs, PFARendererID, &want)
	if rid&RendererIDMatchingMask != want&RendererIDMatchingMask {
		t.Errorf("current renderer %#x, virtual screen %d has %#x", rid, vs, want)
	}

	var info uintptr
	var n int32
	if e := QueryRendererInfo(0xFFFFFFFF, &info, &n); e != 0 || n < 1 {
		t.Fatalf("CGLQueryRendererInfo: err %d n %d", e, n)
	}
	defer DestroyRendererInfo(info)
	found := false
	for i := int32(0); i < n; i++ {
		var id, acc int32
		DescribeRenderer(info, i, RPRendererID, &id)
		DescribeRenderer(info, i, RPAccelerated, &acc)
		if id&RendererIDMatchingMask == rid&RendererIDMatchingMask {
			found = true
			if acc == 0 {
				t.Error("current renderer is not accelerated")
			}
		}
	}
	if !found {
		t.Errorf("current renderer %#x not in CGLQueryRendererInfo", rid)
	}

	s := FenceSync(SYNC_GPU_COMMANDS_COMPLETE, 0)
	if s == 0 {
		t.Fatal("glFenceSync returned 0")
	}
	if r := ClientWaitSync(s, SYNC_FLUSH_COMMANDS_BIT, 1_000_000_000); r != ALREADY_SIGNALED && r != CONDITION_SATISFIED {
		t.Errorf("glClientWaitSync = %#x", r)
	}
	DeleteSync(s)
}
