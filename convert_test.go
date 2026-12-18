package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func extractForTest(t *testing.T, src, dest string) {
	t.Helper()
	p := &Progress{}
	var err error
	if strings.EqualFold(filepath.Ext(src), ".rar") {
		err = Extract(src, dest, "", p)
	} else {
		err = ExtractGeneric(src, dest, p)
	}
	if err != nil {
		t.Fatalf("extract %s: %v", src, err)
	}
}

func snapshotTree(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			out["d:"+rel] = ""
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(b)
		out["f:"+rel] = fmt.Sprintf("%x", sum)
		return nil
	})
	if err != nil {
		t.Fatalf("snapshot %s: %v", root, err)
	}
	return out
}

func compareTrees(t *testing.T, want, got map[string]string) {
	t.Helper()
	for k, v := range want {
		if g, ok := got[k]; !ok {
			t.Errorf("missing entry %s", k)
		} else if g != v {
			t.Errorf("entry %s differs", k)
		}
	}
	for k := range got {
		if _, ok := want[k]; !ok {
			t.Errorf("unexpected entry %s", k)
		}
	}
}

func addZipEntry(t *testing.T, zw *zip.Writer, name string, data []byte, mod time.Time, dir bool) {
	t.Helper()
	hdr := &zip.FileHeader{Name: name, Modified: mod, Method: zip.Deflate}
	if dir {
		hdr.Method = zip.Store
		hdr.SetMode(os.ModeDir | 0o755)
	} else {
		hdr.SetMode(0o644)
	}
	w, err := zw.CreateHeader(hdr)
	if err != nil {
		t.Fatalf("create %s: %v", name, err)
	}
	if !dir {
		if _, err := w.Write(data); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
}

// buildTestZip creates a ZIP with nested directories, an empty directory, an
// empty file, binary data and a non-ASCII name.
func buildTestZip(t *testing.T, path string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	mod := time.Date(2025, 3, 4, 5, 6, 8, 0, time.UTC)
	addZipEntry(t, zw, "docs/", nil, mod, true)
	addZipEntry(t, zw, "empty-dir/", nil, mod, true)
	addZipEntry(t, zw, "docs/readme.txt", []byte("hello converter\n"), mod, false)
	addZipEntry(t, zw, "docs/empty.txt", nil, mod, false)
	blob := make([]byte, 300<<10)
	for i := range blob {
		blob[i] = byte(i*31 + i/251)
	}
	addZipEntry(t, zw, "images/logo.bin", blob, mod, false)
	addZipEntry(t, zw, "unicode/archivo ñandú 日本.txt", []byte("unicode path\n"), mod, false)
	addZipEntry(t, zw, "nested/deep/dir/file.dat", bytes.Repeat([]byte("nested-data-"), 4000), mod, false)
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestConvertRARToEveryFormat(t *testing.T) {
	src := filepath.Join("testdata", "rar", "test.part01.rar")
	vol2 := filepath.Join("testdata", "rar", "test.part02.rar")
	if _, err := os.Stat(src); err != nil {
		t.Skipf("missing RAR fixture: %v", err)
	}
	expectedDir := filepath.Join(t.TempDir(), "expected")
	extractForTest(t, src, expectedDir)
	expected := snapshotTree(t, expectedDir)
	if len(expected) == 0 {
		t.Fatal("RAR fixture is empty")
	}

	for i, format := range convertFormats {
		t.Run(string(format), func(t *testing.T) {
			tmp := t.TempDir()
			dest := filepath.Join(tmp, "converted"+format.Ext())
			input := src
			if i == 3 {
				// Picking a later volume must still convert the whole set.
				input = vol2
			}
			p := &Progress{}
			if err := Convert(input, dest, format, "", false, p); err != nil {
				t.Fatalf("convert: %v", err)
			}
			if p.Total.Load() <= 0 || p.Done.Load() != p.Total.Load() {
				t.Fatalf("progress total=%d done=%d", p.Total.Load(), p.Done.Load())
			}
			if p.ItemsTotal.Load() <= 0 || p.ItemsDone.Load() != p.ItemsTotal.Load() {
				t.Fatalf("items total=%d done=%d", p.ItemsTotal.Load(), p.ItemsDone.Load())
			}
			gotDir := filepath.Join(tmp, "got")
			extractForTest(t, dest, gotDir)
			compareTrees(t, expected, snapshotTree(t, gotDir))
			for _, volume := range []string{src, vol2} {
				if _, err := os.Stat(volume); err != nil {
					t.Fatalf("source volume was modified: %v", err)
				}
			}
		})
	}
}

func TestConvertRoundTripEveryFormat(t *testing.T) {
	tmp := t.TempDir()
	src := filepath.Join(tmp, "source.zip")
	buildTestZip(t, src)
	expectedDir := filepath.Join(tmp, "expected")
	extractForTest(t, src, expectedDir)
	expected := snapshotTree(t, expectedDir)
	foundEmptyDir := false
	for k := range expected {
		if k == "d:empty-dir" {
			foundEmptyDir = true
		}
	}
	if !foundEmptyDir {
		t.Fatal("test archive should contain an empty directory")
	}

	for _, format := range convertFormats {
		t.Run(string(format), func(t *testing.T) {
			dir := t.TempDir()
			out := filepath.Join(dir, "converted"+format.Ext())
			p := &Progress{}
			if err := Convert(src, out, format, "", false, p); err != nil {
				t.Fatalf("convert to %s: %v", format, err)
			}
			if p.Total.Load() != mapTotalSize(t, expectedDir) {
				t.Fatalf("total = %d, want %d", p.Total.Load(), mapTotalSize(t, expectedDir))
			}
			if p.Done.Load() != p.Total.Load() {
				t.Fatalf("done = %d, want %d", p.Done.Load(), p.Total.Load())
			}
			extracted := filepath.Join(dir, "extracted")
			extractForTest(t, out, extracted)
			compareTrees(t, expected, snapshotTree(t, extracted))

			// Feed the produced archive back as input for another conversion.
			back := filepath.Join(dir, "back.zip")
			if err := Convert(out, back, ConvertZIP, "", false, &Progress{}); err != nil {
				t.Fatalf("convert %s back to ZIP: %v", format, err)
			}
			reDir := filepath.Join(dir, "reextracted")
			extractForTest(t, back, reDir)
			compareTrees(t, expected, snapshotTree(t, reDir))
		})
	}
}

func mapTotalSize(t *testing.T, root string) int64 {
	t.Helper()
	var total int64
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		total += info.Size()
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return total
}

func TestConvertDoesNotOverwriteByDefault(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "source.zip")
	buildTestZip(t, src)
	dest := filepath.Join(dir, "dest.zip")
	const sentinel = "keep this file"
	if err := os.WriteFile(dest, []byte(sentinel), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Convert(src, dest, ConvertZIP, "", false, &Progress{}); err == nil {
		t.Fatal("expected an error when the destination exists")
	}
	if b, err := os.ReadFile(dest); err != nil || string(b) != sentinel {
		t.Fatalf("destination was modified: %q, %v", b, err)
	}
	if err := Convert(src, dest, ConvertZIP, "", true, &Progress{}); err != nil {
		t.Fatalf("overwrite conversion: %v", err)
	}
	f, err := os.Open(dest)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var magic [2]byte
	if _, err := io.ReadFull(f, magic[:]); err != nil || string(magic[:]) != "PK" {
		t.Fatalf("destination is not a ZIP after overwrite: %q, %v", magic, err)
	}
	matches, _ := filepath.Glob(filepath.Join(dir, ".*.tmp"))
	if len(matches) != 0 {
		t.Fatalf("temporary files left behind: %v", matches)
	}
}

func TestConvertRejectsDestinationEqualToSource(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "source.zip")
	buildTestZip(t, src)
	before, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	err = Convert(src, src, ConvertZIP, "", true, &Progress{})
	if err == nil {
		t.Fatal("expected error for source == destination")
	}
	after, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("source was modified")
	}
}

func TestConvertCancelledBeforeStart(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "source.zip")
	buildTestZip(t, src)
	dest := filepath.Join(dir, "out.7z")
	p := &Progress{}
	p.Cancel.Store(true)
	err := Convert(src, dest, Convert7Z, "", false, p)
	if !errors.Is(err, ErrCancelled) {
		t.Fatalf("got %v, want ErrCancelled", err)
	}
	if _, statErr := os.Stat(dest); !os.IsNotExist(statErr) {
		t.Fatalf("destination exists after cancellation: %v", statErr)
	}
	matches, _ := filepath.Glob(filepath.Join(dir, ".*.tmp"))
	if len(matches) != 0 {
		t.Fatalf("temporary files left behind: %v", matches)
	}
}

func corruptFirstZipPayload(t *testing.T, path string) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	idx := bytes.Index(b, []byte{'P', 'K', 3, 4})
	if idx < 0 || idx+30 > len(b) {
		t.Fatal("local ZIP header not found")
	}
	nameLen := int(binary.LittleEndian.Uint16(b[idx+26:]))
	extraLen := int(binary.LittleEndian.Uint16(b[idx+28:]))
	dataStart := idx + 30 + nameLen + extraLen
	if dataStart+8 >= len(b) {
		t.Fatal("ZIP payload not found")
	}
	for i := 0; i < 8; i++ {
		b[dataStart+i] ^= 0xA5
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestConvertFailureRemovesPartialOutput(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "broken.zip")
	f, err := os.Create(src)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	addZipEntry(t, zw, "data.bin", bytes.Repeat([]byte("compressible payload "), 4096), time.Now(), false)
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	corruptFirstZipPayload(t, src)
	dest := filepath.Join(dir, "out.tar")
	if err := Convert(src, dest, ConvertTAR, "", false, &Progress{}); err == nil {
		t.Fatal("expected conversion of corrupted ZIP to fail")
	}
	if _, statErr := os.Stat(dest); !os.IsNotExist(statErr) {
		t.Fatalf("partial destination left behind: %v", statErr)
	}
	matches, _ := filepath.Glob(filepath.Join(dir, ".*.tmp"))
	if len(matches) != 0 {
		t.Fatalf("temporary files left behind: %v", matches)
	}

	// In overwrite mode a failed conversion must keep the previous file.
	existing := filepath.Join(dir, "existing.zip")
	const sentinel = "older archive placeholder"
	if err := os.WriteFile(existing, []byte(sentinel), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Convert(src, existing, ConvertZIP, "", true, &Progress{}); err == nil {
		t.Fatal("expected overwrite conversion of corrupted ZIP to fail")
	}
	if b, err := os.ReadFile(existing); err != nil || string(b) != sentinel {
		t.Fatalf("existing destination was damaged: %q, %v", b, err)
	}
	matches, _ = filepath.Glob(filepath.Join(dir, ".*.tmp"))
	if len(matches) != 0 {
		t.Fatalf("temporary files left behind: %v", matches)
	}
}

func safeArchiveName(name string) bool {
	if name == "" || strings.HasPrefix(name, "/") || strings.Contains(name, "\\") {
		return false
	}
	for _, part := range strings.Split(strings.TrimSuffix(name, "/"), "/") {
		if part == ".." {
			return false
		}
	}
	return true
}

func archiveNames(t *testing.T, path string, format ConvertFormat) []string {
	t.Helper()
	switch format {
	case ConvertZIP:
		zr, err := zip.OpenReader(path)
		if err != nil {
			t.Fatal(err)
		}
		defer zr.Close()
		var names []string
		for _, f := range zr.File {
			names = append(names, f.Name)
		}
		return names
	case ConvertTAR:
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		tr := tar.NewReader(f)
		var names []string
		for {
			hdr, err := tr.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
			names = append(names, hdr.Name)
		}
		return names
	default:
		t.Fatalf("archiveNames: unsupported format %s", format)
		return nil
	}
}

func TestConvertSanitizesEntryNames(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "unsafe.zip")
	f, err := os.Create(src)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	mod := time.Date(2025, 1, 2, 3, 4, 6, 0, time.UTC)
	names := []string{
		"../escape.txt",
		"sub/../../deep.txt",
		"/absolute.txt",
		`win\path.txt`,
		"ok.txt",
	}
	for i, name := range names {
		addZipEntry(t, zw, name, []byte(fmt.Sprintf("payload-%d", i)), mod, false)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	for _, format := range []ConvertFormat{ConvertZIP, ConvertTAR} {
		out := filepath.Join(dir, "safe"+format.Ext())
		if err := Convert(src, out, format, "", false, &Progress{}); err != nil {
			t.Fatalf("convert to %s: %v", format, err)
		}
		got := archiveNames(t, out, format)
		if len(got) != len(names) {
			t.Fatalf("%s: got %d entries, want %d (%v)", format, len(got), len(names), got)
		}
		for i, name := range got {
			if !safeArchiveName(name) {
				t.Errorf("%s: unsafe output name %q (from %q)", format, name, names[i])
			}
		}
		extracted := filepath.Join(dir, "extract-"+string(format))
		extractForTest(t, out, extracted)
	}
}

func TestConvertProgressReader(t *testing.T) {
	p := &Progress{}
	p.Total.Store(8)
	r := convertReader{r: strings.NewReader("abcdefgh"), p: p}
	buf := make([]byte, 3)
	if n, err := r.Read(buf); err != nil || n != 3 {
		t.Fatalf("first read: %d, %v", n, err)
	}
	if p.Done.Load() != 3 {
		t.Fatalf("done = %d, want 3", p.Done.Load())
	}
	p.Cancel.Store(true)
	if _, err := r.Read(buf); !errors.Is(err, ErrCancelled) {
		t.Fatalf("got %v, want ErrCancelled", err)
	}
}

func TestArchiveStemAndOutputFormat(t *testing.T) {
	stems := map[string]string{
		"movie.rar":        "movie",
		"movie.part02.rar": "movie",
		"movie.part02.RAR": "movie",
		"backup.tar.gz":    "backup",
		"backup.tgz":       "backup",
		"data.r00":         "data",
		"archive.7z":       "archive",
		"archive.ZIP":      "archive",
		"plain":            "plain",
		".rar":             "archive",
	}
	for in, want := range stems {
		if got := archiveStem(in); got != want {
			t.Errorf("archiveStem(%q) = %q, want %q", in, got, want)
		}
	}
	formats := map[string]ConvertFormat{
		"out.zip":    ConvertZIP,
		"out.ZIP":    ConvertZIP,
		"out.7z":     Convert7Z,
		"out.tar":    ConvertTAR,
		"out.tar.gz": ConvertTGZ,
		"out.tgz":    ConvertTGZ,
	}
	for in, want := range formats {
		got, ok := FormatForOutput(in)
		if !ok || got != want {
			t.Errorf("FormatForOutput(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
	if _, ok := FormatForOutput("out.gz"); ok {
		t.Error("single gzip files are not an output format")
	}
}
