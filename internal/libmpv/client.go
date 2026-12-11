package libmpv

import (
	"fmt"
	"runtime"
	"unsafe"
)

// Functions bound by bind. mpv_handle and render contexts are opaque pointers.
var (
	apiVersion           func() uint64
	mpvErrorString       func(code int32) uintptr
	mpvFree              func(p uintptr)
	mpvCreate            func() uintptr
	mpvInitialize        func(h uintptr) int32
	mpvTerminateDestroy  func(h uintptr)
	mpvSetOptionString   func(h uintptr, name, value string) int32
	mpvCommand           func(h uintptr, args unsafe.Pointer) int32
	mpvSetPropertyString func(h uintptr, name, value string) int32
	mpvGetPropertyString func(h uintptr, name string) uintptr
	mpvGetProperty       func(h uintptr, name string, format int32, data unsafe.Pointer) int32
	mpvObserveProperty   func(h uintptr, userdata uint64, name string, format int32) int32
	mpvWaitEvent         func(h uintptr, timeout float64) uintptr
	mpvWakeup            func(h uintptr)
)

// Format is an mpv_format value.
type Format int32

const (
	FormatNone   Format = 0
	FormatString Format = 1
	FormatFlag   Format = 3
	FormatInt64  Format = 4
	FormatDouble Format = 5
)

// EventID is an mpv_event_id value.
type EventID int32

const (
	EventNone            EventID = 0
	EventShutdown        EventID = 1
	EventStartFile       EventID = 6
	EventEndFile         EventID = 7
	EventFileLoaded      EventID = 8
	EventVideoReconfig   EventID = 17
	EventSeek            EventID = 20
	EventPlaybackRestart EventID = 21
	EventPropertyChange  EventID = 22
	EventQueueOverflow   EventID = 24
)

// Values of EndReason on EventEndFile.
const (
	EndFileEOF   = 0
	EndFileStop  = 2
	EndFileQuit  = 3
	EndFileError = 4
)

// Event is one decoded mpv_event. Name, Format, Available and the value
// fields are filled only for EventPropertyChange; EndReason and EndError only
// for EventEndFile.
//
// Available is false when mpv reports the property as unavailable (no data),
// which tells it apart from a real zero value. The value is in the field that
// matches Format: Flag, Int64, Double or String. For FormatInt64, Double also
// holds the value converted to float64, as before.
type Event struct {
	ID            EventID
	Error         int
	ReplyUserdata uint64
	Name          string
	Format        Format
	Available     bool
	Flag          bool
	Int64         int64
	Double        float64
	String        string
	EndReason     int
	EndError      int
}

// C layouts on 64-bit targets.
type cEvent struct {
	id            int32
	err           int32
	replyUserdata uint64
	data          unsafe.Pointer
}

type cEventProperty struct {
	name   *byte
	format int32
	data   unsafe.Pointer
}

type cEventEndFile struct {
	reason int32
	err    int32
}

// Handle is an mpv_handle.
type Handle uintptr

// ErrorString returns mpv's description of an error code.
func ErrorString(code int) string {
	if mpvErrorString == nil {
		return fmt.Sprintf("mpv error %d", code)
	}
	return goString(mpvErrorString(int32(code)))
}

func check(op string, code int32) error {
	if code >= 0 {
		return nil
	}
	return fmt.Errorf("mpv %s: %s (%d)", op, ErrorString(int(code)), code)
}

// Create makes a new, uninitialized mpv instance.
func Create() (Handle, error) {
	if err := Load(); err != nil {
		return 0, err
	}
	h := mpvCreate()
	if h == 0 {
		return 0, fmt.Errorf("mpv create: out of memory")
	}
	return Handle(h), nil
}

func (h Handle) SetOptionString(name, value string) error {
	return check("set option "+name, mpvSetOptionString(uintptr(h), name, value))
}

func (h Handle) Initialize() error {
	return check("initialize", mpvInitialize(uintptr(h)))
}

func (h Handle) Command(args ...string) error {
	argv := make([]*byte, len(args)+1)
	for i, a := range args {
		b := append([]byte(a), 0)
		argv[i] = &b[0]
	}
	code := mpvCommand(uintptr(h), unsafe.Pointer(&argv[0]))
	runtime.KeepAlive(argv)
	name := ""
	if len(args) > 0 {
		name = args[0]
	}
	return check("command "+name, code)
}

func (h Handle) SetPropertyString(name, value string) error {
	return check("set property "+name, mpvSetPropertyString(uintptr(h), name, value))
}

func (h Handle) GetPropertyString(name string) (string, error) {
	p := mpvGetPropertyString(uintptr(h), name)
	if p == 0 {
		return "", fmt.Errorf("mpv get property %s: unavailable", name)
	}
	defer mpvFree(p)
	return goString(p), nil
}

func (h Handle) GetDouble(name string) (float64, error) {
	var v float64
	err := check("get property "+name, mpvGetProperty(uintptr(h), name, int32(FormatDouble), unsafe.Pointer(&v)))
	return v, err
}

func (h Handle) GetFlag(name string) (bool, error) {
	var v int32
	err := check("get property "+name, mpvGetProperty(uintptr(h), name, int32(FormatFlag), unsafe.Pointer(&v)))
	return v != 0, err
}

func (h Handle) GetInt64(name string) (int64, error) {
	var v int64
	err := check("get property "+name, mpvGetProperty(uintptr(h), name, int32(FormatInt64), unsafe.Pointer(&v)))
	return v, err
}

// ObserveProperty asks for EventPropertyChange events tagged with id.
func (h Handle) ObserveProperty(id uint64, name string, format Format) error {
	return check("observe property "+name, mpvObserveProperty(uintptr(h), id, name, int32(format)))
}

// WaitEvent blocks up to timeout seconds for the next event. Call it from one
// goroutine at a time.
func (h Handle) WaitEvent(timeout float64) Event {
	p := toPointer(mpvWaitEvent(uintptr(h), timeout))
	return decodeEvent((*cEvent)(p))
}

// decodeEvent copies what Event holds out of an mpv_event.
func decodeEvent(c *cEvent) Event {
	ev := Event{ID: EventID(c.id), Error: int(c.err), ReplyUserdata: c.replyUserdata}
	switch ev.ID {
	case EventPropertyChange:
		if c.data == nil {
			break
		}
		prop := (*cEventProperty)(c.data)
		ev.Name = goString(uintptr(unsafe.Pointer(prop.name)))
		ev.Format = Format(prop.format)
		if prop.data == nil {
			break
		}
		ev.Available = true
		switch ev.Format {
		case FormatFlag:
			ev.Flag = *(*int32)(prop.data) != 0
		case FormatDouble:
			ev.Double = *(*float64)(prop.data)
		case FormatInt64:
			ev.Int64 = *(*int64)(prop.data)
			ev.Double = float64(ev.Int64)
		case FormatString:
			// data is a char**.
			ev.String = goString(uintptr(*(*unsafe.Pointer)(prop.data)))
		}
	case EventEndFile:
		if c.data != nil {
			end := (*cEventEndFile)(c.data)
			ev.EndReason = int(end.reason)
			ev.EndError = int(end.err)
		}
	}
	return ev
}

// Wakeup makes a blocked WaitEvent return.
func (h Handle) Wakeup() { mpvWakeup(uintptr(h)) }

// TerminateDestroy stops playback and frees the handle.
func (h Handle) TerminateDestroy() { mpvTerminateDestroy(uintptr(h)) }

// toPointer converts a C address to unsafe.Pointer without tripping vet.
func toPointer(addr uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&addr))
}

// goString copies a NUL-terminated C string.
func goString(p uintptr) string {
	if p == 0 {
		return ""
	}
	base := toPointer(p)
	n := 0
	for *(*byte)(unsafe.Add(base, n)) != 0 {
		n++
	}
	return string(unsafe.Slice((*byte)(base), n))
}
