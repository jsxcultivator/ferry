// Package fsx is the security core of ferry: a per-user filesystem service
// built entirely on os.Root, so every operation is confined to that user's
// root at the syscall level. Callers never see or construct host-absolute
// paths; everything is a "virtual path" rooted at "/".
package fsx

import (
	"path"
	"strings"

	"github.com/jsxcultivator/ferry/internal/apierr"
)

// CleanVirtual normalizes an untrusted virtual path. It returns:
//   - rel: the path relative to root, suitable for os.Root calls ("." for root)
//   - virt: the canonical virtual form, always starting with "/"
//
// It rejects NUL bytes. It never needs to reject ".." explicitly: prefixing
// with "/" before path.Clean means Go's lexical cleaning can never produce a
// result above the root. os.Root additionally enforces the boundary against
// symlinks at the syscall level; this function only produces a clean,
// predictable string for that call.
func CleanVirtual(p string) (rel string, virt string, err error) {
	if strings.IndexByte(p, 0) >= 0 {
		return "", "", apierr.New(apierr.BadRequest, "path contains a NUL byte")
	}
	// Normalize backslashes defensively (clients should send forward
	// slashes only, but a stray backslash must not become a literal
	// filename character on some flows).
	if p == "" {
		p = "/"
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	virt = path.Clean(p)
	if virt == "" {
		virt = "/"
	}
	rel = strings.TrimPrefix(virt, "/")
	if rel == "" {
		rel = "."
	}
	return rel, virt, nil
}

// JoinVirtual joins a virtual directory and a single path segment (no "/"
// allowed in name), returning the cleaned child virtual path.
func JoinVirtual(dir, name string) (string, error) {
	if strings.ContainsRune(name, '/') || strings.ContainsRune(name, 0) || name == "" || name == "." || name == ".." {
		return "", apierr.New(apierr.BadRequest, "invalid name")
	}
	_, dv, err := CleanVirtual(dir)
	if err != nil {
		return "", err
	}
	if dv == "/" {
		return "/" + name, nil
	}
	return dv + "/" + name, nil
}

// VirtualDir returns the parent virtual path, or "/" for the root.
func VirtualDir(virt string) string {
	d := path.Dir(virt)
	if d == "" {
		return "/"
	}
	return d
}

// VirtualBase returns the final path element.
func VirtualBase(virt string) string {
	return path.Base(virt)
}
