// Package archive handles extracting (zip/tar/tar.gz/tar.bz2/tar.xz) into
// an fsx.FS, and streaming zip/tar.gz creation for compress/download, with
// zip-slip, bomb and device/hardlink guards throughout.
package archive

import (
	"archive/tar"
	"archive/zip"
	"compress/bzip2"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path"
	"strings"

	"github.com/jsxcultivator/ferry/internal/apierr"
	"github.com/jsxcultivator/ferry/internal/fsx"
	"github.com/ulikunitz/xz"
)

// Guards bounds extraction.
type Guards struct {
	MaxBytes int64
	MaxFiles int
}

// Result is returned on successful extraction.
type Result struct {
	Dest  string
	Files int
	Bytes int64
}

// DetectFormat returns a format name based on filename, or "" if unknown.
func DetectFormat(name string) string {
	lower := strings.ToLower(name)
	switch {
	case strings.HasSuffix(lower, ".zip"):
		return "zip"
	case strings.HasSuffix(lower, ".tar.gz"), strings.HasSuffix(lower, ".tgz"):
		return "tar.gz"
	case strings.HasSuffix(lower, ".tar.bz2"), strings.HasSuffix(lower, ".tbz2"):
		return "tar.bz2"
	case strings.HasSuffix(lower, ".tar.xz"), strings.HasSuffix(lower, ".txz"):
		return "tar.xz"
	case strings.HasSuffix(lower, ".tar"):
		return "tar"
	}
	return ""
}

// StemName strips a known archive extension for the default extract dir.
func StemName(name string) string {
	for _, suf := range []string{".tar.gz", ".tar.bz2", ".tar.xz", ".tgz", ".tbz2", ".txz", ".tar", ".zip"} {
		if strings.HasSuffix(strings.ToLower(name), suf) {
			return name[:len(name)-len(suf)]
		}
	}
	return name
}

// Extract extracts srcVirt (an archive already inside fs) into destVirt,
// per docs/API.md guards. On any failure it removes everything it created.
func Extract(fs *fsx.FS, srcVirt, destVirt, conflict string, g Guards) (*Result, error) {
	format := DetectFormat(srcVirt)
	if format == "" {
		return nil, apierr.New(apierr.Unsupported, "unrecognized archive format")
	}
	srcRel, _, err := fsx.CleanVirtual(srcVirt)
	if err != nil {
		return nil, err
	}
	srcFi, serr := fs.Root().Lstat(srcRel)
	if serr != nil {
		return nil, fs.WrapErr(serr)
	}
	if srcFi.IsDir() {
		return nil, apierr.New(apierr.IsADirectory, "is a directory")
	}

	destRel, destVirtFinal, createdDest, err := resolveDest(fs, destVirt, srcVirt)
	if err != nil {
		return nil, err
	}

	rf, rerr := fs.Root().Open(srcRel)
	if rerr != nil {
		return nil, fs.WrapErr(rerr)
	}
	defer rf.Close()

	res := &Result{Dest: destVirtFinal}
	var walkErr error
	switch format {
	case "zip":
		walkErr = extractZip(fs, rf, srcFi.Size(), destRel, conflict, g, res)
	case "tar":
		walkErr = extractTarStream(fs, rf, destRel, conflict, g, res)
	case "tar.gz":
		gz, gerr := gzip.NewReader(rf)
		if gerr != nil {
			walkErr = fmt.Errorf("invalid gzip: %w", gerr)
		} else {
			walkErr = extractTarStream(fs, gz, destRel, conflict, g, res)
		}
	case "tar.bz2":
		walkErr = extractTarStream(fs, bzip2.NewReader(rf), destRel, conflict, g, res)
	case "tar.xz":
		xr, xerr := xz.NewReader(rf)
		if xerr != nil {
			walkErr = fmt.Errorf("invalid xz: %w", xerr)
		} else {
			walkErr = extractTarStream(fs, xr, destRel, conflict, g, res)
		}
	}

	if walkErr != nil {
		if createdDest {
			_ = fs.Root().RemoveAll(destRel)
		}
		if ae, ok := apierr.As(walkErr); ok {
			return nil, ae
		}
		return nil, apierr.Wrap(apierr.BadRequest, "failed to extract archive: "+walkErr.Error(), walkErr)
	}
	return res, nil
}

// resolveDest picks/creates the destination directory.
func resolveDest(fs *fsx.FS, destVirt, srcVirt string) (rel, virt string, created bool, err error) {
	if destVirt == "" {
		dir := fsx.VirtualDir(srcVirt)
		base := StemName(path.Base(srcVirt))
		name := base
		for n := 1; ; n++ {
			cand, _ := fsx.JoinVirtual(dir, name)
			r, _, _ := fsx.CleanVirtual(cand)
			if _, serr := fs.Root().Lstat(r); serr != nil {
				destVirt = cand
				break
			}
			name = fmt.Sprintf("%s (%d)", base, n)
		}
	}
	rel, virt, cerr := fsx.CleanVirtual(destVirt)
	if cerr != nil {
		return "", "", false, cerr
	}
	if _, serr := fs.Root().Lstat(rel); serr != nil {
		if err := fs.Root().MkdirAll(rel, 0755); err != nil {
			return "", "", false, fs.WrapErr(err)
		}
		created = true
	}
	return rel, virt, created, nil
}

// safeJoin resolves an archive entry name under destRel, rejecting any
// escape attempt (zip-slip) with an error rather than silently clamping it,
// so callers can abort the whole extraction.
func safeJoin(destRel, entryName string) (string, error) {
	entryName = strings.ReplaceAll(entryName, "\\", "/")
	if strings.HasPrefix(entryName, "/") {
		return "", apierr.New(apierr.BadRequest, "archive entry escapes the destination")
	}
	if archiveEntryEscapes(entryName) {
		return "", apierr.New(apierr.BadRequest, "archive entry escapes the destination")
	}
	clean := path.Clean("/" + entryName)
	rel := strings.TrimPrefix(clean, "/")
	if rel == "" || rel == "." {
		return "", apierr.New(apierr.BadRequest, "archive entry escapes the destination")
	}
	if destRel == "." {
		return rel, nil
	}
	return destRel + "/" + rel, nil
}

// archiveEntryEscapes walks the raw (unclamped) entry path segment-by-
// segment with a depth counter, so "../../x" is caught as an escape even
// though prefixing it with "/" before path.Clean would otherwise collapse
// it into a harmless-looking in-bounds path.
func archiveEntryEscapes(p string) bool {
	depth := 0
	for _, seg := range strings.Split(p, "/") {
		switch seg {
		case "", ".":
		case "..":
			depth--
			if depth < 0 {
				return true
			}
		default:
			depth++
		}
	}
	return false
}

const ratioGuardThreshold = 1 << 20 // 1 MiB

func checkRatio(compressed, uncompressed int64) error {
	if uncompressed <= ratioGuardThreshold || compressed <= 0 {
		return nil
	}
	if uncompressed/compressed > 200 {
		return apierr.New(apierr.TooLarge, "entry compression ratio exceeds the safety limit")
	}
	return nil
}

func extractZip(fs *fsx.FS, r io.ReaderAt, size int64, destRel, conflict string, g Guards, res *Result) error {
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return fmt.Errorf("invalid zip: %w", err)
	}
	var totalBytes int64
	files := 0
	for _, zf := range zr.File {
		mode := zf.Mode()
		if mode&(os.ModeSymlink|os.ModeDevice|os.ModeNamedPipe|os.ModeSocket) != 0 {
			continue // guard: skip symlink/device/pipe entries
		}
		destPath, jerr := safeJoin(destRel, zf.Name)
		if jerr != nil {
			return jerr
		}
		if strings.HasSuffix(zf.Name, "/") || mode.IsDir() {
			if err := fs.Root().MkdirAll(destPath, 0755); err != nil {
				return err
			}
			continue
		}
		files++
		if files > g.MaxFiles {
			return apierr.New(apierr.TooLarge, "archive has too many files")
		}
		if err := checkRatio(int64(zf.CompressedSize64), int64(zf.UncompressedSize64)); err != nil {
			return err
		}
		totalBytes += int64(zf.UncompressedSize64)
		if totalBytes > g.MaxBytes {
			return apierr.New(apierr.TooLarge, "archive exceeds the maximum extracted size")
		}
		if err := extractOneFile(fs, destPath, conflict, func(w io.Writer) error {
			rc, err := zf.Open()
			if err != nil {
				return err
			}
			defer rc.Close()
			_, err = io.CopyN(w, rc, int64(zf.UncompressedSize64)+1) // +1 lets a bomb exceeding the declared size still get caught below
			if err == io.EOF {
				return nil
			}
			return err
		}, dirModeOrDefault(destPath, 0644)); err != nil {
			return err
		}
	}
	res.Files = files
	res.Bytes = totalBytes
	return nil
}

func dirModeOrDefault(_ string, def os.FileMode) os.FileMode { return def }

func extractTarStream(fs *fsx.FS, r io.Reader, destRel, conflict string, g Guards, res *Result) error {
	tr := tar.NewReader(r)
	var totalBytes int64
	files := 0
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("invalid tar: %w", err)
		}
		switch hdr.Typeflag {
		case tar.TypeDir:
			destPath, jerr := safeJoin(destRel, hdr.Name)
			if jerr != nil {
				return jerr
			}
			if err := fs.Root().MkdirAll(destPath, 0755); err != nil {
				return err
			}
			continue
		case tar.TypeReg, tar.TypeRegA:
			// fall through to file handling below
		default:
			continue // guard: skip symlink/hardlink/device/fifo entries
		}
		destPath, jerr := safeJoin(destRel, hdr.Name)
		if jerr != nil {
			return jerr
		}
		files++
		if files > g.MaxFiles {
			return apierr.New(apierr.TooLarge, "archive has too many files")
		}
		totalBytes += hdr.Size
		if totalBytes > g.MaxBytes {
			return apierr.New(apierr.TooLarge, "archive exceeds the maximum extracted size")
		}
		mode := os.FileMode(hdr.Mode).Perm()
		if mode == 0 {
			mode = 0644
		}
		if err := extractOneFile(fs, destPath, conflict, func(w io.Writer) error {
			_, err := io.CopyN(w, tr, hdr.Size)
			if err == io.EOF {
				return nil
			}
			return err
		}, mode); err != nil {
			return err
		}
	}
	res.Files = files
	res.Bytes = totalBytes
	return nil
}

func extractOneFile(fs *fsx.FS, destPath, conflict string, write func(io.Writer) error, mode os.FileMode) error {
	dir := path.Dir(destPath)
	if dir != "." && dir != "" {
		if err := fs.Root().MkdirAll(dir, 0755); err != nil {
			return err
		}
	}
	if _, serr := fs.Root().Lstat(destPath); serr == nil {
		switch conflict {
		case "skip":
			return nil
		case "overwrite":
			_ = fs.Root().RemoveAll(destPath)
		default: // fail
			return apierr.New(apierr.Exists, "destination already contains "+destPath)
		}
	}
	w, err := fs.Root().OpenFile(destPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	if err := write(w); err != nil {
		w.Close()
		_ = fs.Root().Remove(destPath)
		return err
	}
	return w.Close()
}
