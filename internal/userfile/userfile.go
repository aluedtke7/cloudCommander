// Package userfile writes the files that the user has chosen in a dialog.
package userfile

import (
	"bufio"
	"errors"
	"io"
	"os"
)

// Replace lets write fill a temporary file, and then copies it to path. The
// temporary one is elsewhere, because macOS only gives access to the file the
// user has chosen, not to its folder.
func Replace(path string, write func(io.Writer) error) (err error) {
	tmp, err := os.CreateTemp("", "cloudCommander-*")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, tmp.Close(), os.Remove(tmp.Name())) }()
	buffered := bufio.NewWriter(tmp)
	if err := write(buffered); err != nil {
		return err
	}
	if err := buffered.Flush(); err != nil {
		return err
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		return err
	}
	// The file may contain anything, so only the user may read it.
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	// A file that was there keeps its rights otherwise. Some drives have none to change.
	_ = file.Chmod(0o600)
	_, err = io.Copy(file, tmp)
	return errors.Join(err, file.Close())
}
