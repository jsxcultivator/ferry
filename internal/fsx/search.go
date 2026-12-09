package fsx

import (
	"bufio"
	"context"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/jsxcultivator/ferry/internal/apierr"
)

// SearchMatch is attached to a result Entry when content search found a hit.
type SearchMatch struct {
	Line int
	Text string
}

// SearchResult is one hit, plus an optional content match.
type SearchResult struct {
	Entry Entry
	Match *SearchMatch
}

// SearchOutcome is the full response for Search.
type SearchOutcome struct {
	Results   []SearchResult
	Truncated bool
	Scanned   int
	Elapsed   time.Duration
}

const contentGrepMaxBytes = 1 << 20 // 1 MiB

// Search walks dir (virtual path) looking for q in file/dir names
// (case-insensitive substring, or glob if q contains * or ?). With
// content=true it additionally greps text files under 1 MiB. It is bounded
// by maxFiles scanned, a 10s timeout, and aborts if ctx is cancelled. It
// never follows symlinked directories.
func (f *FS) Search(ctx context.Context, dir, q string, hidden, content bool, limit, maxFiles int) (*SearchOutcome, error) {
	rel, cv, err := CleanVirtual(dir)
	if err != nil {
		return nil, err
	}
	if _, serr := f.root.Lstat(rel); serr != nil {
		return nil, f.wrapErr(serr)
	}
	if limit <= 0 {
		limit = 200
	}
	isGlob := strings.ContainsAny(q, "*?")
	qLower := strings.ToLower(q)

	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	out := &SearchOutcome{}
	start := time.Now()

	var walk func(relDir, virtDir string) error
	walk = func(relDir, virtDir string) error {
		if ctx.Err() != nil {
			out.Truncated = true
			return ctx.Err()
		}
		d, err := f.root.Open(relDir)
		if err != nil {
			return nil
		}
		defer d.Close()
		for {
			entries, derr := d.ReadDir(256)
			for _, de := range entries {
				if ctx.Err() != nil {
					out.Truncated = true
					return ctx.Err()
				}
				out.Scanned++
				if out.Scanned > maxFiles {
					out.Truncated = true
					return nil
				}
				name := de.Name()
				if !hidden && strings.HasPrefix(name, ".") {
					continue
				}
				if f.whole && relDir == "." && pseudoTopDirs[name] {
					continue
				}
				childRel := name
				if relDir != "." {
					childRel = relDir + "/" + name
				}
				childVirt := virtDir
				if virtDir == "/" {
					childVirt = "/" + name
				} else {
					childVirt = virtDir + "/" + name
				}
				fi, ferr := f.root.Lstat(childRel)
				if ferr != nil {
					continue
				}
				matchName := false
				if isGlob {
					if ok, _ := path.Match(qLower, strings.ToLower(name)); ok {
						matchName = true
					}
				} else if q == "" || strings.Contains(strings.ToLower(name), qLower) {
					matchName = true
				}
				var cm *SearchMatch
				isSymlink := fi.Mode()&os.ModeSymlink != 0
				isDir := fi.IsDir() && !isSymlink
				if !matchName && content && fi.Mode().IsRegular() && fi.Size() > 0 && fi.Size() <= contentGrepMaxBytes {
					if m := f.grepFile(childRel, q); m != nil {
						cm = m
						matchName = true
					}
				}
				if matchName {
					ent, eerr := f.buildEntry(childRel, childVirt)
					if eerr == nil {
						out.Results = append(out.Results, SearchResult{Entry: ent, Match: cm})
						if len(out.Results) >= limit {
							out.Truncated = true
							return nil
						}
					}
				}
				if isDir {
					if err := walk(childRel, childVirt); err != nil {
						return err
					}
					if out.Truncated {
						return nil
					}
				}
			}
			if derr != nil || len(entries) == 0 {
				break
			}
		}
		return nil
	}

	_ = walk(rel, cv)
	sortSearchResults(out.Results)
	out.Elapsed = time.Since(start)
	return out, nil
}

// sortSearchResults orders search hits the same way directory listings are
// ordered (sortEntries): directories first, then natural (case-insensitive,
// numeric-aware) name order, so "file_2" sorts before "file_10" here too.
// The walk order is otherwise directory-traversal order, which isn't
// meaningful to users.
func sortSearchResults(results []SearchResult) {
	entries := make([]Entry, len(results))
	for i, r := range results {
		entries[i] = r.Entry
	}
	order := make([]int, len(results))
	for i := range order {
		order[i] = i
	}
	// Reuse sortEntries' ordering rules by sorting a parallel index slice
	// against the same comparator it uses internally (name, ascending).
	sort.SliceStable(order, func(i, j int) bool {
		a, b := entries[order[i]], entries[order[j]]
		aDir, bDir := a.Type == "dir", b.Type == "dir"
		if aDir != bDir {
			return aDir
		}
		if c := naturalCompareFold(a.Name, b.Name); c != 0 {
			return c < 0
		}
		return a.Name < b.Name
	})
	sorted := make([]SearchResult, len(results))
	for i, j := range order {
		sorted[i] = results[j]
	}
	copy(results, sorted)
}

// grepFile returns the first line of f matching q (case-insensitive
// substring), or nil.
func (f *FS) grepFile(rel, q string) *SearchMatch {
	fh, err := f.root.Open(rel)
	if err != nil {
		return nil
	}
	defer fh.Close()
	qLower := strings.ToLower(q)
	sc := bufio.NewScanner(fh)
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	line := 0
	for sc.Scan() {
		line++
		text := sc.Text()
		if !looksLikeText(text) {
			return nil // binary; stop grepping this file
		}
		if strings.Contains(strings.ToLower(text), qLower) {
			if len(text) > 200 {
				text = text[:200]
			}
			return &SearchMatch{Line: line, Text: text}
		}
	}
	return nil
}

func looksLikeText(s string) bool {
	return !strings.ContainsRune(s, 0)
}

var _ = filepath.Separator
var _ = apierr.BadRequest
