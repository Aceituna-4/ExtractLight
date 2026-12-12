package main

import (
	"archive/zip"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/bodgit/sevenzip"
)

// ---- User options -------------------------------------------------------

// Options are the few settings that are worth remembering. They live in a
// plain text file next to the language choice and never leave the computer.
type Options struct {
	OpenFolder bool           // offer/open the result folder when done
	Sound      bool           // play a short sound when finished
	Conflict   ConflictAction // what to do when a file already exists
}

func defaultOptions() Options {
	return Options{OpenFolder: false, Sound: false, Conflict: ConflictAsk}
}

func optionsFile() string {
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		return ""
	}
	return filepath.Join(dir, "ExtractLight", "options")
}

func parseOptions(text string) Options {
	o := defaultOptions()
	for _, line := range strings.Split(text, "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		switch strings.TrimSpace(k) {
		case "open_folder":
			o.OpenFolder = v == "1"
		case "sound":
			o.Sound = v == "1"
		case "conflict":
			o.Conflict = parseConflict(v)
		}
	}
	return o
}

func (o Options) String() string {
	b2i := func(b bool) string {
		if b {
			return "1"
		}
		return "0"
	}
	return fmt.Sprintf("open_folder=%s\nsound=%s\nconflict=%s\n", b2i(o.OpenFolder), b2i(o.Sound), o.Conflict)
}

func loadOptions() Options {
	f := optionsFile()
	if f == "" {
		return defaultOptions()
	}
	data, err := os.ReadFile(f)
	if err != nil {
		return defaultOptions()
	}
	return parseOptions(string(data))
}

func saveOptions(o Options) error {
	f := optionsFile()
	if f == "" {
		return errorf("err.no_config_dir")
	}
	if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
		return err
	}
	return os.WriteFile(f, []byte(o.String()), 0o644)
}

// ---- Existing files -----------------------------------------------------

type ConflictAction int

const (
	ConflictAsk ConflictAction = iota
	ConflictKeepBoth
	ConflictSkip
	ConflictOverwrite
)

func (c ConflictAction) String() string {
	switch c {
	case ConflictKeepBoth:
		return "keep"
	case ConflictSkip:
		return "skip"
	case ConflictOverwrite:
		return "overwrite"
	}
	return "ask"
}

func parseConflict(s string) ConflictAction {
	switch s {
	case "keep":
		return ConflictKeepBoth
	case "skip":
		return ConflictSkip
	case "overwrite":
		return ConflictOverwrite
	}
	return ConflictAsk
}

// conflictState remembers an "apply to all" choice for the rest of the run.
type conflictState struct {
	mu     sync.Mutex
	policy ConflictAction
}

// resolveConflict decides what to do with an existing file. Without a way to
// ask, the safe choice is to keep both.
func (p *Progress) resolveConflict(path string) ConflictAction {
	p.conflict.mu.Lock()
	defer p.conflict.mu.Unlock()
	if p.conflict.policy != ConflictAsk {
		return p.conflict.policy
	}
	if p.AskConflict == nil {
		return ConflictKeepBoth
	}
	action, all, ok := p.AskConflict(path)
	if !ok {
		p.Cancel.Store(true)
		return ConflictSkip
	}
	if all {
		p.conflict.policy = action
	}
	return action
}

// uniqueName returns "name (2).ext", "name (3).ext"... for a path that exists.
func uniqueName(path string) string {
	dir, base := filepath.Split(path)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	for i := 2; ; i++ {
		cand := filepath.Join(dir, fmt.Sprintf("%s (%d)%s", stem, i, ext))
		if _, err := os.Lstat(cand); os.IsNotExist(err) {
			return cand
		}
	}
}

// createOutputFile opens the destination for writing. When the file already
// exists the conflict policy decides. It returns the path finally used; an
// empty path means the file is skipped and the returned file discards the data
// (so the reader still advances and space is still freed in destructive mode).
func createOutputFile(p *Progress, filename string, mode os.FileMode) (*os.File, string, error) {
	for {
		f, err := os.OpenFile(filename, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
		if err == nil {
			p.Files.Add(1)
			return f, filename, nil
		}
		if !os.IsExist(err) {
			return nil, "", err
		}
		switch p.resolveConflict(filename) {
		case ConflictSkip:
			p.Skipped.Add(1)
			null, nerr := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
			return null, "", nerr
		case ConflictOverwrite:
			if st, serr := os.Lstat(filename); serr == nil && st.IsDir() {
				return nil, "", errorf("err.exists_in_dest", filepath.Base(filename))
			}
			f, err := os.OpenFile(filename, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
			if err == nil {
				p.Files.Add(1)
			}
			return f, filename, err
		default:
			filename = uniqueName(filename)
		}
	}
}

// wrote records the bytes of a file that was really written.
func (p *Progress) wrote(finalPath string, n int64) {
	if finalPath != "" && n > 0 {
		p.Written.Add(n)
	}
}

// ---- Smart folder -------------------------------------------------------

// flattenSingleRoot avoids "Photos\Photos\": when the folder we just created
// holds only one directory with the same name, its contents move up a level.
func flattenSingleRoot(dest string) bool {
	entries, err := os.ReadDir(dest)
	if err != nil || len(entries) != 1 || !entries[0].IsDir() {
		return false
	}
	if !strings.EqualFold(entries[0].Name(), filepath.Base(dest)) {
		return false
	}
	tmp := dest + ".extractlight-tmp"
	if _, err := os.Lstat(tmp); err == nil {
		return false
	}
	if os.Rename(dest, tmp) != nil {
		return false
	}
	inner := filepath.Join(tmp, entries[0].Name())
	if os.Rename(inner, dest) != nil {
		_ = os.Rename(tmp, dest) // put everything back
		return false
	}
	_ = os.Remove(tmp)
	return true
}

// ---- Space check --------------------------------------------------------

// uncompressedSize returns the total size once extracted, when it can be read
// cheaply from the archive index (ZIP and 7z). ok is false otherwise.
func uncompressedSize(path string) (int64, bool) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".zip":
		r, err := zip.OpenReader(path)
		if err != nil {
			return 0, false
		}
		defer r.Close()
		var total uint64
		for _, f := range r.File {
			total += f.UncompressedSize64
		}
		return int64(total), true
	case ".7z":
		r, err := sevenzip.OpenReader(path)
		if err != nil {
			return 0, false
		}
		defer r.Close()
		var total uint64
		for _, f := range r.File {
			total += f.UncompressedSize
		}
		return int64(total), true
	}
	return 0, false
}

// existingParent walks up to a directory that exists, to ask the disk about it.
func existingParent(path string) string {
	for {
		if st, err := os.Stat(path); err == nil && st.IsDir() {
			return path
		}
		parent := filepath.Dir(path)
		if parent == path {
			return path
		}
		path = parent
	}
}

// checkSpace returns the shortfall for a job: needed bytes and free bytes when
// the extraction would not fit. ok is false when nothing could be determined.
func checkSpace(path, dest string, destructive bool) (need, free int64, short bool) {
	size, ok := uncompressedSize(path)
	if !ok {
		return 0, 0, false
	}
	if destructive {
		// The archive is consumed while it is read, so only the difference
		// plus a small safety margin has to be free up front.
		if st, err := os.Stat(path); err == nil {
			size -= st.Size()
		}
		size += 64 << 20
	}
	if size <= 0 {
		return 0, 0, false
	}
	free, ok = freeSpace(existingParent(dest))
	if !ok {
		return 0, 0, false
	}
	return size, free, size > free
}
