package fsx

import (
	"fmt"
	"io"
	"os"
	"path"
	"strings"

	"github.com/jsxcultivator/ferry/internal/apierr"
)

// ConflictStrategy is one of fail|skip|rename|overwrite.
type ConflictStrategy string

const (
	ConflictFail      ConflictStrategy = "fail"
	ConflictSkip      ConflictStrategy = "skip"
	ConflictRename    ConflictStrategy = "rename"
	ConflictOverwrite ConflictStrategy = "overwrite"
)

func validConflict(c string) (ConflictStrategy, bool) {
	switch ConflictStrategy(c) {
	case ConflictFail, ConflictSkip, ConflictRename, ConflictOverwrite, "":
		if c == "" {
			return ConflictFail, true
		}
		return ConflictStrategy(c), true
	}
	return "", false
}

// Copy copies each source into destDir, per the conflict strategy.
func (f *FS) Copy(sources []string, destDir, conflict string) ([]OpResult, *apierr.Error) {
	return f.copyOrMove(sources, destDir, conflict, false)
}

// Move moves each source into destDir, per the conflict strategy.
func (f *FS) Move(sources []string, destDir, conflict string) ([]OpResult, *apierr.Error) {
	return f.copyOrMove(sources, destDir, conflict, true)
}

func (f *FS) copyOrMove(sources []string, destDir, conflict string, move bool) ([]OpResult, *apierr.Error) {
	strat, ok := validConflict(conflict)
	if !ok {
		return nil, apierr.New(apierr.BadRequest, "invalid conflict strategy")
	}
	destRel, destVirt, err := CleanVirtual(destDir)
	if err != nil {
		return nil, err.(*apierr.Error)
	}
	dfi, derr := f.root.Lstat(destRel)
	if derr != nil {
		return nil, f.wrapErr(derr)
	}
	if !dfi.IsDir() {
		return nil, apierr.New(apierr.NotADirectory, "destination is not a directory")
	}

	type plan struct {
		srcVirt, srcRel string
		finalName       string
		destVirt        string
		skip            bool
		opErr           *apierr.Error
	}
	plans := make([]plan, 0, len(sources))

	for _, s := range sources {
		srcRel, srcVirt, cerr := CleanVirtual(s)
		if cerr != nil {
			plans = append(plans, plan{srcVirt: s, opErr: cerr.(*apierr.Error)})
			continue
		}
		if srcRel == "." {
			plans = append(plans, plan{srcVirt: srcVirt, opErr: apierr.New(apierr.BadRequest, "cannot operate on the root")})
			continue
		}
		if _, serr := f.root.Lstat(srcRel); serr != nil {
			plans = append(plans, plan{srcVirt: srcVirt, opErr: f.wrapErr(serr)})
			continue
		}
		// Moving/copying a directory into itself or a descendant of itself.
		if srcVirt == destVirt || strings.HasPrefix(destVirt+"/", srcVirt+"/") {
			plans = append(plans, plan{srcVirt: srcVirt, opErr: apierr.New(apierr.BadRequest, "cannot copy or move a directory into itself")})
			continue
		}
		name := path.Base(srcVirt)
		plans = append(plans, plan{srcVirt: srcVirt, srcRel: srcRel, finalName: name, destVirt: destVirt})
	}

	// Resolve collisions per strategy.
	var conflictNames []string
	for i := range plans {
		p := &plans[i]
		if p.opErr != nil {
			continue
		}
		childVirt, _ := JoinVirtual(p.destVirt, p.finalName)
		childRel, _, _ := CleanVirtual(childVirt)
		if _, err := f.root.Lstat(childRel); err != nil {
			continue // no collision
		}
		switch strat {
		case ConflictFail:
			conflictNames = append(conflictNames, p.finalName)
		case ConflictSkip:
			p.skip = true
		case ConflictRename:
			p.finalName = f.pickRenamedName(p.destVirt, p.finalName)
		case ConflictOverwrite:
			// handled at execution time (remove existing first)
		}
	}
	if strat == ConflictFail && len(conflictNames) > 0 {
		return nil, apierr.New(apierr.Exists, "destination already contains one or more of these names").
			WithExtra(map[string]any{"conflicts": conflictNames})
	}

	results := make([]OpResult, 0, len(plans))
	for _, p := range plans {
		if p.opErr != nil {
			results = append(results, OpResult{Source: p.srcVirt, Status: "error", Err: p.opErr})
			continue
		}
		if p.skip {
			results = append(results, OpResult{Source: p.srcVirt, Status: "skipped"})
			continue
		}
		childVirt, _ := JoinVirtual(p.destVirt, p.finalName)
		childRel, _, _ := CleanVirtual(childVirt)

		if strat == ConflictOverwrite {
			if _, err := f.root.Lstat(childRel); err == nil {
				_ = f.root.RemoveAll(childRel)
			}
		}

		var opErr error
		if move {
			opErr = f.moveOne(p.srcRel, childRel)
		} else {
			opErr = f.copyOne(p.srcRel, childRel)
		}
		if opErr != nil {
			results = append(results, OpResult{Source: p.srcVirt, Status: "error", Err: f.wrapErr(opErr)})
			continue
		}
		d := childVirt
		results = append(results, OpResult{Source: p.srcVirt, Dest: &d, Status: "ok"})
	}
	return results, nil
}

func (f *FS) pickRenamedName(destVirt, name string) string {
	ext := ""
	base := name
	if i := strings.LastIndex(name, "."); i > 0 {
		base, ext = name[:i], name[i:]
	}
	for n := 1; n < 10000; n++ {
		candidate := fmt.Sprintf("%s (%d)%s", base, n, ext)
		cv, _ := JoinVirtual(destVirt, candidate)
		rel, _, _ := CleanVirtual(cv)
		if _, err := f.root.Lstat(rel); err != nil {
			return candidate
		}
	}
	return name
}

func (f *FS) moveOne(srcRel, dstRel string) error {
	err := f.root.Rename(srcRel, dstRel)
	if err == nil {
		return nil
	}
	if !isCrossDevice(err) {
		return err
	}
	// Cross-device: copy then remove the source.
	if cerr := f.copyOne(srcRel, dstRel); cerr != nil {
		return cerr
	}
	return f.root.RemoveAll(srcRel)
}

func (f *FS) copyOne(srcRel, dstRel string) error {
	fi, err := f.root.Lstat(srcRel)
	if err != nil {
		return err
	}
	switch {
	case fi.Mode()&os.ModeSymlink != 0:
		target, err := f.root.Readlink(srcRel)
		if err != nil {
			return err
		}
		return f.root.Symlink(target, dstRel)
	case fi.IsDir():
		if err := f.root.Mkdir(dstRel, fi.Mode().Perm()); err != nil {
			return err
		}
		d, err := f.root.Open(srcRel)
		if err != nil {
			return err
		}
		defer d.Close()
		for {
			entries, derr := d.ReadDir(256)
			for _, de := range entries {
				if err := f.copyOne(srcRel+"/"+de.Name(), dstRel+"/"+de.Name()); err != nil {
					return err
				}
			}
			if derr != nil || len(entries) == 0 {
				break
			}
		}
		_ = f.root.Chtimes(dstRel, fi.ModTime(), fi.ModTime())
		return nil
	default:
		in, err := f.root.Open(srcRel)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := f.root.OpenFile(dstRel, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, fi.Mode().Perm())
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
		return f.root.Chtimes(dstRel, fi.ModTime(), fi.ModTime())
	}
}
