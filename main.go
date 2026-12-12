package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"
)

const appName = "ExtractLight"
const appVersion = "1.8.0"
const supportURL = "https://ko-fi.com/aceituna_4"

func main() {
	runtime.LockOSThread() // Win32 dialogs must run on the main thread
	prepareUI()            // DPI before the first window, including the folder picker
	defer func() {
		if r := recover(); r != nil {
			showError(appName, tr("app.internal_error", r))
			os.Exit(1)
		}
	}()

	args := os.Args[1:]
	if len(args) == 0 {
		installOrUninstallInteractive()
		return
	}
	switch args[0] {
	case "install":
		if err := install(); err != nil {
			showError(appName, tr("install.error", err))
			os.Exit(1)
		}
		showInstallSuccess()
	case "uninstall":
		if err := uninstall(); err != nil {
			showError(appName, tr("uninstall.error", err))
			os.Exit(1)
		}
		showUninstallSuccess()
	default:
		mode, ok := ParseMode(args[0])
		if !ok {
			showError(appName, tr("cli.unknown", args[0]))
			os.Exit(2)
		}
		if len(args) < 2 {
			showError(appName, tr("cli.missing"))
			os.Exit(2)
		}
		// Explorer starts one process per selected file. Only the leader keeps
		// the whole batch and extracts it.
		files, leader := collectBatch(mode.ID, args[1:])
		if !leader {
			return
		}
		runExtraction(mode, files)
	}
}

var (
	reLaterPart = regexp.MustCompile(`(?i)^(.*)\.part0*([2-9]|[1-9]\d+)\.rar$`)
	reOldVolume = regexp.MustCompile(`(?i)^(.*)\.[rs]\d\d$`)
)

// firstVolumes converts paths to absolute, removes duplicates and replaces any
// single volume (.part2.rar, .r00...) with the first volume of its set.
func firstVolumes(files []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, f := range files {
		f, _ = filepath.Abs(f)
		base := filepath.Base(f)
		dir := filepath.Dir(f)
		if m := reLaterPart.FindStringSubmatch(base); m != nil {
			for _, cand := range []string{m[1] + ".part1.rar", m[1] + ".part01.rar", m[1] + ".part001.rar"} {
				if _, err := os.Stat(filepath.Join(dir, cand)); err == nil {
					f = filepath.Join(dir, cand)
					break
				}
			}
		} else if m := reOldVolume.FindStringSubmatch(base); m != nil {
			if _, err := os.Stat(filepath.Join(dir, m[1]+".rar")); err == nil {
				f = filepath.Join(dir, m[1]+".rar")
			}
		}
		key := strings.ToLower(f)
		if !seen[key] {
			seen[key] = true
			out = append(out, f)
		}
	}
	sort.Strings(out)
	return out
}

// job is an archive with its password (if any) and destination.
type job struct{ rar, pass, dest string }

func runExtraction(mode Mode, files []string) {
	rars := firstVolumes(files)
	if len(rars) == 0 {
		return
	}
	first := rars[0]

	// Fixed order: destination first (native picker when needed), then the
	// destructive confirmation. Cancelling either one leaves every file untouched.
	dests, ok := planDestinations(mode, rars, pickFolder, func() bool {
		return confirmFirstTime(acceptedMarker(), confirmDestructive)
	})
	if !ok {
		return
	}

	// Ask for passwords up front; no archive is touched until all are known.
	var jobs []job
	var failures []string
	var known []string
	for i, r := range rars {
		pass := ""
		if !strings.EqualFold(filepath.Ext(r), ".rar") {
			jobs = append(jobs, job{r, "", dests[i]})
			continue
		}
		for {
			need, err := CheckPassword(r, pass)
			if err != nil {
				failures = append(failures, filepath.Base(r)+": "+err.Error())
				pass = "\x00skip"
				break
			}
			if !need {
				break
			}
			next := ""
			for _, k := range known { // try passwords already entered first
				if k != pass {
					if n, e := CheckPassword(r, k); e == nil && !n {
						next = k
						break
					}
				}
			}
			if next != "" {
				pass = next
				break
			}
			msg := tr("password.prompt", filepath.Base(r))
			if pass != "" {
				msg = tr("password.retry", msg)
			}
			pw, ok := askPassword(appName, msg)
			if !ok {
				return // cancelled: nothing has been touched
			}
			pass = pw
		}
		if pass == "\x00skip" {
			continue
		}
		if pass != "" {
			known = append(known, pass)
		}
		jobs = append(jobs, job{r, pass, dests[i]})
	}

	// Warn before starting when the archive index says it will not fit.
	for _, j := range jobs {
		if need, free, short := checkSpace(j.rar, j.dest, mode.Destructive); short {
			if !askYesNo(appName, tr("space.short", filepath.Base(j.rar), humanBytes(need), humanBytes(free))) {
				return
			}
			break
		}
	}

	opts := loadOptions()
	started := time.Now()
	var summary *Progress
	var cancelled bool
	title := appName + " - " + filepath.Base(first)
	if len(rars) > 1 {
		title = tr("title.multi", appName, len(rars))
	}
	runErr := runWithProgress(title, mode.Destructive, func(p *Progress) error {
		var total int64
		for _, j := range jobs {
			total += TotalSize(j.rar)
		}
		p.Total.Store(total)
		p.conflict.policy = opts.Conflict
		summary = p
		for _, j := range jobs {
			_, statErr := os.Stat(j.dest)
			createdHere := os.IsNotExist(statErr)
			p.ItemsTotal.Store(0)
			p.ItemsDone.Store(0)
			p.ItemProgress.Store(0)
			p.ArchiveTotal.Store(0)
			p.ArchiveRemaining.Store(0)
			p.SetStatus(tr("status.opening", filepath.Base(j.rar)))
			var extractErr error
			if strings.EqualFold(filepath.Ext(j.rar), ".rar") {
				extractErr = Extract(j.rar, j.dest, j.pass, p)
			} else {
				extractErr = ExtractGeneric(j.rar, j.dest, p)
			}
			if extractErr != nil {
				err := extractErr
				if errors.Is(err, ErrCancelled) {
					cancelled = true
					return err
				}
				failures = append(failures, filepath.Base(j.rar)+": "+err.Error())
			} else if createdHere {
				flattenSingleRoot(j.dest)
			}
		}
		return nil
	})

	if runErr != nil && !errors.Is(runErr, ErrCancelled) {
		failures = append(failures, runErr.Error())
	}
	switch {
	case cancelled:
		if mode.Destructive {
			showError(appName, tr("extract.cancelled_destructive"))
		} else {
			showError(appName, tr("extract.cancelled"))
		}
	case len(failures) > 0:
		details := strings.Join(failures, "\n")
		shown := failures
		if len(shown) > 6 {
			shown = append(append([]string{}, shown[:6]...), "…")
		}
		short := tr("extract.errors", strings.Join(shown, "\n"))
		if mode.Destructive {
			short += "\n\n" + tr("extract.errors_destructive")
		} else {
			short += "\n\n" + tr("extract.errors_kept")
		}
		showResult(appName, appName, short, jobs[0].dest, details)
	default:
		msg := tr("extract.done", describeDests(mode, jobs))
		if summary != nil {
			msg += "\n\n" + summaryText(summary, time.Since(started), mode.Destructive)
		}
		if mode.Destructive {
			msg += "\n\n" + tr("extract.done_destructive")
		}
		if opts.Sound {
			beepDone()
		}
		if opts.OpenFolder {
			openFolder(jobs[0].dest)
		}
		showResult(appName, appName, msg, jobs[0].dest, "")
	}
}

func humanBytes(n int64) string {
	const u = 1024.0
	f := float64(n)
	switch {
	case f >= u*u*u*u:
		return fmt.Sprintf("%.1f TB", f/(u*u*u*u))
	case f >= u*u*u:
		return fmt.Sprintf("%.1f GB", f/(u*u*u))
	case f >= u*u:
		return fmt.Sprintf("%.1f MB", f/(u*u))
	case f >= u:
		return fmt.Sprintf("%.1f KB", f/u)
	}
	return fmt.Sprintf("%d B", n)
}

// describeDests summarizes where the extracted files ended up.
func describeDests(mode Mode, jobs []job) string {
	if len(jobs) == 0 {
		return ""
	}
	if len(jobs) == 1 || mode.Dest == DestChoose {
		return jobs[0].dest
	}
	var b strings.Builder
	for i, j := range jobs {
		if i > 0 {
			b.WriteString("\n")
		}
		b.WriteString(j.dest)
	}
	return b.String()
}

// summaryText is the one-line recap shown when the work is finished.
func summaryText(p *Progress, elapsed time.Duration, destructive bool) string {
	secs := elapsed.Round(time.Second).Seconds()
	text := tr("summary.line", p.Files.Load(), humanBytes(p.Written.Load()), formatElapsed(secs))
	if n := p.Skipped.Load(); n > 0 {
		text += "\n" + tr("summary.skipped", n)
	}
	if destructive && p.Freed.Load() > 0 {
		text += "\n" + tr("summary.freed", humanBytes(p.Freed.Load()))
	}
	return text
}

func formatElapsed(secs float64) string {
	s := int(secs)
	switch {
	case s >= 3600:
		return fmt.Sprintf("%dh %02dm", s/3600, s%3600/60)
	case s >= 60:
		return fmt.Sprintf("%dm %02ds", s/60, s%60)
	}
	return fmt.Sprintf("%ds", s)
}
