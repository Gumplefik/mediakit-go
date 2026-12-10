package trace

// RefArg is a trace argument that the recorder normalises to kind#n.
type RefArg struct {
	kind string
	v    uintptr
}

func Ref(kind string, v uintptr) RefArg { return RefArg{kind, v} }

// GroupArg is a trace argument the recorder prints as name{a,b,...}, with
// its ref arguments normalised like top-level ones. It describes a C struct
// argument, such as an mpv_render_param.
type GroupArg struct {
	name string
	args []any
}

func Group(name string, args ...any) GroupArg { return GroupArg{name, args} }
