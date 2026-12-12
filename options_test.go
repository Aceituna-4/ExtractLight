package main

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func TestOptionsRoundTrip(t *testing.T) {
	o := Options{OpenFolder: true, Sound: true, Conflict: ConflictSkip}
	got := parseOptions(o.String())
	if got != o {
		t.Fatalf("got %+v want %+v", got, o)
	}
	if d := parseOptions("garbage\n\nconflict=zzz"); d != defaultOptions() {
		t.Fatalf("bad input must give defaults, got %+v", d)
	}
}

func TestConflictPolicies(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "a.txt")
	write := func(p *Progress, content string) string {
		f, final, err := createOutputFile(p, target, 0o644)
		if err != nil {
			t.Fatal(err)
		}
		f.WriteString(content)
		f.Close()
		return final
	}
	os.WriteFile(target, []byte("old"), 0o644)

	// Keep both: the original stays, the new file gets a unique name.
	p := &Progress{}
	p.conflict.policy = ConflictKeepBoth
	final := write(p, "new")
	if final != filepath.Join(dir, "a (2).txt") {
		t.Fatalf("keep both gave %q", final)
	}
	if b, _ := os.ReadFile(target); string(b) != "old" {
		t.Fatal("original was modified")
	}

	// Skip: nothing is written and the path is empty.
	p = &Progress{}
	p.conflict.policy = ConflictSkip
	if final := write(p, "zzz"); final != "" {
		t.Fatalf("skip gave %q", final)
	}
	if b, _ := os.ReadFile(target); string(b) != "old" || p.Skipped.Load() != 1 {
		t.Fatal("skip touched the file")
	}

	// Overwrite replaces the content.
	p = &Progress{}
	p.conflict.policy = ConflictOverwrite
	write(p, "new")
	if b, _ := os.ReadFile(target); string(b) != "new" {
		t.Fatalf("overwrite left %q", b)
	}

	// Ask once with "apply to all": the dialog is shown a single time.
	asked := 0
	p = &Progress{AskConflict: func(string) (ConflictAction, bool, bool) { asked++; return ConflictSkip, true, true }}
	write(p, "x")
	write(p, "x")
	if asked != 1 {
		t.Fatalf("asked %d times", asked)
	}

	// Closing the dialog cancels the extraction.
	p = &Progress{AskConflict: func(string) (ConflictAction, bool, bool) { return 0, false, false }}
	write(p, "x")
	if !p.Cancel.Load() {
		t.Fatal("closing the dialog must cancel")
	}
}

func TestFlattenSingleRoot(t *testing.T) {
	root := t.TempDir()
	dest := filepath.Join(root, "Photos")
	os.MkdirAll(filepath.Join(dest, "photos", "sub"), 0o755)
	os.WriteFile(filepath.Join(dest, "photos", "sub", "a.jpg"), []byte("x"), 0o644)
	if !flattenSingleRoot(dest) {
		t.Fatal("expected flatten")
	}
	if _, err := os.Stat(filepath.Join(dest, "sub", "a.jpg")); err != nil {
		t.Fatal(err)
	}

	// Different names, or extra siblings: leave untouched.
	d2 := filepath.Join(root, "backup")
	os.MkdirAll(filepath.Join(d2, "project"), 0o755)
	if flattenSingleRoot(d2) {
		t.Fatal("different name must not flatten")
	}
	d3 := filepath.Join(root, "docs")
	os.MkdirAll(filepath.Join(d3, "docs"), 0o755)
	os.WriteFile(filepath.Join(d3, "readme.txt"), nil, 0o644)
	if flattenSingleRoot(d3) {
		t.Fatal("sibling file must prevent flatten")
	}
}

func TestUncompressedSizeZip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.zip")
	f, _ := os.Create(path)
	zw := zip.NewWriter(f)
	w, _ := zw.Create("one.bin")
	w.Write(make([]byte, 1000))
	w, _ = zw.Create("two.bin")
	w.Write(make([]byte, 234))
	zw.Close()
	f.Close()
	if n, ok := uncompressedSize(path); !ok || n != 1234 {
		t.Fatalf("got %d %v", n, ok)
	}
	if _, ok := uncompressedSize(path + ".rar"); ok {
		t.Fatal("unknown formats report no size")
	}
	if _, _, short := checkSpace(path, t.TempDir(), false); short {
		t.Fatal("1.2 KB must fit")
	}
}

func TestUniqueName(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "x.tar.gz")
	os.WriteFile(p, nil, 0o644)
	os.WriteFile(filepath.Join(dir, "x.tar (2).gz"), nil, 0o644)
	if got := uniqueName(p); got != filepath.Join(dir, "x.tar (3).gz") {
		t.Fatal(got)
	}
}
