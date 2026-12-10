package mediakit

// traceArg is a trace argument that the recorder normalises to kind#n.
type traceArg struct {
	kind string
	v    uintptr
}

func ref(kind string, v uintptr) traceArg { return traceArg{kind, v} }

// traceGroup is a trace argument the recorder prints as name{a,b,...}, with
// its ref arguments normalised like top-level ones. It describes a C struct
// argument, such as an mpv_render_param.
type traceGroup struct {
	name string
	args []any
}

func group(name string, args ...any) traceGroup { return traceGroup{name, args} }
