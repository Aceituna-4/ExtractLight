package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/mholt/archives"
	"github.com/nwaples/rardecode/v2"
	"github.com/unxed/sevenzip"
)

// ConvertFormat is an output format offered by the archive converter.
type ConvertFormat string

const (
	ConvertZIP ConvertFormat = "zip"
	Convert7Z  ConvertFormat = "7z"
	ConvertTAR ConvertFormat = "tar"
	ConvertTGZ ConvertFormat = "tar.gz"
)

var convertFormats = []ConvertFormat{ConvertZIP, Convert7Z, ConvertTAR, ConvertTGZ}

func (f ConvertFormat) Ext() string {
	switch f {
	case ConvertZIP:
		return ".zip"
	case Convert7Z:
		return ".7z"
	case ConvertTAR:
		return ".tar"
	case ConvertTGZ:
		return ".tar.gz"
	}
	return ""
}

func (f ConvertFormat) Label() string {
	switch f {
	case ConvertZIP:
		return tr("convert.format.zip")
	case Convert7Z:
		return tr("convert.format.7z")
	case ConvertTAR:
		return tr("convert.format.tar")
	case ConvertTGZ:
		return tr("convert.format.targz")
	}
	return string(f)
}

// FormatForOutput picks the output format from the file name.
func FormatForOutput(output string) (ConvertFormat, bool) {
	lower := strings.ToLower(output)
	switch {
	case strings.HasSuffix(lower, ".tar.gz"), strings.HasSuffix(lower, ".tgz"):
		return ConvertTGZ, true
	case strings.HasSuffix(lower, ".zip"):
		return ConvertZIP, true
	case strings.HasSuffix(lower, ".7z"):
		return Convert7Z, true
	case strings.HasSuffix(lower, ".tar"):
		return ConvertTAR, true
	}
	return "", false
}

var (
	rePartNumber = regexp.MustCompile(`(?i)\.part\d+$`)
	reStemVolume = regexp.MustCompile(`(?i)\.[rs]\d\d$`)
)

// archiveStem returns a base name without the archive extension or volume suffix.
func archiveStem(name string) string {
	lower := strings.ToLower(name)
	for _, ext := range []string{
		".tar.gz", ".tar.bz2", ".tar.xz", ".tar.zst", ".tar.lz4",
		".tgz", ".tbz2", ".txz", ".rar", ".zip", ".7z", ".tar",
	} {
		if strings.HasSuffix(lower, ext) {
			name = name[:len(name)-len(ext)]
			break
		}
	}
	if loc := rePartNumber.FindStringIndex(name); loc != nil {
		name = name[:loc[0]]
	} else if loc := reStemVolume.FindStringIndex(name); loc != nil {
		name = name[:loc[0]]
	}
	if name == "" || name == "." {
		return "archive"
	}
	return name
}

func isRARSource(filename string) bool {
	if strings.EqualFold(filepath.Ext(filename), ".rar") {
		return true
	}
	f, err := os.Open(filename)
	if err != nil {
		return false
	}
	defer f.Close()
	var sig [6]byte
	if _, err := io.ReadFull(f, sig[:]); err != nil {
		return false
	}
	return bytes.Equal(sig[:], []byte{'R', 'a', 'r', '!', 0x1a, 0x07})
}

// resolveSourceFile turns a volume picked by the user into the first volume.
func resolveSourceFile(source string) string {
	if vols := firstVolumes([]string{source}); len(vols) > 0 {
		return vols[0]
	}
	return source
}

func samePath(a, b string) bool {
	a = filepath.Clean(a)
	b = filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

type convertEntry struct {
	Name    string
	Dir     bool
	Regular bool
	Size    int64
	ModTime time.Time
}

// convertVisitor receives each entry in archive order. For regular files r is
// only valid until the visitor returns.
type convertVisitor func(convertEntry, io.Reader) error

func rarOptions(password string) []rardecode.Option {
	opts := []rardecode.Option{
		rardecode.MaxDictionarySize(8 << 30),
		rardecode.BufferSize(readBuffer),
	}
	if password != "" {
		opts = append(opts, rardecode.Password(password))
	}
	return opts
}

func walkRAR(source, password string, p *Progress, visit convertVisitor) error {
	rr, err := rardecode.OpenReader(source, rarOptions(password)...)
	if err != nil {
		return explain(err)
	}
	defer rr.Close()
	for {
		if p.Cancel.Load() {
			return ErrCancelled
		}
		h, err := rr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return explain(err)
		}
		name := safeRel(h.Name)
		if name == "" {
			continue
		}
		if h.IsDir {
			if err := visit(convertEntry{Name: name, Dir: true, ModTime: h.ModificationTime}, nil); err != nil {
				return err
			}
			continue
		}
		if h.LinkType != 0 {
			continue // links are not copied into the converted archive
		}
		if h.UnKnownSize {
			return errorf("err.convert_size", h.Name)
		}
		e := convertEntry{Name: name, Regular: true, Size: h.UnPackedSize, ModTime: h.ModificationTime}
		if err := visit(e, rr); err != nil {
			return err
		}
	}
}

func walkGenericArchive(source, password string, p *Progress, needData bool, visit convertVisitor) error {
	f, err := os.Open(source)
	if err != nil {
		return err
	}
	defer f.Close()
	ctx := context.Background()
	format, stream, err := archives.Identify(ctx, filepath.Base(source), f)
	if err != nil {
		return errorf("err.unsupported", err)
	}
	if sz, ok := format.(archives.SevenZip); ok && password != "" {
		sz.Password = password
		format = sz
	}
	extractor, ok := format.(archives.Extractor)
	if !ok {
		return errorf("err.not_extractable", filepath.Base(source))
	}
	return extractor.Extract(ctx, stream, func(_ context.Context, info archives.FileInfo) error {
		if p.Cancel.Load() {
			return ErrCancelled
		}
		name := safeRel(strings.TrimSpace(info.NameInArchive))
		if name == "" {
			return nil
		}
		if info.IsDir() {
			return visit(convertEntry{Name: name, Dir: true, ModTime: info.ModTime()}, nil)
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		e := convertEntry{Name: name, Regular: true, Size: info.Size(), ModTime: info.ModTime()}
		if !needData {
			return visit(e, nil)
		}
		src, err := info.Open()
		if err != nil {
			return err
		}
		defer src.Close()
		return visit(e, src)
	})
}

func walkSource(source, password string, p *Progress, visit convertVisitor) error {
	if isRARSource(source) {
		return walkRAR(source, password, p, visit)
	}
	return walkGenericArchive(source, password, p, true, visit)
}

func scanSource(source, password string, p *Progress) (total, files int64, err error) {
	if isRARSource(source) {
		opts := []rardecode.Option{rardecode.MaxDictionarySize(8 << 30)}
		if password != "" {
			opts = append(opts, rardecode.Password(password))
		}
		list, err := rardecode.List(source, opts...)
		if err != nil {
			return 0, 0, explain(err)
		}
		for _, f := range list {
			if f.IsDir || f.LinkType != 0 || safeRel(f.Name) == "" {
				continue
			}
			if f.UnKnownSize {
				return 0, 0, errorf("err.convert_size", f.Name)
			}
			total += f.UnPackedSize
			files++
		}
		return total, files, nil
	}
	err = walkGenericArchive(source, password, p, false, func(e convertEntry, _ io.Reader) error {
		if e.Regular {
			total += e.Size
			files++
		}
		return nil
	})
	return total, files, err
}

// convertReader cancels on request and advances the progress as bytes pass.
type convertReader struct {
	r io.Reader
	p *Progress
}

func (c convertReader) Read(b []byte) (int, error) {
	if c.p.Cancel.Load() {
		return 0, ErrCancelled
	}
	n, err := c.r.Read(b)
	if n > 0 {
		for {
			cur := c.p.Done.Load()
			next := cur + int64(n)
			if total := c.p.Total.Load(); total > 0 && next > total {
				next = total
			}
			if c.p.Done.CompareAndSwap(cur, next) {
				break
			}
		}
	}
	return n, err
}

// 7-Zip attributes: unix mode in the high word, with the unix extension and
// DOS attribute flags in the low word.
const (
	sevenDirAttrs  = uint32(0x41ed<<16) | 0x8000 | 0x10 // drwxr-xr-x, directory
	sevenFileAttrs = uint32(0x81a4<<16) | 0x8000        // -rw-r--r--
)

type convertWriter struct {
	format    ConvertFormat
	file      *os.File
	dest      string
	temp      string
	overwrite bool
	zip       *zip.Writer
	tar       *tar.Writer
	gzip      *gzip.Writer
	seven     *sevenzip.Writer
	done      bool
}

func openConvertWriter(dest string, format ConvertFormat, overwrite bool) (*convertWriter, error) {
	w := &convertWriter{format: format, dest: dest, overwrite: overwrite}
	if overwrite {
		tmp, err := os.CreateTemp(filepath.Dir(dest), "."+filepath.Base(dest)+".*.tmp")
		if err != nil {
			return nil, err
		}
		_ = tmp.Chmod(0o644)
		w.file = tmp
		w.temp = tmp.Name()
	} else {
		f, err := createOutputFile(dest, 0o644)
		if err != nil {
			return nil, err
		}
		w.file = f
	}
	switch format {
	case ConvertZIP:
		w.zip = zip.NewWriter(w.file)
	case ConvertTAR:
		w.tar = tar.NewWriter(w.file)
	case ConvertTGZ:
		w.gzip = gzip.NewWriter(w.file)
		w.tar = tar.NewWriter(w.gzip)
	case Convert7Z:
		sw, err := sevenzip.NewWriter(w.file)
		if err != nil {
			w.Abort()
			return nil, err
		}
		w.seven = sw
	default:
		w.Abort()
		return nil, fmt.Errorf("unknown conversion format %q", format)
	}
	return w, nil
}

// Abort discards an unfinished archive. It is safe to call after Close.
func (w *convertWriter) Abort() {
	if w.done {
		return
	}
	w.done = true
	if w.file != nil {
		_ = w.file.Close()
	}
	if w.temp != "" {
		_ = os.Remove(w.temp)
	} else {
		_ = os.Remove(w.dest)
	}
}

func (w *convertWriter) AddDir(name string, mod time.Time) error {
	name = strings.TrimSuffix(name, "/")
	switch w.format {
	case ConvertZIP:
		hdr := &zip.FileHeader{Name: name + "/", Method: zip.Store, Modified: mod}
		hdr.SetMode(os.ModeDir | 0o755)
		_, err := w.zip.CreateHeader(hdr)
		return err
	case ConvertTAR, ConvertTGZ:
		return w.tar.WriteHeader(&tar.Header{
			Name:     name + "/",
			Mode:     0o755,
			Typeflag: tar.TypeDir,
			ModTime:  mod,
		})
	case Convert7Z:
		fw, err := w.seven.CreateHeader(&sevenzip.FileHeader{
			Name:       name,
			Modified:   mod,
			Attributes: sevenDirAttrs,
		})
		if err != nil {
			return err
		}
		return fw.Close()
	}
	return nil
}

func (w *convertWriter) AddFile(name string, size int64, mod time.Time, r io.Reader, p *Progress) error {
	cr := convertReader{r: r, p: p}
	buf := make([]byte, consumeBuf)
	switch w.format {
	case ConvertZIP:
		hdr := &zip.FileHeader{Name: name, Method: zip.Deflate, Modified: mod}
		hdr.SetMode(0o644)
		out, err := w.zip.CreateHeader(hdr)
		if err != nil {
			return err
		}
		_, err = io.CopyBuffer(out, cr, buf)
		return err
	case ConvertTAR, ConvertTGZ:
		hdr := &tar.Header{
			Name:     name,
			Mode:     0o644,
			Size:     size,
			Typeflag: tar.TypeReg,
			ModTime:  mod,
		}
		if err := w.tar.WriteHeader(hdr); err != nil {
			return err
		}
		n, err := io.CopyBuffer(w.tar, cr, buf)
		if err != nil {
			return err
		}
		if n != size {
			return fmt.Errorf("%s: expected %d bytes, got %d", name, size, n)
		}
		return nil
	case Convert7Z:
		sz := uint64(0)
		if size > 0 {
			sz = uint64(size)
		}
		out, err := w.seven.CreateHeader(&sevenzip.FileHeader{
			Name:             name,
			UncompressedSize: sz,
			Modified:         mod,
			Attributes:       sevenFileAttrs,
		})
		if err != nil {
			return err
		}
		_, copyErr := io.CopyBuffer(out, cr, buf)
		closeErr := out.Close()
		if copyErr != nil {
			return copyErr
		}
		return closeErr
	}
	return nil
}

func (w *convertWriter) Close() error {
	var err error
	switch w.format {
	case ConvertZIP:
		err = w.zip.Close()
	case ConvertTAR:
		err = w.tar.Close()
	case ConvertTGZ:
		if e := w.tar.Close(); e != nil {
			err = e
		}
		if e := w.gzip.Close(); err == nil && e != nil {
			err = e
		}
	case Convert7Z:
		err = w.seven.Close()
	}
	if cerr := w.file.Close(); err == nil && cerr != nil {
		err = cerr
	}
	w.done = true
	if err != nil {
		if w.temp != "" {
			_ = os.Remove(w.temp)
		} else {
			_ = os.Remove(w.dest)
		}
		return err
	}
	if w.temp != "" {
		if rerr := os.Rename(w.temp, w.dest); rerr != nil {
			_ = os.Remove(w.temp)
			return rerr
		}
	}
	return nil
}

// Convert writes source as a new archive in the requested format. The source
// archive is only read. Unless overwrite is true, an existing destination is
// never replaced, and a failed conversion leaves no partial output behind.
func Convert(source, dest string, format ConvertFormat, password string, overwrite bool, p *Progress) error {
	if format.Ext() == "" {
		return fmt.Errorf("unknown conversion format %q", format)
	}
	if p == nil {
		p = &Progress{}
	}
	source = resolveSourceFile(source)
	srcAbs, err := filepath.Abs(source)
	if err != nil {
		return err
	}
	dstAbs, err := filepath.Abs(dest)
	if err != nil {
		return err
	}
	if samePath(srcAbs, dstAbs) {
		return errorf("err.convert_same")
	}
	st, err := os.Stat(source)
	if err != nil {
		return err
	}
	if st.IsDir() {
		return errorf("err.not_extractable", filepath.Base(source))
	}

	p.SetStatus(tr("convert.preparing"))
	total, files, err := scanSource(source, password, p)
	if err != nil {
		if p.Cancel.Load() {
			return ErrCancelled
		}
		return err
	}
	if p.Cancel.Load() {
		return ErrCancelled
	}
	p.Total.Store(total)
	p.ItemsTotal.Store(files)
	p.ItemsDone.Store(0)
	p.Done.Store(0)

	out, err := openConvertWriter(dest, format, overwrite)
	if err != nil {
		return err
	}
	defer out.Abort()
	err = walkSource(source, password, p, func(e convertEntry, r io.Reader) error {
		if p.Cancel.Load() {
			return ErrCancelled
		}
		if e.Dir {
			return out.AddDir(e.Name, e.ModTime)
		}
		if !e.Regular {
			return nil
		}
		p.SetStatus(tr("status.converting", path.Base(e.Name)))
		if err := out.AddFile(e.Name, e.Size, e.ModTime, r, p); err != nil {
			return err
		}
		p.ItemsDone.Add(1)
		return nil
	})
	if err != nil {
		if errors.Is(err, ErrCancelled) || p.Cancel.Load() {
			return ErrCancelled
		}
		if errors.Is(err, fs.ErrPermission) {
			return errorf("err.no_permission", err)
		}
		return err
	}
	if p.Cancel.Load() {
		return ErrCancelled
	}
	p.SetStatus(tr("convert.finalizing"))
	if err := out.Close(); err != nil {
		return err
	}
	p.Done.Store(total)
	p.ItemsDone.Store(files)
	return nil
}

// requestSourcePassword asks for the password of an encrypted RAR archive.
func requestSourcePassword(source string) (string, bool) {
	source = resolveSourceFile(source)
	if !isRARSource(source) {
		return "", true
	}
	known := ""
	for {
		need, err := CheckPassword(source, known)
		if err != nil {
			showError(appName, filepath.Base(source)+": "+err.Error())
			return "", false
		}
		if !need {
			return known, true
		}
		msg := tr("password.prompt", filepath.Base(source))
		if known != "" {
			msg = tr("password.retry", msg)
		}
		pw, ok := askPassword(appName, msg)
		if !ok {
			return "", false
		}
		known = pw
	}
}

// convertAndReport runs the conversion with the progress window and shows the
// outcome.
func convertAndReport(source, dest string, format ConvertFormat, password string, overwrite bool) bool {
	title := appName + " - " + filepath.Base(source)
	err := runWithProgress(title, false, func(p *Progress) error {
		return Convert(source, dest, format, password, overwrite, p)
	})
	switch {
	case err == nil:
		showInfo(appName, tr("convert.done", dest))
		return true
	case errors.Is(err, ErrCancelled):
		showError(appName, tr("convert.cancelled"))
	default:
		showError(appName, tr("convert.errors", err.Error()))
	}
	return false
}

// runConvertCommand implements the "convert" command-line mode.
func runConvertCommand(source, dest string) {
	format, ok := FormatForOutput(dest)
	if !ok {
		showError(appName, tr("convert.unknown_output", filepath.Base(dest)))
		return
	}
	source = resolveSourceFile(source)
	if absSrc, err := filepath.Abs(source); err == nil {
		if absDst, err := filepath.Abs(dest); err == nil && samePath(absSrc, absDst) {
			showError(appName, tr("err.convert_same"))
			return
		}
	}
	overwrite := false
	if _, err := os.Stat(dest); err == nil {
		if !askYesNo(appName, tr("convert.confirm_replace", filepath.Base(dest))) {
			return
		}
		overwrite = true
	}
	pass, ok := requestSourcePassword(source)
	if !ok {
		return
	}
	convertAndReport(source, dest, format, pass, overwrite)
}
