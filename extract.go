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

var ErrCancelled = errors.New("extracción cancelada")

// Progress comparte el estado entre el motor y la ventana.
type Progress struct {
	Total            atomic.Int64 // bytes totales del trabajo tradicional
	Done             atomic.Int64 // bytes procesados
	Freed            atomic.Int64 // bytes lógicos/espacio liberados
	ItemsDone        atomic.Int64 // miembros terminados en el modo RAR reescrito
	ItemsTotal       atomic.Int64 // miembros totales en el modo RAR reescrito
	ItemProgress     atomic.Int64 // milésimas de avance del miembro actual (0..1000)
	ArchiveTotal     atomic.Int64 // tamaño lógico inicial del RAR
	ArchiveRemaining atomic.Int64 // tamaño lógico actual del RAR
	Cancel           atomic.Bool
	Destructive      bool  // si es true, el origen se consume progresivamente y se elimina al completar
	base             int64 // bytes de RAR de los archivos ya terminados
	mu               sync.Mutex
	status           string
}

func (p *Progress) SetStatus(s string) { p.mu.Lock(); p.status = s; p.mu.Unlock() }
func (p *Progress) Status() string     { p.mu.Lock(); defer p.mu.Unlock(); return p.status }

const (
	// El espacio se devuelve al disco casi a la vez que se lee: cada 1 MB leído se
	// libera lo anterior, dejando solo un pequeño margen por detrás del lector.
	punchStep   = 1 << 20
	punchMargin = 256 << 10
	readBuffer  = 64 << 10
)

// consumeFS abre los volúmenes del RAR y va devolviendo al disco lo ya leído.
type consumeFS struct {
	p        *Progress
	mu       sync.Mutex
	maxPos   map[string]int64
	opened   []string
	sparse   atomic.Bool // algún volumen admitió liberar espacio
	armed    atomic.Bool // solo se libera espacio cuando es seguro (ver Extract)
	noSparse bool        // solo medir lecturas; el archivo se reescribirá con Rar.exe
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
		cf.sparse = false // si falla, se sigue extrayendo sin liberar
		cf.c.sparse.Store(false)
		cf.c.p.SetStatus("No se pudo liberar más espacio en este disco; la extracción continúa.")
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

// volumeSet devuelve los volúmenes conocidos del archivo para calcular el total.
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

// TotalSize suma el tamaño de todos los volúmenes de un RAR.
func TotalSize(rarPath string) int64 {
	var total int64
	for _, v := range volumeSet(rarPath) {
		if st, e := os.Stat(v); e == nil {
			total += st.Size()
		}
	}
	return total
}

// CheckPassword mira si el RAR necesita contraseña y si la dada es válida.
// Solo lee, no libera nada. need=true significa que hay que pedirla (o repetirla).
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
			// comprobación rápida: leer un poco; con RAR5 una clave mala falla aquí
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

// Extract descomprime rarPath en dest liberando el espacio del RAR conforme avanza.
// Si todo va bien y se pudo liberar espacio, el RAR (ya vaciado) se borra.
// Con contraseña, no se libera nada hasta que el primer archivo sale entero y con
// el CRC correcto, para que una contraseña mala no destruya el RAR.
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
		p.SetStatus("Extrayendo RAR; el original se conservará...")
	} else if cfs.sparse.Load() {
		p.SetStatus("Extrayendo y liberando espacio del RAR en tiempo real...")
	} else {
		p.SetStatus("Extrayendo. Este disco no permite liberar bloques progresivamente; el RAR se eliminará al finalizar.")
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
			continue // enlaces simbólicos y copias: se omiten por seguridad
		}
		p.SetStatus("Extrayendo: " + filepath.Base(full))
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
		cfs.armed.Store(true) // primer archivo correcto: la contraseña es buena
	}
	rr.Close()

	p.base += total
	p.Done.Store(p.base)
	if !p.Destructive {
		p.SetStatus("Extracción completada; archivo original conservado.")
		return nil
	}
	// En modo destructivo se elimina el resto del conjunto tras completar y validar
	// todos los miembros. Los bloques ya perforados no se contabilizan dos veces.
	p.SetStatus("Liberando el espacio restante del RAR...")
	for _, f := range volumeSet(rarPath) {
		if _, statErr := os.Stat(f); statErr == nil {
			if removeErr := os.Remove(f); removeErr != nil && !os.IsNotExist(removeErr) {
				return fmt.Errorf("la extracción terminó, pero no se pudo eliminar el comprimido %s: %w", filepath.Base(f), removeErr)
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
	// Tras una extracción correcta se elimina cualquier resto no perforado.
	// Se contabiliza el tamaño lógico que ya no ocupa el archivo, descontando
	// los bloques recuperados en streaming para no sumar dos veces.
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
		return errors.New("contraseña incorrecta o que falta")
	}
	return fmt.Errorf("%w", err)
}
