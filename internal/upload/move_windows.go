//go:build windows

package upload

import (
	"io"
	"os"

	"github.com/jsxcultivator/ferry/internal/fsx"
)

func moveIntoPlace(fs *fsx.FS, tmpPath, destRel string) error {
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
