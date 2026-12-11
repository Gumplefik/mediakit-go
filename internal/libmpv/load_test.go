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
	if err := Load(); errors.Is(err, ErrNotFound) {
		t.Skipf("no default libmpv to exercise a repeat load: %v", err)
	} else if err != nil {
		t.Fatalf("default libmpv is installed but could not be loaded: %v", err)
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
	if !errors.Is(err, ErrUnavailable) || !errors.Is(err, ErrNotFound) {
		t.Fatalf("loadFrom missing library = %v, want ErrUnavailable and ErrNotFound", err)
	}
}

// M9: a file that exists but cannot be bound is a load failure, not a
// missing libmpv, so tests fail instead of skipping.
func TestLoadUnusableLibraryIsNotMissing(t *testing.T) {
	bogus := filepath.Join(t.TempDir(), "libmpv.2.dylib")
	if err := os.WriteFile(bogus, []byte("not a library"), 0600); err != nil {
		t.Fatal(err)
	}
	_, err := loadFrom([]string{"/nonexistent/libmpv.dylib", bogus})
	if !errors.Is(err, ErrUnavailable) || errors.Is(err, ErrNotFound) {
		t.Fatalf("loadFrom unusable library = %v, want ErrUnavailable without ErrNotFound", err)
	}
}

func TestLoadDefault(t *testing.T) {
	if err := Load(); errors.Is(err, ErrNotFound) {
		t.Skipf("libmpv not installed: %v", err)
	} else if err != nil {
		t.Fatalf("libmpv is installed but could not be loaded: %v", err)
	}
	if major := apiVersion() >> 16; major != 2 {
		t.Fatalf("client API major = %d, want 2", major)
	}
}

// The app's Frameworks directory is searched first, under both the usual
// name and the name media_kit's prebuilt packages use.
func TestDefaultPathsSearchBundledNames(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Skip(err)
	}
	frameworks := filepath.Join(filepath.Dir(exe), "..", "Frameworks")
	paths := defaultPaths()
	want := []string{filepath.Join(frameworks, "libmpv.2.dylib"), filepath.Join(frameworks, "libmpv.dylib")}
	if len(paths) < 2 || paths[0] != want[0] || paths[1] != want[1] {
		t.Fatalf("defaultPaths()[:2] = %q, want %q", paths, want)
	}
}
