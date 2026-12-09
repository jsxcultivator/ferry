//go:build !windows

package upload

import (
	"io"
	"os"
	"path/filepath"

	"github.com/jsxcultivator/ferry/internal/fsx"
)

// moveIntoPlace moves the completed temp file into the sandboxed
// destination: rename(2) when on the same device, else stream-copy through
// the os.Root. destRel has already been validated by fsx before this is
// called; it is only ever joined onto the sandbox's own root directory.
func moveIntoPlace(fs *fsx.FS, tmpPath, destRel string) error {
	destReal := filepath.Join(fs.RootDir(), filepath.FromSlash(destRel))
	if err := os.Rename(tmpPath, destReal); err == nil {
		return nil
	}
	// Cross-device or any other rename failure: fall back to a streaming
	// copy entirely through the os.Root API, then remove the temp file.
	in, err := os.Open(tmpPath)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := fs.Root().OpenFile(destRel, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Remove(tmpPath)
}
