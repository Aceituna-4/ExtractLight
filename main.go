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
)

const appName = "ExtractLight"
const appVersion = "1.5.3"
const supportURL = "https://ko-fi.com/aceituna_4"

func main() {
	runtime.LockOSThread() // required for Windows dialog boxes
	prepareUI()            // DPI before the first window, including the folder picker
	defer func() {
		if r := recover(); r != nil {
			showError(appName, fmt.Sprint("Internal error: ", r))
			os.Exit(1)
		}
	}()

	args := os.Args[1:]
	if len(args) == 0 {
		installOrUninstallInteractive()
		return
	}
	switch args[0] {
	case "instalar":
		if err := install(); err != nil {
			showError(appName, "Could not install:\n"+err.Error())
			os.Exit(1)
		}
		showInstallSuccess()
	case "desinstalar":
		if err := uninstall(); err != nil {
			showError(appName, "Could not uninstall:\n"+err.Error())
			os.Exit(1)
		}
		showUninstallSuccess()
	default:
		mode, ok := ParseMode(args[0])
		if !ok {
			showError(appName, "Unknown option: "+args[0])
			os.Exit(2)
		}
		if len(args) < 2 {
			showError(appName, "Missing archive path.")
			os.Exit(2)
		}
		// If Explorer starts one process per selected file, only one of them
		// (the "leader") takes them all and extracts them together.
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

// firstVolumes makes paths absolute, removes duplicates and turns any loose
// volume (.part2.rar, .r00...) into the first volume of its set.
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

// job is an archive with its password (if any) and its destination.
type job struct{ rar, pass, dest string }

func runExtraction(mode Mode, files []string) {
	rars := firstVolumes(files)
	if len(rars) == 0 {
		return
	}
	first := rars[0]

	// Fixed order: 1) destination (native picker if needed), 2) confirmation if the
	// mode is destructive. If the user cancels either one, it ends here
	// without having touched any file.
	dests, ok := planDestinations(mode, rars, pickFolder, func() bool {
		return confirmFirstTime(acceptedMarker(), confirmDestructive)
	})
	if !ok {
		return
	}

	// Passwords are requested before starting, and no RAR is touched until we have them.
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
			for _, k := range known { // passwords already given are tried first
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
			msg := "Enter the password for " + filepath.Base(r)
			if pass != "" {
				msg = "Wrong password. " + msg
			}
			pw, ok := askPassword(appName, msg)
			if !ok {
				return // cancelled: nothing is touched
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

	var cancelled bool
	title := appName + " - " + filepath.Base(first)
	if len(rars) > 1 {
		title = fmt.Sprintf("%s - %d files", appName, len(rars))
	}
	runErr := runWithProgress(title, mode.Destructive, func(p *Progress) error {
		var total int64
		for _, j := range jobs {
			total += TotalSize(j.rar)
		}
		p.Total.Store(total)
		for _, j := range jobs {
			p.ItemsTotal.Store(0)
			p.ItemsDone.Store(0)
			p.ItemProgress.Store(0)
			p.ArchiveTotal.Store(0)
			p.ArchiveRemaining.Store(0)
			p.SetStatus("Opening " + filepath.Base(j.rar) + "...")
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
			showError(appName, "Extraction cancelled. The original may have been partially consumed.")
		} else {
			showError(appName, "Extraction cancelled.")
		}
	case len(failures) > 0:
		msg := "There were errors:\n" + strings.Join(failures, "\n")
		if mode.Destructive {
			msg += "\n\nThe original may have been partially consumed."
		} else {
			msg += "\n\nThe original file has been kept."
		}
		showError(appName, msg)
	default:
		msg := "Extraction complete. Files are in:\n" + describeDests(mode, jobs)
		if mode.Destructive {
			msg += "\n\nThe space used by the original file has been freed."
		}
		showInfo(appName, msg)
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

// describeDests summarizes where the files ended up, for the final message.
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
