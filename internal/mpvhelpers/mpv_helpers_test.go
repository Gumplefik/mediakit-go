package mpvhelpers

import (
	"bytes"
	"errors"
	"log"
	"runtime"
	"strings"
	"testing"
	"unsafe"

	"github.com/Gumplefik/mediakit-go/internal/libmpv"
)

type testEntry struct {
	key    string
	format libmpv.Format
	value  int64
}

// buildNodeList hand-builds an mpv_node_list map. The returned keepalive must
// outlive the list because the C-style pointers are invisible to the GC.
func buildNodeList(entries []testEntry) (*libmpv.NodeList, any) {
	values := make([]libmpv.Node, len(entries))
	keyPtrs := make([]*byte, len(entries))
	keyBufs := make([][]byte, len(entries))
	for i, e := range entries {
		keyBufs[i] = append([]byte(e.key), 0)
		keyPtrs[i] = &keyBufs[i][0]
		values[i].Format = int32(e.format)
		*(*int64)(unsafe.Pointer(&values[i].U)) = e.value
	}
	list := &libmpv.NodeList{Num: int32(len(entries))}
	if len(entries) > 0 {
		list.Values = &values[0]
		list.Keys = &keyPtrs[0]
	}
	return list, []any{values, keyPtrs, keyBufs}
}

func TestMPVVideoOutParamsFromNodeList(t *testing.T) {
	list, keep := buildNodeList([]testEntry{
		{"dw", libmpv.FormatInt64, 1280},
		{"dh", libmpv.FormatInt64, 720},
		{"rotate", libmpv.FormatInt64, 90},
		{"other", libmpv.FormatInt64, 5},
	})
	got := mpvVideoOutParamsFromNodeList(list)
	runtime.KeepAlive(keep)
	if got != (MPVVideoOutParams{Dw: 1280, Dh: 720, Rotate: 90}) {
		t.Fatalf("got %+v", got)
	}
}

func TestMPVVideoOutParamsMissingKeyIsZero(t *testing.T) {
	list, keep := buildNodeList([]testEntry{
		{"dw", libmpv.FormatInt64, 1280},
		{"rotate", libmpv.FormatInt64, 270},
	})
	got := mpvVideoOutParamsFromNodeList(list)
	runtime.KeepAlive(keep)
	if got != (MPVVideoOutParams{Dw: 1280, Dh: 0, Rotate: 270}) {
		t.Fatalf("got %+v", got)
	}
}

func TestMPVVideoOutParamsIgnoresNonInt64(t *testing.T) {
	list, keep := buildNodeList([]testEntry{
		{"dw", libmpv.FormatInt64, 1280},
		{"dh", libmpv.Format(5), 999}, // MPV_FORMAT_DOUBLE
		{"rotate", libmpv.FormatNodeMap, 180},
	})
	got := mpvVideoOutParamsFromNodeList(list)
	runtime.KeepAlive(keep)
	if got != (MPVVideoOutParams{Dw: 1280}) {
		t.Fatalf("got %+v", got)
	}
}

func TestCheckError(t *testing.T) {
	var output bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&output)
	defer log.SetOutput(previous)

	for _, status := range []int32{0, 5} {
		if err := CheckError(status); err != nil {
			t.Errorf("CheckError(%d) = %v, want nil", status, err)
		}
	}
	if output.Len() != 0 {
		t.Errorf("successful statuses logged %q", output.String())
	}
	if err := CheckError(-1); err == nil || !strings.Contains(err.Error(), "(-1)") {
		t.Fatalf("CheckError(-1) = %v, want an error with the native status", err)
	}
	if !strings.Contains(output.String(), "MPVHelpers: error: "+libmpv.ErrorString(-1)) {
		t.Errorf("missing upstream error log in %q", output.String())
	}
}

func TestGetVideoOutParamsNoVideo(t *testing.T) {
	if err := libmpv.Load(); errors.Is(err, libmpv.ErrNotFound) {
		t.Skipf("libmpv not installed: %v", err)
	} else if err != nil {
		t.Fatalf("libmpv is installed but could not be loaded: %v", err)
	}
	h, err := libmpv.Create()
	if err != nil {
		t.Fatal(err)
	}
	defer h.TerminateDestroy()
	h.SetOptionStringRaw("vo", "null")
	h.SetOptionStringRaw("ao", "null")
	h.SetOptionStringRaw("terminal", "no")
	if err := h.Initialize(); err != nil {
		t.Fatal(err)
	}
	if got := GetVideoOutParams(h); got != emptyMPVVideoOutParams {
		t.Fatalf("got %+v", got)
	}
}
