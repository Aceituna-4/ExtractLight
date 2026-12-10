package main

import (
	"archive/zip"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/bodgit/sevenzip"
	"github.com/mholt/archives"
)

const (
	// Hole punching only frees whole blocks. Keeping a margin avoids touching
	// data the decoder may still have pending in its buffers.
	consumeBlock  = int64(64 << 10)
	consumeMargin = int64(256 << 10)
	consumeBuf    = 1 << 20
)

// createOutputFile prevents overwriting existing files during extraction.
func createOutputFile(filename string, mode os.FileMode) (*os.File, error) {
	f, err := os.OpenFile(filename, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if os.IsExist(err) {
		return nil, fmt.Errorf("a file with that name already exists at the destination: %s", filepath.Base(filename))
	}
	return f, err
}

type byteRange struct{ start, end int64 }

func alignedPunchRange(f *os.File, start, end int64, p *Progress) int64 {
	if start < 0 {
		start = 0
	}
	start = ((start + consumeBlock - 1) / consumeBlock) * consumeBlock
	end = (end / consumeBlock) * consumeBlock
	if end <= start {
		return 0
	}
	var freed int64
	for off := start; off+consumeBlock <= end; off += consumeBlock {
		if err := punchHole(f, off, off+consumeBlock); err != nil {
			break
		}
		freed += consumeBlock
		p.Freed.Add(consumeBlock)
	}
	return freed
}

func archiveDestination(root, name string) (string, error) {
	rel := safeRel(strings.TrimSpace(name))
	if rel == "" || rel == "." {
		return "", nil
	}
	dst := filepath.Join(root, filepath.FromSlash(rel))
	cleanDst, err := filepath.Abs(dst)
	if err != nil {
		return "", err
	}
	cleanRoot, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	if cleanDst != cleanRoot && !strings.HasPrefix(strings.ToLower(cleanDst), strings.ToLower(cleanRoot)+string(os.PathSeparator)) {
		return "", fmt.Errorf("unsafe path inside the archive: %s", name)
	}
	relPath, relErr := filepath.Rel(cleanRoot, cleanDst)
	if relErr != nil {
		return "", relErr
	}
	current := cleanRoot
	for _, part := range strings.Split(relPath, string(os.PathSeparator)) {
		if part == "." || part == "" {
			continue
		}
		current = filepath.Join(current, part)
		info, statErr := os.Lstat(current)
		if statErr == nil && info.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("unsafe path: symbolic link at the destination (%s)", current)
		}
		if statErr != nil && !os.IsNotExist(statErr) {
			return "", statErr
		}
	}
	return cleanDst, nil
}

// consumeStreamReader is used for TAR and sequential compression formats.
// It frees blocks that have already gone through the decoder and are behind the margin.
type consumeStreamReader struct {
	f      *os.File
	p      *Progress
	sparse bool
	base   int64
	pos    int64
	freed  int64
	failed bool
}

func (r *consumeStreamReader) Read(b []byte) (int, error) {
	if r.p.Cancel.Load() {
		return 0, ErrCancelled
	}
	n, err := r.f.Read(b)
	if n > 0 {
		r.pos += int64(n)
		r.p.Done.Store(min64(r.base+r.pos, r.p.Total.Load()))
		if r.sparse && !r.failed && r.pos-r.freed > consumeMargin+consumeBlock {
			upTo := r.pos - consumeMargin
			before := r.p.Freed.Load()
			alignedPunchRange(r.f, r.freed, upTo, r.p)
			r.freed += r.p.Freed.Load() - before
			// A failure to free space must not interrupt the extraction. The
			// rest of the original is left intact and deleted at the end.
			if r.freed == 0 && upTo > consumeBlock {
				r.failed = true
			}
		}
	}
	return n, err
}

func min64(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}

// ExtractGeneric extracts ZIP, 7z, TAR and compressed variants. The source
// file is temporarily made sparse when the filesystem allows it, freeing
// only blocks the format no longer needs.
func ExtractGeneric(filename, dest string, p *Progress) error {
	st, err := os.Stat(filename)
	if err != nil {
		return err
	}
	if p.Total.Load() == 0 {
		p.Total.Store(st.Size())
	}
	base := p.Done.Load()
	freedAtStart := p.Freed.Load()
	ext := strings.ToLower(filepath.Ext(filename))
	var extractErr error
	switch ext {
	case ".zip":
		extractErr = extractZIPProgressive(filename, dest, p, st.Size(), base)
	case ".7z":
		extractErr = extract7zProgressive(filename, dest, p, st.Size(), base)
	default:
		extractErr = extractSequentialArchive(filename, dest, p, st.Size(), base)
	}
	if extractErr != nil || !p.Destructive {
		return extractErr
	}
	// If the format did not allow punching every block, deleting the completed
	// file frees the rest. This is never done in normal mode.
	if err := os.Remove(filename); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("extraction complete, but the original could not be deleted: %w", err)
	}
	remaining := st.Size() - (p.Freed.Load() - freedAtStart)
	if remaining > 0 {
		p.Freed.Add(remaining)
	}
	p.SetStatus("Extraction complete; the original's space has been freed.")
	return nil
}

func extractSequentialArchive(filename, dest string, p *Progress, size, base int64) error {
	var f *os.File
	var err error
	if p.Destructive {
		f, err = os.OpenFile(filename, os.O_RDWR, 0)
	} else {
		f, err = os.Open(filename)
	}
	if err != nil {
		return err
	}
	defer f.Close()
	sparse := p.Destructive && enableSparse(f)
	tracked := &consumeStreamReader{f: f, p: p, sparse: sparse, base: base}
	ctx := context.Background()
	format, stream, err := archives.Identify(ctx, filepath.Base(filename), tracked)
	if err != nil {
		return fmt.Errorf("unsupported format or damaged file: %w", err)
	}
	extractor, ok := format.(archives.Extractor)
	if !ok {
		if decompressor, isCompression := format.(archives.Decompressor); isCompression {
			return extractCompressedStream(filename, dest, decompressor, stream, p, size, base)
		}
		return fmt.Errorf("the format %s is not an extractable archive", format.Extension())
	}
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}
	p.SetStatus("Reading compressed content...")
	handler := func(ctx context.Context, info archives.FileInfo) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if p.Cancel.Load() {
			return ErrCancelled
		}
		name := strings.TrimSpace(info.NameInArchive)
		if name != "" {
			p.SetStatus("Extracting: " + filepath.Base(name))
		}
		dst, err := archiveDestination(dest, name)
		if err != nil {
			return err
		}
		if dst == "" {
			return nil
		}
		if info.IsDir() {
			return os.MkdirAll(dst, 0o755)
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		src, err := info.Open()
		if err != nil {
			return err
		}
		defer src.Close()
		out, err := createOutputFile(dst, 0o644)
		if err != nil {
			return err
		}
		n, copyErr := io.CopyBuffer(out, cancelReader{r: src, p: p}, make([]byte, consumeBuf))
		closeErr := out.Close()
		_ = n
		p.SetStatus("Extracting: " + filepath.Base(name))
		if copyErr != nil {
			_ = os.Remove(dst)
			return copyErr
		}
		if closeErr != nil {
			_ = os.Remove(dst)
			return closeErr
		}
		return nil
	}
	if err := extractor.Extract(ctx, stream, handler); err != nil {
		if errors.Is(err, fs.ErrPermission) {
			return fmt.Errorf("no permission to write to the destination folder: %w", err)
		}
		return err
	}
	if p.Cancel.Load() {
		return ErrCancelled
	}
	p.Done.Store(min64(base+size, p.Total.Load()))
	return nil
}

func extractCompressedStream(filename, dest string, decompressor archives.Decompressor, in io.Reader, p *Progress, size, base int64) error {
	p.SetStatus("Decompressing: " + filepath.Base(filename))
	reader, err := decompressor.OpenReader(in)
	if err != nil {
		return err
	}
	defer reader.Close()
	name := strings.TrimSuffix(filepath.Base(filename), filepath.Ext(filename))
	if name == "" || name == "." {
		return fmt.Errorf("invalid output file name")
	}
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}
	out, err := createOutputFile(filepath.Join(dest, name), 0o644)
	if err != nil {
		return err
	}
	outputPath := filepath.Join(dest, name)
	_, copyErr := io.CopyBuffer(out, cancelReader{r: reader, p: p}, make([]byte, consumeBuf))
	closeErr := out.Close()
	if copyErr != nil {
		_ = os.Remove(outputPath)
		return copyErr
	}
	if closeErr != nil {
		_ = os.Remove(outputPath)
		return closeErr
	}
	p.Done.Store(min64(base+size, p.Total.Load()))
	return nil
}

type zipReadTracker struct {
	f           *os.File
	p           *Progress
	mu          sync.Mutex
	sparse      bool
	active      bool
	start, end  int64
	lastReadEnd int64
	freedUntil  int64
	sequential  bool
}

func (t *zipReadTracker) begin(start, end int64) {
	t.mu.Lock()
	t.active = true
	t.start, t.end = start, end
	t.lastReadEnd = start
	t.freedUntil = start
	t.sequential = true
	t.mu.Unlock()
}

func (t *zipReadTracker) finish() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.active && t.sparse && t.end > t.freedUntil {
		alignedPunchRange(t.f, t.freedUntil, t.end, t.p)
	}
	t.active = false
}

func (t *zipReadTracker) abort() {
	t.mu.Lock()
	t.active = false
	t.mu.Unlock()
}

func (t *zipReadTracker) ReadAt(b []byte, off int64) (int, error) {
	n, err := t.f.ReadAt(b, off)
	if n <= 0 {
		return n, err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.active || off+int64(n) <= t.start || off >= t.end {
		return n, err
	}
	lo := off
	if lo < t.start {
		lo = t.start
	}
	hi := off + int64(n)
	if hi > t.end {
		hi = t.end
	}
	if hi <= lo {
		return n, err
	}
	used := hi - lo
	current := t.p.Done.Load()
	t.p.Done.Store(min64(current+used, t.p.Total.Load()))
	// archive/zip reads each member as a sequential SectionReader. If a backwards
	// read is detected, nothing more is freed until the member is validated.
	if lo < t.lastReadEnd {
		t.sequential = false
	} else if hi > t.lastReadEnd {
		t.lastReadEnd = hi
	}
	if t.sparse && t.sequential && t.lastReadEnd-t.freedUntil > consumeMargin+consumeBlock {
		upTo := t.lastReadEnd - consumeMargin
		before := t.p.Freed.Load()
		alignedPunchRange(t.f, t.freedUntil, upTo, t.p)
		t.freedUntil += t.p.Freed.Load() - before
	}
	return n, err
}

func extractZIPProgressive(filename, dest string, p *Progress, size, base int64) error {
	var f *os.File
	var err error
	if p.Destructive {
		f, err = os.OpenFile(filename, os.O_RDWR, 0)
	} else {
		f, err = os.Open(filename)
	}
	if err != nil {
		return err
	}
	defer f.Close()
	tracker := &zipReadTracker{f: f, p: p}
	zr, err := zip.NewReader(tracker, size)
	if err != nil {
		return fmt.Errorf("damaged or unsupported ZIP: %w", err)
	}
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}
	sparse := p.Destructive && enableSparse(f)

	type zipItem struct {
		file        *zip.File
		offset, end int64
		dst         string
		name        string
	}
	items := make([]zipItem, 0, len(zr.File))
	var ranges []byteRange
	for _, zf := range zr.File {
		item := zipItem{file: zf, name: zf.Name}
		if zf.FileInfo().IsDir() {
			item.dst, err = archiveDestination(dest, zf.Name)
			if err != nil {
				return err
			}
			items = append(items, item)
			continue
		}
		dst, e := archiveDestination(dest, zf.Name)
		if e != nil {
			return e
		}
		item.dst = dst
		if dst != "" && zf.Mode().IsRegular() && zf.CompressedSize64 > 0 {
			off, e := zf.DataOffset()
			if e != nil {
				return fmt.Errorf("could not locate the content of %s: %w", zf.Name, e)
			}
			end := off + int64(zf.CompressedSize64)
			if off < 0 || end < off || end > size {
				return fmt.Errorf("ZIP data out of bounds: %s", zf.Name)
			}
			item.offset, item.end = off, end
			ranges = append(ranges, byteRange{off, end})
		}
		items = append(items, item)
	}
	// Free nothing if entries overlap their data: some damaged or deliberately
	// crafted ZIPs can reuse offsets.
	sort.Slice(ranges, func(i, j int) bool { return ranges[i].start < ranges[j].start })
	for i := 1; i < len(ranges); i++ {
		if ranges[i].start < ranges[i-1].end {
			sparse = false
			break
		}
	}
	tracker.sparse = sparse

	for _, item := range items {
		if p.Cancel.Load() {
			return ErrCancelled
		}
		zf := item.file
		if item.dst == "" {
			continue
		}
		if zf.FileInfo().IsDir() {
			if err := os.MkdirAll(item.dst, 0o755); err != nil {
				return err
			}
			continue
		}
		if !zf.Mode().IsRegular() {
			// Do not create links or devices. Their data blocks are no longer
			// needed by any later entry.
			if sparse && item.end > item.offset {
				alignedPunchRange(f, item.offset, item.end, p)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(item.dst), 0o755); err != nil {
			return err
		}
		p.SetStatus("Extracting: " + filepath.Base(item.name))
		if item.end > item.offset {
			tracker.begin(item.offset, item.end)
		}
		rc, err := zf.Open()
		if err != nil {
			tracker.abort()
			return err
		}
		mode := zf.Mode().Perm()
		if mode == 0 {
			mode = 0o644
		}
		out, err := createOutputFile(item.dst, mode)
		if err != nil {
			rc.Close()
			tracker.abort()
			return err
		}
		n, copyErr := io.CopyBuffer(out, cancelReader{r: rc, p: p}, make([]byte, consumeBuf))
		readerCloseErr := rc.Close()
		outCloseErr := out.Close()
		if copyErr != nil {
			tracker.abort()
			_ = os.Remove(item.dst)
			return copyErr
		}
		if readerCloseErr != nil {
			tracker.abort()
			_ = os.Remove(item.dst)
			return readerCloseErr
		}
		if outCloseErr != nil {
			tracker.abort()
			_ = os.Remove(item.dst)
			return outCloseErr
		}
		p.SetStatus("Freeing already extracted data: " + filepath.Base(item.name))
		tracker.finish()
		_ = n
		if !zf.Modified.IsZero() {
			_ = os.Chtimes(item.dst, zf.Modified, zf.Modified)
		}
	}
	p.SetStatus("Finishing ZIP file...")
	p.Done.Store(min64(base+size, p.Total.Load()))
	return nil
}

type sevenZipReadRun struct {
	start, end int64
}

type sevenZipTracker struct {
	f                  *os.File
	p                  *Progress
	dataStart, dataEnd int64
	active             atomic.Int64
	mu                 sync.Mutex
	runs               map[int][]*sevenZipReadRun
}

func (t *sevenZipTracker) ReadAt(b []byte, off int64) (int, error) {
	n, err := t.f.ReadAt(b, off)
	if n <= 0 {
		return n, err
	}
	sid := int(t.active.Load())
	if sid < 0 {
		return n, err
	}
	start, end := off, off+int64(n)
	if start < t.dataStart {
		start = t.dataStart
	}
	if end > t.dataEnd {
		end = t.dataEnd
	}
	if end <= start {
		return n, err
	}

	// 7z uses ReaderAt/Seek and may go back to earlier positions. That is why a
	// stream is not punched while it is being decoded. The ranges actually read are
	// recorded and freed when the last member that depends on that stream is done
	// (solid groups included).
	t.mu.Lock()
	previousBytes := int64(0)
	for _, run := range t.runs[sid] {
		previousBytes += run.end - run.start
	}
	runs := append(t.runs[sid], &sevenZipReadRun{start: start, end: end})
	sort.Slice(runs, func(i, j int) bool { return runs[i].start < runs[j].start })
	merged := make([]*sevenZipReadRun, 0, len(runs))
	for _, current := range runs {
		if len(merged) == 0 || current.start > merged[len(merged)-1].end {
			merged = append(merged, current)
			continue
		}
		last := merged[len(merged)-1]
		if current.end > last.end {
			last.end = current.end
		}
	}
	t.runs[sid] = merged
	var uniqueBytes int64
	for _, run := range merged {
		uniqueBytes += run.end - run.start
	}
	delta := uniqueBytes - previousBytes
	t.mu.Unlock()
	if delta > 0 {
		t.p.Done.Add(delta)
		if t.p.Done.Load() > t.p.Total.Load() {
			t.p.Done.Store(t.p.Total.Load())
		}
	}
	return n, err
}

func (t *sevenZipTracker) releaseStream(stream int) {
	t.mu.Lock()
	runs := append([]*sevenZipReadRun(nil), t.runs[stream]...)
	delete(t.runs, stream)
	t.mu.Unlock()
	for _, run := range runs {
		if run.end > run.start {
			alignedPunchRange(t.f, run.start, run.end, t.p)
		}
	}
}

func sevenZipPackedRange(f *os.File, size int64) (int64, int64, error) {
	limit := size
	if limit > 1<<20+32 {
		limit = 1<<20 + 32
	}
	buf := make([]byte, limit)
	n, err := f.ReadAt(buf, 0)
	if err != nil && err != io.EOF {
		return 0, 0, err
	}
	buf = buf[:n]
	sig := []byte{'7', 'z', 0xBC, 0xAF, 0x27, 0x1C}
	idx := -1
	for i := 0; i+32 <= len(buf); i++ {
		if string(buf[i:i+6]) == string(sig) {
			idx = i
			break
		}
	}
	if idx < 0 {
		return 0, 0, fmt.Errorf("7z header not found")
	}
	start := int64(idx + 32)
	offset := binary.LittleEndian.Uint64(buf[idx+12 : idx+20])
	if offset > uint64(size) || start+int64(offset) > size {
		return 0, 0, fmt.Errorf("7z header out of bounds")
	}
	return start, start + int64(offset), nil
}

func extract7zProgressive(filename, dest string, p *Progress, size, base int64) error {
	var f *os.File
	var err error
	if p.Destructive {
		f, err = os.OpenFile(filename, os.O_RDWR, 0)
	} else {
		f, err = os.Open(filename)
	}
	if err != nil {
		return err
	}
	defer f.Close()
	dataStart, dataEnd, err := sevenZipPackedRange(f, size)
	if err != nil {
		return err
	}
	tracker := &sevenZipTracker{f: f, p: p, dataStart: dataStart, dataEnd: dataEnd, runs: make(map[int][]*sevenZipReadRun)}
	tracker.active.Store(-1)
	zr, err := sevenzip.NewReader(tracker, size)
	if err != nil {
		return fmt.Errorf("damaged, encrypted or unsupported 7z: %w", err)
	}
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}
	sparse := p.Destructive && enableSparse(f)
	counts := make(map[int]int)
	for _, zf := range zr.File {
		fi := zf.FileInfo()
		if !fi.IsDir() && zf.UncompressedSize > 0 {
			counts[zf.Stream]++
		}
	}
	done := make(map[int]int)
	buf := make([]byte, consumeBuf)
	for _, zf := range zr.File {
		if p.Cancel.Load() {
			return ErrCancelled
		}
		fi := zf.FileInfo()
		dst, err := archiveDestination(dest, zf.Name)
		if err != nil {
			return err
		}
		if dst == "" {
			continue
		}
		if fi.IsDir() {
			if err := os.MkdirAll(dst, 0o755); err != nil {
				return err
			}
			continue
		}
		if !fi.Mode().IsRegular() {
			// Links and devices are not created. Their content is consumed so the
			// decoder moves consistently through a solid stream.
			if zf.UncompressedSize > 0 {
				tracker.active.Store(int64(zf.Stream))
				rc, openErr := zf.Open()
				if openErr != nil {
					tracker.active.Store(-1)
					return openErr
				}
				_, copyErr := io.CopyBuffer(io.Discard, cancelReader{r: rc, p: p}, buf)
				closeErr := rc.Close()
				tracker.active.Store(-1)
				if copyErr != nil {
					return copyErr
				}
				if closeErr != nil {
					return closeErr
				}
				done[zf.Stream]++
				if done[zf.Stream] >= counts[zf.Stream] && sparse {
					p.SetStatus("Freeing extracted 7z stream...")
					tracker.releaseStream(zf.Stream)
				}
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		p.SetStatus("Extracting: " + filepath.Base(zf.Name))
		tracker.active.Store(int64(zf.Stream))
		rc, err := zf.Open()
		if err != nil {
			tracker.active.Store(-1)
			return err
		}
		mode := fi.Mode().Perm()
		if mode == 0 {
			mode = 0o644
		}
		out, err := createOutputFile(dst, mode)
		if err != nil {
			rc.Close()
			tracker.active.Store(-1)
			return err
		}
		n, copyErr := io.CopyBuffer(out, cancelReader{r: rc, p: p}, buf)
		rcErr := rc.Close()
		outErr := out.Close()
		tracker.active.Store(-1)
		if copyErr != nil {
			_ = os.Remove(dst)
			return copyErr
		}
		if rcErr != nil {
			_ = os.Remove(dst)
			return rcErr
		}
		if outErr != nil {
			_ = os.Remove(dst)
			return outErr
		}
		_ = n
		if !zf.Modified.IsZero() {
			_ = os.Chtimes(dst, zf.Modified, zf.Modified)
		}
		if zf.UncompressedSize > 0 {
			done[zf.Stream]++
			if done[zf.Stream] >= counts[zf.Stream] && sparse {
				// A solid stream may contain many files. Its blocks are only freed
				// once the last member has been completed.
				p.SetStatus("Freeing extracted 7z stream...")
				tracker.releaseStream(zf.Stream)
			}
		}
	}
	p.SetStatus("Finishing 7z file...")
	p.Done.Store(min64(base+size, p.Total.Load()))
	return nil
}
