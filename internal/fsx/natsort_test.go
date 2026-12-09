package fsx

import "testing"

func TestNaturalSort_NumericRuns(t *testing.T) {
	names := []string{"file_10", "file_2", "file_1", "file_20", "FILE_3"}
	entries := make([]liteEntry, len(names))
	for i, n := range names {
		entries[i] = liteEntry{name: n}
	}
	sortLiteEntries(entries, "", "")
	var got []string
	for _, e := range entries {
		got = append(got, e.name)
	}
	want := []string{"file_1", "file_2", "FILE_3", "file_10", "file_20"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

func TestNaturalSort_CaseInsensitive(t *testing.T) {
	if !naturalLess("Apple", "banana") {
		t.Fatal("expected Apple < banana case-insensitively")
	}
	if naturalLess("banana", "Apple") {
		t.Fatal("expected banana > Apple case-insensitively")
	}
}

func TestNaturalSort_StableTieBreak(t *testing.T) {
	// "File" and "file" fold equal; the deterministic tie-break is a raw
	// byte comparison, so the ordering must not depend on input order.
	a := []string{"file", "File"}
	b := []string{"File", "file"}
	naturalSortStrings(a)
	naturalSortStrings(b)
	if a[0] != b[0] || a[1] != b[1] {
		t.Fatalf("tie-break not deterministic: a=%v b=%v", a, b)
	}
}

func naturalSortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && naturalLess(s[j], s[j-1]); j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

func TestSortLiteEntries_DirsFirstRegardlessOfKeyOrOrder(t *testing.T) {
	entries := []liteEntry{
		{name: "b.txt", isDir: false, size: 100},
		{name: "a_dir", isDir: true, size: 0},
		{name: "a.txt", isDir: false, size: 50},
	}
	for _, key := range []string{"name", "size", "mtime", "type"} {
		for _, order := range []string{"asc", "desc"} {
			cp := append([]liteEntry{}, entries...)
			sortLiteEntries(cp, key, order)
			if !cp[0].isDir {
				t.Fatalf("key=%s order=%s: dir not first: %+v", key, order, cp)
			}
		}
	}
}

func TestSortLiteEntries_SizeTieBreaksOnName(t *testing.T) {
	entries := []liteEntry{
		{name: "z.txt", size: 10},
		{name: "a.txt", size: 10},
		{name: "m.txt", size: 10},
	}
	sortLiteEntries(entries, "size", "asc")
	if entries[0].name != "a.txt" || entries[1].name != "m.txt" || entries[2].name != "z.txt" {
		t.Fatalf("equal-size entries should tie-break on natural name ascending, got %v", entries)
	}
	// Even sorting desc by size, the tie-break stays ascending by name.
	entries2 := []liteEntry{
		{name: "z.txt", size: 10},
		{name: "a.txt", size: 10},
	}
	sortLiteEntries(entries2, "size", "desc")
	if entries2[0].name != "a.txt" {
		t.Fatalf("tie-break should be ascending by name even in desc order, got %v", entries2)
	}
}
