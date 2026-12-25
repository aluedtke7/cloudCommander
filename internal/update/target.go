package update

import (
	"os"
	"path/filepath"
	"strings"
)

// replaceable reports whether the updater can put a new version in the place of
// the running app. It cannot if the user may not write there, or if macOS runs
// a freshly downloaded app from a read-only copy.
func replaceable() bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	probe, err := os.MkdirTemp(installDir(exe, os.Getenv("APPIMAGE"), os.Getenv("APPDIR")), ".cloudCommander-*")
	if err != nil {
		return false
	}
	return os.Remove(probe) == nil
}

// installDir returns the folder that holds the app: the executable, the .app
// bundle around it, or the AppImage mounted at mount.
func installDir(exe, appImage, mount string) string {
	if appImage != "" && mount != "" && strings.HasPrefix(exe, filepath.Clean(mount)+string(filepath.Separator)) {
		return filepath.Dir(appImage)
	}
	for dir := filepath.Dir(exe); dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
		if strings.HasSuffix(dir, ".app") {
			return filepath.Dir(dir)
		}
	}
	return filepath.Dir(exe)
}
