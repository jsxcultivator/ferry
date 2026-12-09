package fsx

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/jsxcultivator/ferry/internal/apierr"
)

// Chmod applies an octal ("0755") or symbolic ("u+x,go-w", "a=rX") mode
// string to a path, optionally recursively.
func (f *FS) Chmod(virt, modeSpec string, recursive bool) (Entry, error) {
	rel, cv, err := CleanVirtual(virt)
	if err != nil {
		return Entry{}, err
	}
	fi, serr := f.root.Lstat(rel)
	if serr != nil {
		return Entry{}, f.wrapErr(serr)
	}
	apply := func(p string, mode os.FileMode) error {
		return f.root.Chmod(p, mode)
	}
	if err := f.chmodWalk(rel, fi, modeSpec, recursive, apply); err != nil {
		return Entry{}, f.wrapErr(err)
	}
	return f.buildEntry(rel, cv)
}

func (f *FS) chmodWalk(rel string, fi os.FileInfo, spec string, recursive bool, apply func(string, os.FileMode) error) error {
	isDir := fi.IsDir()
	newMode, err := ParseMode(spec, fi.Mode(), isDir)
	if err != nil {
		return err
	}
	if fi.Mode()&os.ModeSymlink == 0 {
		if err := apply(rel, newMode); err != nil {
			return err
		}
	}
	if recursive && isDir {
		d, err := f.root.Open(rel)
		if err != nil {
			return err
		}
		defer d.Close()
		for {
			entries, derr := d.ReadDir(256)
			for _, de := range entries {
				childRel := rel + "/" + de.Name()
				cfi, cerr := f.root.Lstat(childRel)
				if cerr != nil {
					continue
				}
				if cfi.Mode()&os.ModeSymlink != 0 {
					continue // never chmod through a symlink
				}
				if err := f.chmodWalk(childRel, cfi, spec, recursive, apply); err != nil {
					return err
				}
			}
			if derr != nil || len(entries) == 0 {
				break
			}
		}
	}
	return nil
}

// ParseMode parses an octal or symbolic chmod spec into a final FileMode,
// given the current mode. isDir controls the "X" (execute-if-directory)
// semantics in symbolic specs.
func ParseMode(spec string, current os.FileMode, isDir bool) (os.FileMode, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return 0, fmt.Errorf("empty mode")
	}
	if isOctal(spec) {
		n, err := strconv.ParseUint(spec, 8, 32)
		if err != nil || n > 07777 {
			return 0, fmt.Errorf("invalid octal mode %q", spec)
		}
		return os.FileMode(n), nil
	}
	return parseSymbolicMode(spec, current, isDir)
}

func isOctal(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '7' {
			return false
		}
	}
	return true
}

// parseSymbolicMode implements the chmod(1) symbolic grammar:
// clause[,clause...] where clause = who*op*perm (who in ugoa, op in +-=,
// perm subset of rwxXst).
func parseSymbolicMode(spec string, current os.FileMode, isDir bool) (os.FileMode, error) {
	mode := current
	for _, clause := range strings.Split(spec, ",") {
		clause = strings.TrimSpace(clause)
		if clause == "" {
			continue
		}
		i := 0
		who := ""
		for i < len(clause) && strings.ContainsRune("ugoa", rune(clause[i])) {
			who += string(clause[i])
			i++
		}
		if who == "" {
			who = "a"
		}
		for i < len(clause) {
			if !strings.ContainsRune("+-=", rune(clause[i])) {
				return 0, fmt.Errorf("invalid chmod clause %q", clause)
			}
			op := clause[i]
			i++
			permStart := i
			for i < len(clause) && strings.ContainsRune("rwxXst", rune(clause[i])) {
				i++
			}
			perms := clause[permStart:i]
			bits := symbolicBits(perms, who, mode, isDir)
			mode = applyOp(mode, who, op, bits)
		}
	}
	return mode, nil
}

// symbolicBits computes the rwx-style bitmask (already positioned for
// "who") implied by perms for the current mode.
func symbolicBits(perms, who string, current os.FileMode, isDir bool) os.FileMode {
	var bits os.FileMode
	hasX := current.Perm()&0111 != 0 || isDir
	for _, c := range perms {
		switch c {
		case 'r':
			bits |= 0444
		case 'w':
			bits |= 0222
		case 'x':
			bits |= 0111
		case 'X':
			if hasX {
				bits |= 0111
			}
		case 's':
			bits |= os.ModeSetuid | os.ModeSetgid
		case 't':
			bits |= os.ModeSticky
		}
	}
	// Mask to the requested who classes.
	var mask os.FileMode
	for _, w := range who {
		switch w {
		case 'u':
			mask |= 0700 | os.ModeSetuid
		case 'g':
			mask |= 0070 | os.ModeSetgid
		case 'o':
			mask |= 0007
		case 'a':
			mask |= 0777 | os.ModeSetuid | os.ModeSetgid | os.ModeSticky
		}
	}
	return bits & (mask | os.ModeSticky)
}

func applyOp(mode os.FileMode, who string, op byte, bits os.FileMode) os.FileMode {
	// Expand bits (which were computed per-class already masked) applied to
	// the whole mode.
	switch op {
	case '+':
		return mode | bits
	case '-':
		return mode &^ bits
	case '=':
		var mask os.FileMode
		for _, w := range who {
			switch w {
			case 'u':
				mask |= 0700 | os.ModeSetuid
			case 'g':
				mask |= 0070 | os.ModeSetgid
			case 'o':
				mask |= 0007
			case 'a':
				mask |= 0777 | os.ModeSetuid | os.ModeSetgid | os.ModeSticky
			}
		}
		return (mode &^ mask) | bits
	}
	return mode
}

var _ = apierr.BadRequest
