package libmpv

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestLoadExplicitPathNeverFallsBack(t *testing.T) {
	const childEnv = "MEDIAKIT_TEST_EXPLICIT_LOAD"
	if os.Getenv(childEnv) == "" {
		cmd := exec.Command(os.Args[0], "-test.run=^TestLoadExplicitPathNeverFallsBack$", "-test.v")
		cmd.Env = append(os.Environ(), childEnv+"=1")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("load in a fresh process: %v\n%s", err, out)
		}
		t.Logf("%s", out)
		return
	}

	missing := filepath.Join(t.TempDir(), "missing.dylib")
	if err := Load(missing); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("first explicit load of a missing library = %v, want ErrUnavailable", err)
	}
	if err := Load(); err != nil {
		t.Skipf("no suitable default libmpv to exercise a repeat load: %v", err)
	}
	if err := Load(missing); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("explicit load after default binding = %v, want ErrUnavailable", err)
	}
	other := filepath.Join(t.TempDir(), "other.dylib")
	if err := os.WriteFile(other, []byte("different file"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Load(other); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("explicit load of a different file after default binding = %v, want ErrUnavailable", err)
	}
	alias := filepath.Join(t.TempDir(), "alias.dylib")
	if err := os.Symlink(loadedLibrary.identity.path, alias); err != nil {
		t.Fatal(err)
	}
	if err := Load(alias); err != nil {
		t.Fatalf("explicit load via a symlink to the bound file: %v", err)
	}
}

func TestLoadMissingLibrary(t *testing.T) {
	_, err := loadFrom([]string{"/nonexistent/libmpv.dylib"})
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
