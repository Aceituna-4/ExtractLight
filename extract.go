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
	"time"

	"github.com/nwaples/rardecode/v2"
)

var ErrCancelled = errors.New("extraction cancelled")

// Progress shares state between the extraction engine and the UI.
type Progress struct {
	Total            atomic.Int64 // total bytes of the regular workload
	Done             atomic.Int64 // processed bytes
	Freed            atomic.Int64 // logical bytes / disk space freed
	ItemsDone        atomic.Int64 // finished members in rewritten RAR mode
	ItemsTotal       atomic.Int64 // total members in rewritten RAR mode
	ItemProgress     atomic.Int64 // current member progress in thousandths (0..1000)
	ArchiveTotal     atomic.Int64 // initial logical RAR size
	ArchiveRemaining atomic.Int64 // current logical RAR size
	Cancel           atomic.Bool
	Paused           atomic.Bool
	Files            atomic.Int64 // files created
	Skipped          atomic.Int64 // files left alone because they already existed
	Written          atomic.Int64 // bytes written to disk
	AskConflict      func(path string) (action ConflictAction, all bool, ok bool)
	conflict         conflictState
	Destructive      bool  // when true, the source is consumed and removed on success
	base             int64 // RAR bytes of already finished files
	mu               sync.Mutex
	status           string
}

func (p *Progress) SetStatus(s string) { p.mu.Lock(); p.status = s; p.mu.Unlock() }
func (p *Progress) Status() string     { p.mu.Lock(); defer p.mu.Unlock(); return p.status }

const (
	// Space is returned to disk almost as soon as it is read: every 1 MB read
	// frees the previous data, leaving a small margin behind the reader.
	punchStep   = 1 << 20
	punchMargin = 256 << 10
	readBuffer  = 64 << 10
)

// consumeFS opens RAR volumes and returns already-read data to the disk.
type consumeFS struct {
	p        *Progress
	mu       sync.Mutex
	maxPos   map[string]int64
	opened   []string
	sparse   atomic.Bool // some volume allowed space to be freed
	armed    atomic.Bool // only free space when it is safe (see Extract)
	noSparse bool        // measure reads only; the file will be rewritten by Rar.exe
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
		cf.sparse = false // on failure, extraction continues without freeing
		cf.c.sparse.Store(false)
		cf.c.p.SetStatus(tr("status.no_free"))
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

// volumeSet returns the known volumes of the archive, used to compute the total.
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
	for c.p.Paused.Load() && !c.p.Cancel.Load() {
		time.Sleep(100 * time.Millisecond)
	}
	if c.p.Cancel.Load() {
		return 0, ErrCancelled
	}
	return c.r.Read(b)
}

// TotalSize adds up the size of every volume of a RAR set.
func TotalSize(rarPath string) int64 {
	var total int64
	for _, v := range volumeSet(rarPath) {
		if st, e := os.Stat(v); e == nil {
			total += st.Size()
		}
	}
	return total
}

// CheckPassword reports whether the RAR needs a password and whether the given
// one is valid. It only reads; nothing is freed. need=true means the password
// must be requested (or requested again).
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

// Extract unpacks rarPath into dest, freeing the RAR's space as it goes. If it
// completes and space could be freed, the emptied RAR is removed. With a
// password, nothing is freed until the first file has been written completely
// and its CRC is correct, so a bad password cannot destroy the archive.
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
		p.SetStatus(tr("status.rar_keep"))
	} else if cfs.sparse.Load() {
		p.SetStatus(tr("status.rar_free"))
	} else {
		p.SetStatus(tr("status.no_punch"))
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
			continue // symlinks and hard links are skipped for safety
		}
		p.SetStatus(tr("status.extracting", filepath.Base(full)))
		if e := os.MkdirAll(filepath.Dir(full), 0o755); e != nil {
			return e
		}
		out, final, e := createOutputFile(p, full, 0o644)
		if e != nil {
			return e
		}
		full = final
		n, e := io.CopyBuffer(out, cancelReader{rr, p}, buf)
		cerr := out.Close()
		if e != nil {
			_ = os.Remove(full)
			return explain(e)
		}
		if cerr != nil {
			_ = os.Remove(full)
			return cerr
		}
		p.wrote(full, n)
		if full != "" && !h.ModificationTime.IsZero() {
			os.Chtimes(full, h.ModificationTime, h.ModificationTime)
		}
		cfs.armed.Store(true) // first complete file: the password is valid
	}
	rr.Close()

	p.base += total
	p.Done.Store(p.base)
	if !p.Destructive {
		p.SetStatus(tr("status.done_keep"))
		return nil
	}
	// In destructive mode the rest of the set is removed after every member has
	// completed and validated. Blocks already punched are not counted twice.
	p.SetStatus(tr("status.freeing_rest"))
	for _, f := range volumeSet(rarPath) {
		if _, statErr := os.Stat(f); statErr == nil {
			if removeErr := os.Remove(f); removeErr != nil && !os.IsNotExist(removeErr) {
				return errorf("err.remove_failed", filepath.Base(f), removeErr)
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
	// After a successful extraction any unpunned remainder is deleted. The
	// logical size that the archive no longer occupies is accounted for, minus
	// the blocks already reclaimed in streaming so they are not double-counted.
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
		return errors.New(tr("err.bad_password"))
	}
	return fmt.Errorf("%w", err)
}
