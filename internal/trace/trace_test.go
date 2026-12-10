//go:build mediakit_trace

package trace

import (
	"reflect"
	"runtime"
	"testing"
)

func TestTraceRefsNormalize(t *testing.T) {
	Start()
	Call("a", Ref("pb", 0xAAA), 7)
	Call("b", Ref("pb", 0xBBB))
	Call("c", Ref("pb", 0xAAA), Ref("pb", 0))
	got := Stop()
	want := []string{"other: a(pb#1, 7)", "other: b(pb#2)", "other: c(pb#1, pb#nil)"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestTraceRolesPerThread(t *testing.T) {
	Start()
	done := make(chan struct{})
	go func() {
		runtime.LockOSThread()
		Role("consumer")
		Call("x")
		close(done)
	}()
	<-done
	Call("y")
	got := Stop()
	want := []string{"consumer: x()", "other: y()"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestTraceGroup(t *testing.T) {
	Start()
	Call("f", Ref("rc", 0xAAA), Group("OPENGL_FBO", Ref("fb", 0xF), 64, 48, 0), Group("API_TYPE", "opengl"), "INVALID")
	got := Stop()
	want := []string{"other: f(rc#1, OPENGL_FBO{fb#1,64,48,0}, API_TYPE{opengl}, INVALID)"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q want %q", got, want)
	}
}
