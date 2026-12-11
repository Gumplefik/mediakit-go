package libmpv

import (
	"errors"
	"testing"
	"time"
	"unsafe"
)

func TestRawLayouts(t *testing.T) {
	if s := unsafe.Sizeof(RenderParam{}); s != 16 {
		t.Fatalf("RenderParam size %d", s)
	}
	if o := unsafe.Offsetof(RenderParam{}.Data); o != 8 {
		t.Fatalf("RenderParam.Data offset %d", o)
	}
	if s := unsafe.Sizeof(Node{}); s != 16 {
		t.Fatalf("Node size %d", s)
	}
	if o := unsafe.Offsetof(Node{}.Format); o != 8 {
		t.Fatalf("Node.Format offset %d", o)
	}
	if s := unsafe.Sizeof(NodeList{}); s != 24 {
		t.Fatalf("NodeList size %d", s)
	}
	if o := unsafe.Offsetof(NodeList{}.Values); o != 8 {
		t.Fatalf("NodeList.Values offset %d", o)
	}
	if o := unsafe.Offsetof(NodeList{}.Keys); o != 16 {
		t.Fatalf("NodeList.Keys offset %d", o)
	}
}

func TestRenderParamConstants(t *testing.T) {
	for _, c := range []struct {
		name      string
		got, want int
	}{
		{"MPV_RENDER_PARAM_INVALID", RenderParamInvalid, 0},
		{"MPV_RENDER_PARAM_API_TYPE", RenderParamAPIType, 1},
		{"MPV_RENDER_PARAM_OPENGL_INIT_PARAMS", RenderParamOpenGLInitParams, 2},
		{"MPV_RENDER_PARAM_OPENGL_FBO", RenderParamOpenGLFBO, 3},
		{"MPV_RENDER_PARAM_FLIP_Y", RenderParamFlipY, 4},
		{"MPV_RENDER_PARAM_X11_DISPLAY", RenderParamX11Display, 8},
		{"MPV_RENDER_PARAM_WL_DISPLAY", RenderParamWLDisplay, 9},
		{"MPV_RENDER_PARAM_BLOCK_FOR_TARGET_TIME", RenderParamBlockForTargetTime, 12},
		{"MPV_RENDER_PARAM_SW_SIZE", RenderParamSWSize, 17},
		{"MPV_RENDER_PARAM_SW_FORMAT", RenderParamSWFormat, 18},
		{"MPV_RENDER_PARAM_SW_STRIDE", RenderParamSWStride, 19},
		{"MPV_RENDER_PARAM_SW_POINTER", RenderParamSWPointer, 20},
		{"MPV_FORMAT_STRING", int(FormatString), 1},
		{"MPV_FORMAT_INT64", int(FormatInt64), 4},
		{"MPV_FORMAT_NODE", int(FormatNode), 6},
		{"MPV_FORMAT_NODE_ARRAY", int(FormatNodeArray), 7},
		{"MPV_FORMAT_NODE_MAP", int(FormatNodeMap), 8},
	} {
		if c.got != c.want {
			t.Errorf("%s = %d, want %d", c.name, c.got, c.want)
		}
	}
}

func newVOLibmpv(t *testing.T) Handle {
	t.Helper()
	if err := Load(); errors.Is(err, ErrNotFound) {
		t.Skipf("libmpv not installed: %v", err)
	} else if err != nil {
		t.Fatalf("libmpv is installed but could not be loaded: %v", err)
	}
	h, err := Create()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.TerminateDestroy)
	for _, kv := range [][2]string{{"vo", "libmpv"}, {"ao", "null"}, {"terminal", "no"}} {
		if c := h.SetOptionStringRaw(kv[0], kv[1]); c != 0 {
			t.Fatalf("set option %s = %d", kv[0], c)
		}
	}
	if err := h.Initialize(); err != nil {
		t.Fatal(err)
	}
	return h
}

func TestDecoderListNode(t *testing.T) {
	h := newVOLibmpv(t)
	var n Node
	if c := h.GetPropertyNode("decoder-list", &n); c < 0 {
		t.Fatalf("get decoder-list = %d", c)
	}
	defer FreeNodeContents(&n)
	if Format(n.Format) != FormatNodeArray {
		t.Fatalf("format = %d", n.Format)
	}
	l := n.List()
	found := false
	for i := 0; i < int(l.Num); i++ {
		e := l.At(i)
		if Format(e.Format) != FormatNodeMap {
			t.Fatalf("element %d format %d", i, e.Format)
		}
		if c := e.List().Lookup("codec"); c != nil && c.String() == "h264" {
			found = true
		}
	}
	if !found {
		t.Fatal("no h264 in decoder-list")
	}
	var bad Node
	if c := h.GetPropertyNode("no-such-property", &bad); c >= 0 {
		t.Fatalf("unknown property status %d", c)
	}
	if c := h.SetPropertyStringRaw("no-such-property", "x"); c >= 0 {
		t.Fatalf("set unknown property status %d", c)
	}
}

func TestRawSWRender(t *testing.T) {
	h := newVOLibmpv(t)
	api := append([]byte("sw"), 0)
	r, code := h.RenderContextCreateRaw([]RenderParam{
		{Type: RenderParamAPIType, Data: unsafe.Pointer(&api[0])},
		{},
	})
	if code != 0 {
		t.Fatalf("create = %d", code)
	}
	defer r.FreeRaw()
	r.SetUpdateCallbackRaw(0, 0)
	if err := h.Command("loadfile", "../../testdata/rgb.mp4"); err != nil {
		t.Fatal(err)
	}
	const w, hh = 64, 48
	buf := make([]byte, w*hh*4)
	size := [2]int32{w, hh}
	format := append([]byte("bgr0"), 0)
	stride := uintptr(w * 4)
	params := []RenderParam{
		{Type: RenderParamSWSize, Data: unsafe.Pointer(&size[0])},
		{Type: RenderParamSWFormat, Data: unsafe.Pointer(&format[0])},
		{Type: RenderParamSWStride, Data: unsafe.Pointer(&stride)},
		{Type: RenderParamSWPointer, Data: unsafe.Pointer(&buf[0])},
		{},
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if r.Update()&UpdateFrame != 0 && r.RenderRaw(params) >= 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("RenderRaw never succeeded")
}
