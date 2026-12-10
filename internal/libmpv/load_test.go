package libmpv

import (
	"errors"
	"testing"
)

func TestLoadMissingLibrary(t *testing.T) {
	err := loadFrom([]string{"/nonexistent/libmpv.dylib"})
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("loadFrom missing library = %v, want ErrUnavailable", err)
	}
}

func TestLoadDefault(t *testing.T) {
	if err := Load(); err != nil {
		t.Skipf("libmpv not installed: %v", err)
	}
	if major := apiVersion() >> 16; major != 2 {
		t.Fatalf("client API major = %d, want 2", major)
	}
}
