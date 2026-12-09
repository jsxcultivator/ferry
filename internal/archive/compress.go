package archive

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"io"
	"os"
	"path"
	"strings"
	"time"

	"github.com/jsxcultivator/ferry/internal/apierr"
	"github.com/jsxcultivator/ferry/internal/fsx"
)

// WriteZip streams a ZIP archive of the given virtual paths (files and/or
// directories, recursively) to w, with no temp file. Each top-level entry
// is stored under its own base name within the archive.
func WriteZip(fs *fsx.FS, paths []string, w io.Writer) error {
	zw := zip.NewWriter(w)
	for _, p := range paths {
		rel, virt, err := fsx.CleanVirtual(p)
		if err != nil {
			continue
		}
		if err := addZipEntry(fs, zw, rel, path.Base(virt)); err != nil {
			zw.Close()
			return err
		}
	}
	return zw.Close()
}

func addZipEntry(fs *fsx.FS, zw *zip.Writer, rel, archiveName string) error {
	fi, err := fs.Root().Lstat(rel)
	if err != nil {
		return err
	}
	if fsx.IsSpecial(fi) {
		return nil // devices, pipes, sockets: never read into an archive
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		target, rerr := fs.Root().Readlink(rel)
		if rerr != nil {
			return rerr
		}
		hdr, herr := zip.FileInfoHeader(fi)
		if herr != nil {
			return herr
		}
		hdr.Name = archiveName
		hdr.Method = zip.Store
		fw, werr := zw.CreateHeader(hdr)
		if werr != nil {
			return werr
		}
		_, err = fw.Write([]byte(target))
		return err
	}
	if fi.IsDir() {
		hdr := &zip.FileHeader{Name: archiveName + "/", Modified: fi.ModTime()}
		hdr.SetMode(fi.Mode())
		if _, err := zw.CreateHeader(hdr); err != nil {
			return err
		}
		d, err := fs.Root().Open(rel)
		if err != nil {
			return err
		}
		defer d.Close()
		for {
			entries, derr := d.ReadDir(256)
			for _, de := range entries {
				if err := addZipEntry(fs, zw, rel+"/"+de.Name(), archiveName+"/"+de.Name()); err != nil {
					return err
				}
			}
			if derr != nil || len(entries) == 0 {
				break
			}
		}
		return nil
	}
	hdr, err := zip.FileInfoHeader(fi)
	if err != nil {
		return err
	}
	hdr.Name = archiveName
	hdr.Method = zip.Deflate
	fw, err := zw.CreateHeader(hdr)
	if err != nil {
		return err
	}
	rf, err := fs.Root().Open(rel)
	if err != nil {
		return err
	}
	defer rf.Close()
	_, err = io.Copy(fw, rf)
	return err
}

// WriteTarGz streams a gzip-compressed tar archive of the given paths to w.
func WriteTarGz(fs *fsx.FS, paths []string, w io.Writer) error {
	gz := gzip.NewWriter(w)
	tw := tar.NewWriter(gz)
	for _, p := range paths {
		rel, virt, err := fsx.CleanVirtual(p)
		if err != nil {
			continue
		}
		if err := addTarEntry(fs, tw, rel, path.Base(virt)); err != nil {
			tw.Close()
			gz.Close()
			return err
		}
	}
	if err := tw.Close(); err != nil {
		return err
	}
	return gz.Close()
}

func addTarEntry(fs *fsx.FS, tw *tar.Writer, rel, archiveName string) error {
	fi, err := fs.Root().Lstat(rel)
	if err != nil {
		return err
	}
	if fsx.IsSpecial(fi) {
		return nil // devices, pipes, sockets: never read into an archive
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		target, rerr := fs.Root().Readlink(rel)
		if rerr != nil {
			return rerr
		}
		hdr, herr := tar.FileInfoHeader(fi, target)
		if herr != nil {
			return herr
		}
		hdr.Name = archiveName
		return tw.WriteHeader(hdr)
	}
	if fi.IsDir() {
		hdr, herr := tar.FileInfoHeader(fi, "")
		if herr != nil {
			return herr
		}
		hdr.Name = archiveName + "/"
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		d, err := fs.Root().Open(rel)
		if err != nil {
			return err
		}
		defer d.Close()
		for {
			entries, derr := d.ReadDir(256)
			for _, de := range entries {
				if err := addTarEntry(fs, tw, rel+"/"+de.Name(), archiveName+"/"+de.Name()); err != nil {
					return err
				}
			}
			if derr != nil || len(entries) == 0 {
				break
			}
		}
		return nil
	}
	hdr, err := tar.FileInfoHeader(fi, "")
	if err != nil {
		return err
	}
	hdr.Name = archiveName
	if err := tw.WriteHeader(hdr); err != nil {
		return err
	}
	rf, err := fs.Root().Open(rel)
	if err != nil {
		return err
	}
	defer rf.Close()
	_, err = io.Copy(tw, rf)
	return err
}

// Compress creates a new archive at destVirt (zip or tar.gz) from the given
// source virtual paths, returning once fully written.
func Compress(fs *fsx.FS, sources []string, destVirt, format string) error {
	destRel, _, err := fsx.CleanVirtual(destVirt)
	if err != nil {
		return err
	}
	if _, serr := fs.Root().Lstat(destRel); serr == nil {
		return apierr.New(apierr.Exists, "destination already exists")
	}
	dir := path.Dir(destRel)
	if dir != "." && dir != "" {
		if err := fs.Root().MkdirAll(dir, 0755); err != nil {
			return fs.WrapErr(err)
		}
	}
	tmp := destRel + ".ferry-tmp"
	wf, err := fs.Root().OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return fs.WrapErr(err)
	}
	var werr error
	switch format {
	case "zip":
		werr = WriteZip(fs, sources, wf)
	case "tar.gz":
		werr = WriteTarGz(fs, sources, wf)
	default:
		werr = apierr.New(apierr.Unsupported, "unsupported compress format")
	}
	wf.Close()
	if werr != nil {
		_ = fs.Root().Remove(tmp)
		if ae, ok := apierr.As(werr); ok {
			return ae
		}
		return fs.WrapErr(werr)
	}
	if err := fs.Root().Rename(tmp, destRel); err != nil {
		_ = fs.Root().Remove(tmp)
		return fs.WrapErr(err)
	}
	return nil
}

var _ = strings.TrimSpace
var _ = time.Now
