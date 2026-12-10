package libmpv

import (
	"runtime"
	"unsafe"

	"github.com/ebitengine/purego"
)

var (
	mpvFreeNodeContents func(n unsafe.Pointer)
)

func bindRaw(lib uintptr) {
	purego.RegisterLibFunc(&mpvFreeNodeContents, lib, "mpv_free_node_contents")
}

// mpv_render_param_type values (render.h).
const (
	RenderParamInvalid            = 0
	RenderParamAPIType            = 1
	RenderParamOpenGLInitParams   = 2
	RenderParamOpenGLFBO          = 3
	RenderParamFlipY              = 4
	RenderParamX11Display         = 8
	RenderParamWLDisplay          = 9
	RenderParamBlockForTargetTime = 12
	RenderParamSWSize             = 17
	RenderParamSWFormat           = 18
	RenderParamSWStride           = 19
	RenderParamSWPointer          = 20
)

// RenderParam is mpv_render_param on 64-bit targets.
type RenderParam struct {
	Type int32
	Data unsafe.Pointer
}

// OpenGLInitParams is mpv_opengl_init_params.
type OpenGLInitParams struct{ GetProcAddress, GetProcAddressCtx uintptr }

// OpenGLFBO is mpv_opengl_fbo.
type OpenGLFBO struct{ FBO, W, H, InternalFormat int32 }

// RenderContextCreateRaw calls mpv_render_context_create and returns the raw
// status. params must be terminated by a RenderParamInvalid entry.
func (h Handle) RenderContextCreateRaw(params []RenderParam) (RenderContext, int32) {
	var ctx uintptr
	code := mpvRenderContextCreate(unsafe.Pointer(&ctx), uintptr(h), unsafe.Pointer(&params[0]))
	runtime.KeepAlive(params)
	return RenderContext(ctx), code
}

// RenderRaw calls mpv_render_context_render and returns the raw status.
func (r RenderContext) RenderRaw(params []RenderParam) int32 {
	code := mpvRenderRender(uintptr(r), unsafe.Pointer(&params[0]))
	runtime.KeepAlive(params)
	return code
}

// SetUpdateCallbackRaw calls mpv_render_context_set_update_callback.
func (r RenderContext) SetUpdateCallbackRaw(cb, ctx uintptr) {
	mpvRenderSetUpdateCallback(uintptr(r), cb, ctx)
}

// FreeRaw calls mpv_render_context_free only.
func (r RenderContext) FreeRaw() { mpvRenderFree(uintptr(r)) }

// SetOptionStringRaw is SetOptionString returning the raw status.
func (h Handle) SetOptionStringRaw(name, value string) int32 {
	return mpvSetOptionString(uintptr(h), name, value)
}

// SetPropertyStringRaw is SetPropertyString returning the raw status.
func (h Handle) SetPropertyStringRaw(name, value string) int32 {
	return mpvSetPropertyString(uintptr(h), name, value)
}

// mpv_format values for nodes.
const (
	FormatNode      Format = 6
	FormatNodeArray Format = 7
	FormatNodeMap   Format = 8
)

// Node is mpv_node. The leading zero-size field gives it 8-byte alignment.
type Node struct {
	_      [0]uint64
	U      [8]byte
	Format int32
	_      int32
}

// NodeList is mpv_node_list.
type NodeList struct {
	Num    int32
	_      int32
	Values *Node
	Keys   **byte
}

// Int64 returns the int64 member of the union.
func (n *Node) Int64() int64 { return *(*int64)(unsafe.Pointer(&n.U)) }

// String returns the C string member of the union ("" if null).
func (n *Node) String() string {
	p := *(*unsafe.Pointer)(unsafe.Pointer(&n.U))
	if p == nil {
		return ""
	}
	return goString(uintptr(p))
}

// List returns the node list member of the union (nil if null).
func (n *Node) List() *NodeList { return *(**NodeList)(unsafe.Pointer(&n.U)) }

// At returns the i-th value.
func (l *NodeList) At(i int) *Node {
	return (*Node)(unsafe.Add(unsafe.Pointer(l.Values), uintptr(i)*unsafe.Sizeof(Node{})))
}

// Key returns the i-th key of a map list.
func (l *NodeList) Key(i int) string {
	if l.Keys == nil {
		return ""
	}
	p := *(**byte)(unsafe.Add(unsafe.Pointer(l.Keys), uintptr(i)*unsafe.Sizeof(uintptr(0))))
	return goString(uintptr(unsafe.Pointer(p)))
}

// Lookup returns the value for key in a map list, or nil.
func (l *NodeList) Lookup(key string) *Node {
	for i := 0; i < int(l.Num); i++ {
		if l.Key(i) == key {
			return l.At(i)
		}
	}
	return nil
}

// GetPropertyNode calls mpv_get_property with MPV_FORMAT_NODE. On success the
// caller must release out with FreeNodeContents.
func (h Handle) GetPropertyNode(name string, out *Node) int32 {
	return mpvGetProperty(uintptr(h), name, int32(FormatNode), unsafe.Pointer(out))
}

// FreeNodeContents calls mpv_free_node_contents.
func FreeNodeContents(n *Node) { mpvFreeNodeContents(unsafe.Pointer(n)) }
