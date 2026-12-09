// Package upload implements resumable chunked uploads per docs/API.md.
// Temp files live under $FERRY_DATA_DIR/uploads/<id>.part with a JSON
// sidecar <id>.json holding metadata; a janitor removes idle uploads.
package upload

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/jsxcultivator/ferry/internal/apierr"
	"github.com/jsxcultivator/ferry/internal/fsx"
)

// Meta is the persisted sidecar for one in-progress upload.
type Meta struct {
	ID         string     `json:"id"`
	UserID     int64      `json:"user_id"`
	Dir        string     `json:"dir"`  // virtual dir
	Name       string     `json:"name"` // final name, possibly with subpath, after conflict resolution
	Size       int64      `json:"size"`
	Offset     int64      `json:"offset"`
	Conflict   string     `json:"conflict"`
	Mtime      *time.Time `json:"mtime,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	LastActive time.Time  `json:"last_active"`
}

// Manager tracks uploads in $dataDir/uploads.
type Manager struct {
	dir        string
	chunkSize  int64
	maxBytes   int64
	ttl        time.Duration
	mu         sync.Mutex
	inProgress map[string]*sync.Mutex // per-upload write lock
}

func NewManager(dataDir string, chunkSize, maxBytes int64, ttl time.Duration) (*Manager, error) {
	dir := filepath.Join(dataDir, "uploads")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	return &Manager{dir: dir, chunkSize: chunkSize, maxBytes: maxBytes, ttl: ttl, inProgress: map[string]*sync.Mutex{}}, nil
}

func (m *Manager) partPath(id string) string { return filepath.Join(m.dir, id+".part") }
func (m *Manager) metaPath(id string) string { return filepath.Join(m.dir, id+".json") }

func (m *Manager) loadMeta(id string) (*Meta, error) {
	data, err := os.ReadFile(m.metaPath(id))
	if err != nil {
		return nil, err
	}
	var meta Meta
	if err := json.Unmarshal(data, &meta); err != nil {
		return nil, err
	}
	return &meta, nil
}

func (m *Manager) saveMeta(meta *Meta) error {
	data, err := json.Marshal(meta)
	if err != nil {
		return err
	}
	tmp := m.metaPath(meta.ID) + ".tmp"
	if err := os.WriteFile(tmp, data, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, m.metaPath(meta.ID))
}

// Create validates a new upload request, checks conflicts up front, and
// returns the chunk size and starting offset.
func (m *Manager) Create(fs *fsx.FS, userID int64, dir, name string, size int64, conflict string, mtime *time.Time) (*Meta, error) {
	if m.maxBytes > 0 && size > m.maxBytes {
		return nil, apierr.New(apierr.TooLarge, "file exceeds the upload size limit")
	}
	if name == "" || strings.Contains(name, "\x00") {
		return nil, apierr.New(apierr.BadRequest, "invalid name")
	}
	for _, seg := range strings.Split(name, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return nil, apierr.New(apierr.BadRequest, "invalid path segment in name")
		}
	}
	finalName := name
	destVirt, err := fsx.JoinVirtual(dir, "") // validates dir only
	_ = destVirt
	if err != nil {
		// dir may legitimately be "/" so JoinVirtual("","") would fail on
		// empty name; validate dir directly instead.
	}
	if _, _, cerr := fsx.CleanVirtual(dir); cerr != nil {
		return nil, cerr
	}
	fullVirt := joinDirName(dir, finalName)
	rel, _, _ := fsx.CleanVirtual(fullVirt)
	if _, serr := fs.Root().Lstat(rel); serr == nil {
		switch conflict {
		case "rename":
			finalName = pickRenamed(fs, dir, finalName)
		case "overwrite":
			// allowed; completion will overwrite
		default: // fail
			return nil, apierr.New(apierr.Exists, "destination already exists")
		}
	}

	id, err := randomID()
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	meta := &Meta{ID: id, UserID: userID, Dir: dir, Name: finalName, Size: size, Offset: 0,
		Conflict: conflict, Mtime: mtime, CreatedAt: now, LastActive: now}

	pf, err := os.OpenFile(m.partPath(id), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return nil, apierr.Wrap(apierr.Internal, "could not create upload temp file", err)
	}
	pf.Close()
	if err := m.saveMeta(meta); err != nil {
		return nil, apierr.Wrap(apierr.Internal, "could not persist upload metadata", err)
	}
	return meta, nil
}

func joinDirName(dir, name string) string {
	d := strings.TrimSuffix(dir, "/")
	if d == "" {
		d = ""
	}
	return d + "/" + name
}

func pickRenamed(fs *fsx.FS, dir, name string) string {
	ext := ""
	base := name
	if i := strings.LastIndex(name, "."); i > 0 && !strings.Contains(name[i:], "/") {
		base, ext = name[:i], name[i:]
	}
	for n := 1; n < 10000; n++ {
		candidate := fmt.Sprintf("%s (%d)%s", base, n, ext)
		full := joinDirName(dir, candidate)
		rel, _, _ := fsx.CleanVirtual(full)
		if _, err := fs.Root().Lstat(rel); err != nil {
			return candidate
		}
	}
	return name
}

func randomID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// Get returns an upload's metadata, owned by userID.
func (m *Manager) Get(userID int64, id string) (*Meta, error) {
	meta, err := m.loadMeta(id)
	if err != nil {
		return nil, apierr.New(apierr.NotFound, "no such upload")
	}
	if meta.UserID != userID {
		return nil, apierr.New(apierr.NotFound, "no such upload")
	}
	return meta, nil
}

func (m *Manager) lockFor(id string) *sync.Mutex {
	m.mu.Lock()
	defer m.mu.Unlock()
	l, ok := m.inProgress[id]
	if !ok {
		l = &sync.Mutex{}
		m.inProgress[id] = l
	}
	return l
}

// WriteChunk appends body at offset N (must equal the current offset) and
// returns the new offset.
func (m *Manager) WriteChunk(userID int64, id string, offset int64, body io.Reader, maxChunk int64) (int64, error) {
	l := m.lockFor(id)
	l.Lock()
	defer l.Unlock()

	meta, err := m.Get(userID, id)
	if err != nil {
		return 0, err
	}
	if offset != meta.Offset {
		return 0, apierr.New(apierr.Conflict, "offset mismatch").WithExtra(map[string]any{"offset": meta.Offset})
	}
	f, err := os.OpenFile(m.partPath(id), os.O_WRONLY, 0600)
	if err != nil {
		return 0, apierr.Wrap(apierr.Internal, "could not open upload temp file", err)
	}
	defer f.Close()
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return 0, apierr.Wrap(apierr.Internal, "seek failed", err)
	}
	limited := io.LimitReader(body, maxChunk+1)
	n, err := io.Copy(f, limited)
	if err != nil {
		return 0, apierr.Wrap(apierr.Internal, "write failed", err)
	}
	if n > maxChunk {
		return 0, apierr.New(apierr.TooLarge, "chunk exceeds the configured chunk size")
	}
	newOffset := offset + n
	if newOffset > meta.Size {
		return 0, apierr.New(apierr.BadRequest, "upload exceeds the declared size")
	}
	meta.Offset = newOffset
	meta.LastActive = time.Now().UTC()
	if err := m.saveMeta(meta); err != nil {
		return 0, apierr.Wrap(apierr.Internal, "could not persist upload metadata", err)
	}
	return newOffset, nil
}

// Complete moves the finished temp file into place.
func (m *Manager) Complete(fs *fsx.FS, userID int64, id string) (*fsx.Entry, error) {
	l := m.lockFor(id)
	l.Lock()
	defer l.Unlock()

	meta, err := m.Get(userID, id)
	if err != nil {
		return nil, err
	}
	if meta.Offset != meta.Size {
		return nil, apierr.New(apierr.BadRequest, "upload is not complete")
	}
	destVirt := joinDirName(meta.Dir, meta.Name)
	destRel, _, cerr := fsx.CleanVirtual(destVirt)
	if cerr != nil {
		return nil, cerr
	}
	parentDir := fsx.VirtualDir(destVirt)
	if err := fs.EnsureDirs(parentDir); err != nil {
		return nil, err
	}
	if _, serr := fs.Root().Lstat(destRel); serr == nil {
		switch meta.Conflict {
		case "overwrite":
			_ = fs.Root().RemoveAll(destRel)
		case "rename":
			// Someone/something created a conflicting file after Create
			// picked this name (e.g. a second rename-mode upload of the
			// same name, or an out-of-band write). Pick a fresh name now
			// rather than failing, consistent with conflict=rename's
			// contract at Create time.
			newName := pickRenamed(fs, meta.Dir, meta.Name)
			destVirt = joinDirName(meta.Dir, newName)
			destRel, _, cerr = fsx.CleanVirtual(destVirt)
			if cerr != nil {
				return nil, cerr
			}
			meta.Name = newName
		default:
			return nil, apierr.New(apierr.Exists, "destination already exists")
		}
	}
	if err := moveIntoPlace(fs, m.partPath(id), destRel); err != nil {
		return nil, fs.WrapErr(err)
	}
	if meta.Mtime != nil {
		_ = fs.Root().Chtimes(destRel, *meta.Mtime, *meta.Mtime)
	}
	_ = os.Remove(m.metaPath(id))
	ent, err := fs.BuildEntry(destVirt)
	if err != nil {
		return nil, err
	}
	return &ent, nil
}

// Cancel deletes a pending upload's temp file and metadata.
func (m *Manager) Cancel(userID int64, id string) error {
	l := m.lockFor(id)
	l.Lock()
	defer l.Unlock()
	if _, err := m.Get(userID, id); err != nil {
		return err
	}
	_ = os.Remove(m.partPath(id))
	_ = os.Remove(m.metaPath(id))
	return nil
}

// Janitor deletes uploads idle longer than ttl; call at startup and
// periodically.
func (m *Manager) Janitor() {
	entries, err := os.ReadDir(m.dir)
	if err != nil {
		return
	}
	cutoff := time.Now().Add(-m.ttl)
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		id := strings.TrimSuffix(e.Name(), ".json")
		meta, err := m.loadMeta(id)
		if err != nil {
			continue
		}
		if meta.LastActive.Before(cutoff) {
			_ = os.Remove(m.partPath(id))
			_ = os.Remove(m.metaPath(id))
		}
	}
}
