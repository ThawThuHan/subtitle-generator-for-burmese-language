// Package appdirs resolves the per-user folders the app keeps its data in.
package appdirs

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
)

// AppName names the app's data folder.
const AppName = "ThawBurmeseSub"

// oldAppName is the data folder's name before the app was renamed (0.5.0 and earlier).
const oldAppName = "BurmeseSubtitle"

// DataDir is the app's per-user data folder:
// macOS ~/Library/Application Support/<AppName>, Windows %LOCALAPPDATA%\<AppName>.
// A folder left under the old name is moved here, so models aren't downloaded again.
func DataDir() (string, error) {
	var base string
	if runtime.GOOS == "windows" {
		base = os.Getenv("LOCALAPPDATA")
		if base == "" {
			return "", errors.New("LOCALAPPDATA is not set")
		}
	} else {
		var err error
		base, err = os.UserConfigDir()
		if err != nil {
			return "", err
		}
	}
	return moveOld(filepath.Join(base, oldAppName), filepath.Join(base, AppName)), nil
}

// moveOld moves the data folder from old to dir when only the old one exists. Both sit in the
// same parent folder, so this is a rename, not a copy. If the move fails, the old folder is
// used as it is, so nothing has to be downloaded again.
func moveOld(old, dir string) string {
	if _, err := os.Lstat(dir); !errors.Is(err, fs.ErrNotExist) {
		return dir // already there (or can't tell): leave both alone
	}
	if fi, err := os.Lstat(old); err != nil || !fi.IsDir() {
		return dir // nothing to move
	}
	if err := os.Rename(old, dir); err != nil {
		return old
	}
	return dir
}

// ModelsDir is where downloaded model weights live.
func ModelsDir() (string, error) { return sub("models") }

// JobsDir holds per-job working folders (cached audio, ASR segments, logs).
func JobsDir() (string, error) { return sub("jobs") }

func sub(name string) (string, error) {
	d, err := DataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, name), nil
}
