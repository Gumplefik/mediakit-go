//go:build mediakit_trace

package mediakit

import (
	"reflect"
	"runtime"
	"testing"
)

func TestTraceRefsNormalize(t *testing.T) {
	TraceStart()
	trace("a", ref("pb", 0xAAA), 7)
	trace("b", ref("pb", 0xBBB))
	trace("c", ref("pb", 0xAAA), ref("pb", 0))
	got := TraceStop()
	want := []string{"other: a(pb#1, 7)", "other: b(pb#2)", "other: c(pb#1, pb#nil)"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestTraceRolesPerThread(t *testing.T) {
	TraceStart()
	done := make(chan struct{})
	go func() {
		runtime.LockOSThread()
		TraceRole("consumer")
		trace("x")
		close(done)
	}()
	<-done
	trace("y")
	got := TraceStop()
	want := []string{"consumer: x()", "other: y()"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestTraceGroup(t *testing.T) {
	TraceStart()
	trace("f", ref("rc", 0xAAA), group("OPENGL_FBO", ref("fb", 0xF), 64, 48, 0), group("API_TYPE", "opengl"), "INVALID")
	got := TraceStop()
	want := []string{"other: f(rc#1, OPENGL_FBO{fb#1,64,48,0}, API_TYPE{opengl}, INVALID)"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q want %q", got, want)
	}
}
