package mediakit

import "testing"

func TestExitHandler(t *testing.T) {
	var got []int
	SetExitHandler(func(code int) { got = append(got, code) })
	exit(1)
	if len(got) != 1 || got[0] != 1 {
		t.Fatalf("handler calls = %v, want [1]", got)
	}
	SetExitHandler(nil)
	exitMu.Lock()
	h := exitHandler
	exitMu.Unlock()
	if h != nil {
		t.Fatal("nil did not clear the handler (os.Exit default)")
	}
	exit2 := false
	SetExitHandler(func(int) { exit2 = true })
	SetExitHandler(nil)
	if exit2 {
		t.Fatal("handler ran on replace")
	}
}
