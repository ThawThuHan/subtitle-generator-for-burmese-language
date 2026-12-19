package appdirs

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestMoveOld(t *testing.T) {
	model := filepath.Join("models", "m.gguf")
	setup := func(t *testing.T, withOld, withNew bool) (old, dir string) {
		base := t.TempDir()
		old, dir = filepath.Join(base, oldAppName), filepath.Join(base, AppName)
		if withOld {
			os.MkdirAll(filepath.Join(old, "models"), 0o755)
			os.WriteFile(filepath.Join(old, model), []byte("weights"), 0o644)
		}
		if withNew {
			os.MkdirAll(dir, 0o755)
		}
		return old, dir
	}

	t.Run("only the old folder: moved", func(t *testing.T) {
		old, dir := setup(t, true, false)
		if got := moveOld(old, dir); got != dir {
			t.Errorf("got %s, want %s", got, dir)
		}
		if b, err := os.ReadFile(filepath.Join(dir, model)); err != nil || string(b) != "weights" {
			t.Errorf("model after the move: %q, %v", b, err)
		}
		if _, err := os.Stat(old); !os.IsNotExist(err) {
			t.Errorf("old folder still there: %v", err)
		}
	})
	t.Run("both folders: both left alone", func(t *testing.T) {
		old, dir := setup(t, true, true)
		if got := moveOld(old, dir); got != dir {
			t.Errorf("got %s, want %s", got, dir)
		}
		if _, err := os.Stat(filepath.Join(old, model)); err != nil {
			t.Errorf("old folder was touched: %v", err)
		}
	})
	t.Run("neither: nothing made", func(t *testing.T) {
		old, dir := setup(t, false, false)
		if got := moveOld(old, dir); got != dir {
			t.Errorf("got %s, want %s", got, dir)
		}
		if _, err := os.Stat(dir); !os.IsNotExist(err) {
			t.Errorf("new folder was made: %v", err)
		}
	})
	t.Run("old name is a file: left alone", func(t *testing.T) {
		old, dir := setup(t, false, false)
		os.WriteFile(old, []byte("x"), 0o644)
		if got := moveOld(old, dir); got != dir {
			t.Errorf("got %s, want %s", got, dir)
		}
		if _, err := os.Stat(old); err != nil {
			t.Errorf("file was moved: %v", err)
		}
	})
}

func TestDataDirMovesOldFolder(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("LOCALAPPDATA", filepath.Join(home, "AppData", "Local"))
	base := os.Getenv("LOCALAPPDATA")
	if runtime.GOOS != "windows" {
		var err error
		if base, err = os.UserConfigDir(); err != nil {
			t.Fatal(err)
		}
	}
	os.MkdirAll(filepath.Join(base, oldAppName), 0o755)
	os.WriteFile(filepath.Join(base, oldAppName, "settings.json"), []byte("{}"), 0o644)

	d, err := ModelsDir()
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(base, AppName, "models"); d != want {
		t.Errorf("ModelsDir = %s, want %s", d, want)
	}
	if _, err := os.Stat(filepath.Join(base, AppName, "settings.json")); err != nil {
		t.Errorf("settings not moved: %v", err)
	}
}
