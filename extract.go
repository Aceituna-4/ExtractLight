package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/nwaples/rardecode/v2"
)

var ErrCancelled = errors.New("extraction cancelled")

// Progress shares state between the engine and the window.
type Progress struct {
	Total            atomic.Int64 // total bytes of the regular job
	Done             atomic.Int64 // bytes processed
	Freed            atomic.Int64 // logical bytes / space freed
	ItemsDone        atomic.Int64 // members finished in rewritten-RAR mode
	ItemsTotal       atomic.Int64 // total members in rewritten-RAR mode
	ItemProgress     atomic.Int64 // progress of the current member in thousandths (0..1000)
	ArchiveTotal     atomic.Int64 // initial logical size of the RAR
	ArchiveRemaining atomic.Int64 // current logical size of the RAR
	Cancel           atomic.Bool
	Destructive      bool  // if true, the source is progressively consumed and deleted on completion
	base             int64 // RAR bytes of the files already finished
	mu               sync.Mutex
	status           string
}

func (p *Progress) SetStatus(s string) { p.mu.Lock(); p.status = s; p.mu.Unlock() }
func (p *Progress) Status() string     { p.mu.Lock(); defer p.mu.Unlock(); return p.status }

const (
	// Space is returned to disk almost as it is read: every 1 MB read frees what
	// came before, leaving only a small margin behind the reader.
	punchStep   = 1 << 20
	punchMargin = 256 << 10
	readBuffer  = 64 << 10
)

// consumeFS opens the RAR volumes and returns what has been read to the disk.
type consumeFS struct {
	p        *Progress
	mu       sync.Mutex
	maxPos   map[string]int64
	opened   []string
	sparse   atomic.Bool // some volume allowed freeing space
	armed    atomic.Bool // space is only freed when it is safe (see Extract)
	noSparse bool        // only measure reads; the file will be rewritten with Rar.exe
}

func (c *consumeFS) Open(name string) (fs.File, error) {
	var f *os.File
	var err error
	writable := false
	if c.p.Destructive {
		f, err = os.OpenFile(name, os.O_RDWR, 0)
		writable = err == nil
	} else {
		f, err = os.Open(name)
	}
	if err != nil {
		f, err = os.Open(name)
		if err != nil {
			return nil, err
		}
	}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	cf := &consumeFile{c: c, f: f, name: name, size: st.Size()}
	if writable && !c.noSparse && enableSparse(f) {
		cf.sparse = true
		c.sparse.Store(true)
	}
	c.mu.Lock()
	found := false
	for _, o := range c.opened {
		if o == name {
			found = true
		}
	}
	if !found {
		c.opened = append(c.opened, name)
	}
	c.mu.Unlock()
	return cf, nil
}

func (c *consumeFS) report(name string, pos int64) {
	c.mu.Lock()
	if pos > c.maxPos[name] {
		c.maxPos[name] = pos
	}
	var sum int64
	for _, v := range c.maxPos {
		sum += v
	}
	c.mu.Unlock()
	c.p.Done.Store(c.p.base + sum)
}

type consumeFile struct {
	c      *consumeFS
	f      *os.File
	name   string
	size   int64
	pos    int64
	freed  int64
	sparse bool
}

func (cf *consumeFile) Stat() (fs.FileInfo, error) { return cf.f.Stat() }

func (cf *consumeFile) Read(b []byte) (int, error) {
	if cf.c.p.Cancel.Load() {
		return 0, ErrCancelled
	}
	n, err := cf.f.Read(b)
	cf.pos += int64(n)
	cf.c.report(cf.name, cf.pos)
	if cf.sparse && cf.c.armed.Load() && cf.pos-punchMargin-cf.freed >= punchStep {
		cf.release(cf.pos - punchMargin)
	}
	return n, err
}

func (cf *consumeFile) release(upTo int64) {
	if upTo <= cf.freed {
		return
	}
	if err := punchHole(cf.f, cf.freed, upTo); err != nil {
		cf.sparse = false // on failure, keep extracting without freeing
		cf.c.sparse.Store(false)
		cf.c.p.SetStatus("Could not free more space on this disk; extraction continues.")
		return
	}
	cf.c.p.Freed.Add(upTo - cf.freed)
	cf.freed = upTo
}

func (cf *consumeFile) Close() error {
	if cf.sparse && cf.c.armed.Load() && cf.pos >= cf.size {
		cf.release(cf.size)
	}
	return cf.f.Close()
}

// volumeSet returns the known volumes of the archive to compute the total.
func volumeSet(rarPath string) []string {
	dir := filepath.Dir(rarPath)
	base := filepath.Base(rarPath)
	lower := strings.ToLower(base)
	var out []string
	if i := strings.LastIndex(lower, ".part"); i >= 0 && strings.HasSuffix(lower, ".rar") {
		prefix := base[:i]
		ents, _ := os.ReadDir(dir)
		re := regexp.MustCompile(`(?i)^` + regexp.QuoteMeta(prefix) + `\.part\d+\.rar$`)
		for _, e := range ents {
			if re.MatchString(e.Name()) {
				out = append(out, filepath.Join(dir, e.Name()))
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	out = []string{rarPath}
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	ents, _ := os.ReadDir(dir)
	re := regexp.MustCompile(`(?i)^` + regexp.QuoteMeta(stem) + `\.[rs]\d\d$`)
	for _, e := range ents {
		if re.MatchString(e.Name()) {
			out = append(out, filepath.Join(dir, e.Name()))
		}
	}
	return out
}

func safeRel(name string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	rel := strings.TrimPrefix(path.Clean("/"+name), "/")
	rel = strings.NewReplacer(":", "_", "*", "_", "?", "_", "\"", "_", "<", "_", ">", "_", "|", "_").Replace(rel)
	return rel
}

type cancelReader struct {
	r io.Reader
	p *Progress
}

func (c cancelReader) Read(b []byte) (int, error) {
	if c.p.Cancel.Load() {
		return 0, ErrCancelled
	}
	return c.r.Read(b)
}

// TotalSize adds up the size of all volumes of a RAR.
func TotalSize(rarPath string) int64 {
	var total int64
	for _, v := range volumeSet(rarPath) {
		if st, e := os.Stat(v); e == nil {
			total += st.Size()
		}
	}
	return total
}

// CheckPassword checks whether the RAR needs a password and whether the given one works.
// It only reads and frees nothing. need=true means it must be asked for (again).
func CheckPassword(rarPath, password string) (need bool, err error) {
	opts := []rardecode.Option{rardecode.BufferSize(readBuffer)}
	if password != "" {
		opts = append(opts, rardecode.Password(password))
	}
	rr, err := rardecode.OpenReader(rarPath, opts...)
	if err != nil {
		if isPasswordErr(err) {
			return true, nil
		}
		return false, explain(err)
	}
	defer rr.Close()
	for {
		h, e := rr.Next()
		if e == io.EOF {
			return false, nil
		}
		if e != nil {
			if isPasswordErr(e) {
				return true, nil
			}
			return false, explain(e)
		}
		if h.IsDir {
			continue
		}
		if h.Encrypted && password == "" {
			return true, nil
		}
		if h.Encrypted {
			// quick check: read a little; with RAR5 a bad key fails here
			if _, e := io.CopyN(io.Discard, rr, 64<<10); e != nil && e != io.EOF {
				if isPasswordErr(e) {
					return true, nil
				}
			}
		}
		return false, nil
	}
}

func isPasswordErr(err error) bool {
	return errors.Is(err, rardecode.ErrArchiveEncrypted) ||
		errors.Is(err, rardecode.ErrArchivedFileEncrypted) ||
		errors.Is(err, rardecode.ErrBadPassword)
}

// Extract unpacks rarPath into dest, freeing the RAR's space as it goes.
// If all goes well and space could be freed, the (already emptied) RAR is deleted.
// With a password, nothing is freed until the first file comes out whole and with
// a correct CRC, so that a wrong password does not destroy the RAR.
func Extract(rarPath, dest, password string, p *Progress) (err error) {
	total := TotalSize(rarPath)
	freedAtStart := p.Freed.Load()
	if err = os.MkdirAll(dest, 0o755); err != nil {
		return err
	}

	cfs := &consumeFS{p: p, maxPos: map[string]int64{}, noSparse: !p.Destructive}
	opts := []rardecode.Option{rardecode.FileSystem(cfs), rardecode.MaxDictionarySize(8 << 30), rardecode.BufferSize(readBuffer)}
	if password != "" {
		opts = append(opts, rardecode.Password(password))
	}
	cfs.armed.Store(p.Destructive && password == "")
	rr, err := rardecode.OpenReader(rarPath, opts...)
	if err != nil {
		return explain(err)
	}
	defer rr.Close()
	if !p.Destructive {
		p.SetStatus("Extracting RAR; the original will be kept...")
	} else if cfs.sparse.Load() {
		p.SetStatus("Extracting and freeing the RAR's space in real time...")
	} else {
		p.SetStatus("Extracting. This disk cannot free blocks progressively; the RAR will be deleted at the end.")
	}

	buf := make([]byte, 1<<20)
	for {
		h, e := rr.Next()
		if e == io.EOF {
			break
		}
		if e != nil {
			return explain(e)
		}
		full, pathErr := archiveDestination(dest, h.Name)
		if pathErr != nil {
			return pathErr
		}
		if full == "" {
			continue
		}
		if h.IsDir {
			if e := os.MkdirAll(full, 0o755); e != nil {
				return e
			}
			continue
		}
		if h.LinkType != 0 {
			continue // symlinks and copies: skipped for safety
		}
		p.SetStatus("Extracting: " + filepath.Base(full))
		if e := os.MkdirAll(filepath.Dir(full), 0o755); e != nil {
			return e
		}
		out, e := createOutputFile(full, 0o644)
		if e != nil {
			return e
		}
		_, e = io.CopyBuffer(out, cancelReader{rr, p}, buf)
		cerr := out.Close()
		if e != nil {
			_ = os.Remove(full)
			return explain(e)
		}
		if cerr != nil {
			_ = os.Remove(full)
			return cerr
		}
		if !h.ModificationTime.IsZero() {
			os.Chtimes(full, h.ModificationTime, h.ModificationTime)
		}
		cfs.armed.Store(true) // first file is correct: the password is good
	}
	rr.Close()

	p.base += total
	p.Done.Store(p.base)
	if !p.Destructive {
		p.SetStatus("Extraction complete; original file kept.")
		return nil
	}
	// In destructive mode the rest of the set is deleted after all members have been
	// completed and validated. Blocks already punched are not counted twice.
	p.SetStatus("Freeing the remaining RAR space...")
	for _, f := range volumeSet(rarPath) {
		if _, statErr := os.Stat(f); statErr == nil {
			if removeErr := os.Remove(f); removeErr != nil && !os.IsNotExist(removeErr) {
				return fmt.Errorf("extraction finished, but the archive %s could not be deleted: %w", filepath.Base(f), removeErr)
			}
		} else if !os.IsNotExist(statErr) {
			return statErr
		}
	}
	alreadyFreed := p.Freed.Load() - freedAtStart
	if alreadyFreed < 0 {
		alreadyFreed = 0
	}
	if alreadyFreed > total {
		alreadyFreed = total
	}
	// After a successful extraction any unpunched remainder is deleted.
	// The logical size the file no longer takes up is counted, minus the blocks
	// recovered while streaming, so nothing is added twice.
	if remaining := total - alreadyFreed; remaining > 0 {
		p.Freed.Add(remaining)
	}
	return nil
}

func explain(err error) error {
	switch {
	case errors.Is(err, ErrCancelled):
		return ErrCancelled
	case isPasswordErr(err):
		return errors.New("wrong or missing password")
	}
	return fmt.Errorf("%w", err)
}
