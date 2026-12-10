//go:build darwin

package cgl

import (
	"runtime"
	"testing"
)

// R§2.1 / OpenGLHelpers.swift:7-18.
func pixelFormatAttributes() []int32 {
	return []int32{
		PFAOpenGLProfile, OGLPVersion_3_2_Core,
		PFAAccelerated,
		PFADoubleBuffer,
		PFAColorSize, 64,
		PFAColorFloat,
		PFABackingStore,
		PFAAllowOfflineRenderers,
		PFASupportsAutomaticGraphicsSwitching,
		0,
	}
}

func TestContextAndFramebuffer(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := Load(); err != nil {
		t.Fatal(err)
	}
	attrs := pixelFormatAttributes()
	var pix uintptr
	var npix int32
	if code := ChoosePixelFormat(&attrs[0], &pix, &npix); code != 0 || pix == 0 {
		t.Fatalf("no pixel format: %d %s", code, ErrorString(code))
	}
	defer ReleasePixelFormat(pix)
	var ctx uintptr
	if code := CreateContext(pix, 0, &ctx); code != 0 || ctx == 0 {
		t.Fatalf("CreateContext: %d %s", code, ErrorString(code))
	}
	defer ReleaseContext(ctx)
	defer SetCurrentContext(0)
	if code := SetCurrentContext(ctx); code != 0 {
		t.Fatalf("SetCurrentContext: %d", code)
	}
	if GetCurrentContext() != ctx {
		t.Fatal("GetCurrentContext differs")
	}
	var fbo, rb uint32
	GenFramebuffers(1, &fbo)
	GenRenderbuffers(1, &rb)
	if fbo == 0 || rb == 0 {
		t.Fatalf("names: fbo %d rb %d", fbo, rb)
	}
	BindRenderbuffer(RENDERBUFFER, rb)
	RenderbufferStorage(RENDERBUFFER, DEPTH24_STENCIL8, 64, 48)
	BindFramebuffer(FRAMEBUFFER, fbo)
	FramebufferRenderbuffer(FRAMEBUFFER, DEPTH_ATTACHMENT, RENDERBUFFER, rb)
	Viewport(0, 0, 64, 48)
	Flush()
	if e := GetError(); e != 0 {
		t.Fatalf("glGetError = %#x", e)
	}
	if s := CheckFramebufferStatus(FRAMEBUFFER); s == 0 {
		t.Fatal("CheckFramebufferStatus returned 0")
	}
	BindFramebuffer(FRAMEBUFFER, 0)
	DeleteFramebuffers(1, &fbo)
	DeleteRenderbuffers(1, &rb)
}

func TestErrorString(t *testing.T) {
	if err := Load(); err != nil {
		t.Fatal(err)
	}
	if ErrorString(10000) == "" {
		t.Fatal("empty error string")
	}
}
