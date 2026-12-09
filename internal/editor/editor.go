// Package editor implements open/save for the Monaco-backed file editor:
// encoding detection, line-ending detection, sha256 etags, and atomic saves
// that preserve mode/owner. Everything goes through fsx (os.Root).
package editor

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"math/rand"
	"os"
	"time"
	"unicode/utf8"

	"github.com/jsxcultivator/ferry/internal/apierr"
	"github.com/jsxcultivator/ferry/internal/fsx"
)

// OpenResult is the response for GET /api/editor/open.
type OpenResult struct {
	Path       string
	Content    string
	Encoding   string // utf-8 | utf-8-bom | latin-1
	LineEnding string // lf | crlf | mixed | none
	Etag       string
	Size       int64
	Mtime      time.Time
	Writable   bool
}

var utf8BOM = []byte{0xEF, 0xBB, 0xBF}

// Open reads a file for editing, enforcing maxBytes and binary detection.
func Open(fs *fsx.FS, virt string, maxBytes int64) (*OpenResult, error) {
	rel, cv, err := fsx.CleanVirtual(virt)
	if err != nil {
		return nil, err
	}
	fi, serr := fs.Root().Lstat(rel)
	if serr != nil {
		return nil, fs.WrapErr(serr)
	}
	if fi.IsDir() {
		return nil, apierr.New(apierr.IsADirectory, "is a directory")
	}
	if st, err := fs.Root().Stat(rel); err == nil && fsx.IsSpecial(st) {
		return nil, apierr.New(apierr.Unsupported, "this is a device, pipe or socket, not a regular file")
	}
	if fi.Size() > maxBytes {
		return nil, apierr.New(apierr.TooLarge, "file exceeds the editor size limit")
	}
	// Bounded read: files under /proc and /sys report size 0 but have
	// content, so the size check above alone can't be trusted.
	raw, rerr := readAtMost(fs, rel, maxBytes)
	if rerr != nil {
		return nil, rerr
	}

	head := raw
	if len(head) > 8192 {
		head = head[:8192]
	}
	if isBinary(head) {
		return nil, apierr.New(apierr.Binary, "file appears to be binary")
	}

	encoding := "utf-8"
	data := raw
	if bytes.HasPrefix(data, utf8BOM) {
		encoding = "utf-8-bom"
		data = data[len(utf8BOM):]
	} else if !utf8.Valid(data) {
		encoding = "latin-1"
		data = latin1ToUTF8(data)
	}

	sum := sha256.Sum256(raw)
	_, writable := fileAccess(fs, rel, fi)

	return &OpenResult{
		Path:       cv,
		Content:    string(data),
		Encoding:   encoding,
		LineEnding: detectLineEnding(data),
		Etag:       hex.EncodeToString(sum[:]),
		Size:       fi.Size(),
		Mtime:      fi.ModTime().UTC(),
		Writable:   writable,
	}, nil
}

// SaveResult is the response for PUT /api/editor/save.
type SaveResult struct {
	Etag  string
	Mtime time.Time
	Size  int64
}

// Save writes content back, enforcing the etag/create contract and writing
// atomically (temp file + fsync + rename), preserving mode and owner.
func Save(fs *fsx.FS, virt, content, etag, encoding string, create bool) (*SaveResult, error) {
	rel, _, err := fsx.CleanVirtual(virt)
	if err != nil {
		return nil, err
	}
	existing, statErr := fs.Root().Lstat(rel)
	exists := statErr == nil

	if create {
		if exists {
			return nil, apierr.New(apierr.Exists, "file already exists")
		}
	} else {
		if !exists {
			return nil, apierr.New(apierr.NotFound, "no such file")
		}
		if existing.IsDir() {
			return nil, apierr.New(apierr.IsADirectory, "is a directory")
		}
		raw, rerr := fs.Root().ReadFile(rel)
		if rerr != nil {
			return nil, fs.WrapErr(rerr)
		}
		sum := sha256.Sum256(raw)
		cur := hex.EncodeToString(sum[:])
		if etag == "" || etag != cur {
			return nil, apierr.New(apierr.Stale, "file has changed since it was opened").
				WithExtra(map[string]any{"current_etag": cur})
		}
	}

	out, err := encodeContent(content, encoding)
	if err != nil {
		return nil, apierr.New(apierr.BadRequest, err.Error())
	}

	mode := os.FileMode(0644)
	var uid, gid = -1, -1
	if exists {
		mode = existing.Mode().Perm()
		if u, g, ok := ownership(existing); ok {
			uid, gid = u, g
		}
	}

	dir := fsx.VirtualDir(virt)
	dirRel, _, _ := fsx.CleanVirtual(dir)
	tmpName := fmt.Sprintf(".ferry-tmp-%d-%d", time.Now().UnixNano(), rand.Int63())
	tmpRel := tmpName
	if dirRel != "." {
		tmpRel = dirRel + "/" + tmpName
	}

	tf, err := fs.Root().OpenFile(tmpRel, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return nil, fs.WrapErr(err)
	}
	if _, err := tf.Write(out); err != nil {
		tf.Close()
		_ = fs.Root().Remove(tmpRel)
		return nil, fs.WrapErr(err)
	}
	if err := tf.Sync(); err != nil {
		tf.Close()
		_ = fs.Root().Remove(tmpRel)
		return nil, fs.WrapErr(err)
	}
	if err := tf.Close(); err != nil {
		_ = fs.Root().Remove(tmpRel)
		return nil, fs.WrapErr(err)
	}
	if uid >= 0 {
		_ = fs.Root().Lchown(tmpRel, uid, gid)
	}
	if err := fs.Root().Rename(tmpRel, rel); err != nil {
		_ = fs.Root().Remove(tmpRel)
		return nil, fs.WrapErr(err)
	}

	fi, err := fs.Root().Lstat(rel)
	if err != nil {
		return nil, fs.WrapErr(err)
	}
	sum := sha256.Sum256(out)
	return &SaveResult{Etag: hex.EncodeToString(sum[:]), Mtime: fi.ModTime().UTC(), Size: fi.Size()}, nil
}

func encodeContent(content, encoding string) ([]byte, error) {
	switch encoding {
	case "utf-8-bom":
		return append(append([]byte{}, utf8BOM...), []byte(content)...), nil
	case "latin-1":
		return utf8ToLatin1(content)
	default:
		return []byte(content), nil
	}
}

// isBinary applies the API.md rule: NUL in the first 8KiB, or invalid UTF-8
// with a high control-character density.
func isBinary(head []byte) bool {
	if bytes.IndexByte(head, 0) >= 0 {
		return true
	}
	if utf8.Valid(head) || isLikelyLatin1Text(head) {
		return false
	}
	// Invalid UTF-8 and not plausible Latin-1 text: check control density.
	ctrl := 0
	for _, b := range head {
		if b < 0x09 || (b > 0x0D && b < 0x20) {
			ctrl++
		}
	}
	if len(head) == 0 {
		return false
	}
	return float64(ctrl)/float64(len(head)) > 0.01
}

// isLikelyLatin1Text treats invalid-UTF8 byte streams with very low control
// density as Latin-1 text, so legacy-encoded files still open.
func isLikelyLatin1Text(head []byte) bool {
	ctrl := 0
	for _, b := range head {
		if b < 0x09 || (b > 0x0D && b < 0x20) {
			ctrl++
		}
	}
	if len(head) == 0 {
		return true
	}
	return float64(ctrl)/float64(len(head)) <= 0.01
}

func detectLineEnding(data []byte) string {
	hasCRLF, hasLF := false, false
	for i := 0; i < len(data); i++ {
		if data[i] == '\n' {
			if i > 0 && data[i-1] == '\r' {
				hasCRLF = true
			} else {
				hasLF = true
			}
		}
	}
	switch {
	case hasCRLF && hasLF:
		return "mixed"
	case hasCRLF:
		return "crlf"
	case hasLF:
		return "lf"
	default:
		return "none"
	}
}

func latin1ToUTF8(b []byte) []byte {
	var out bytes.Buffer
	out.Grow(len(b) * 2)
	for _, c := range b {
		out.WriteRune(rune(c))
	}
	return out.Bytes()
}

func utf8ToLatin1(s string) ([]byte, error) {
	out := make([]byte, 0, len(s))
	for _, r := range s {
		if r > 0xFF {
			return nil, fmt.Errorf("character U+%04X cannot be represented in latin-1", r)
		}
		out = append(out, byte(r))
	}
	return out, nil
}

func readAtMost(fs *fsx.FS, rel string, maxBytes int64) ([]byte, error) {
	f, err := fs.Root().Open(rel)
	if err != nil {
		return nil, fs.WrapErr(err)
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		return nil, fs.WrapErr(err)
	}
	if int64(len(raw)) > maxBytes {
		return nil, apierr.New(apierr.TooLarge, "file exceeds the editor size limit")
	}
	return raw, nil
}
