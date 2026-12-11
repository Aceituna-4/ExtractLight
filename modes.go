package main

import (
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// This file holds the platform-independent logic: the six menu modes, output
// path calculation and the Windows registry entries. It does not import any
// Windows API, so it can be tested with "go test" on any system.

// DestKind tells where files are extracted.
type DestKind int

const (
	DestHere   DestKind = iota // next to the archive
	DestFolder                 // into a folder named after the archive
	DestChoose                 // into a folder chosen in the native picker
)

// Mode is one of the six actions in the submenu.
type Mode struct {
	ID          string // command-line argument written to the registry
	Dest        DestKind
	Destructive bool // true: the original is consumed as extraction proceeds
}

// The first three IDs date back to 1.2.0 and 1.4.0; the "-free" suffix is the
// destructive variant of each destination.
var modes = []Mode{
	{"here", DestHere, false},
	{"folder", DestFolder, false},
	{"choose", DestChoose, false},
	{"here-free", DestHere, true},
	{"folder-free", DestFolder, true},
	{"choose-free", DestChoose, true},
}

// ParseMode maps a command-line argument to a mode.
func ParseMode(id string) (Mode, bool) {
	for _, m := range modes {
		if m.ID == id {
			return m, true
		}
	}
	return Mode{}, false
}

// ---- Automatic folder name ----------------------------------------------

var (
	reVol       = regexp.MustCompile(`(?i)\.part0*1$`)
	reInvalid   = regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f]`)
	reReserved  = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com[1-9]|lpt[1-9])$`)
	tarWrappers = map[string]bool{
		".gz": true, ".bz2": true, ".xz": true, ".zst": true, ".lz4": true,
		".br": true, ".lz": true, ".sz": true, ".s2": true, ".mz": true, ".zz": true,
	}
)

// ExtractName returns the folder name for "extract to a folder named after the
// archive": the archive name without its extension.
//
//	Photos.zip        -> Photos
//	Data.tar.gz       -> Data
//	Book.part1.rar    -> Book
func ExtractName(archivePath string) string {
	// path.Base, not filepath.Base: on Windows filepath.Base treats "a:b.zip"
	// as a volume path ("a:") and returns only "b.zip". This is a file name,
	// not a path, so the colon must be replaced instead.
	base := path.Base(strings.ReplaceAll(archivePath, `\`, "/"))
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	if tarWrappers[strings.ToLower(ext)] && strings.EqualFold(filepath.Ext(stem), ".tar") {
		stem = strings.TrimSuffix(stem, filepath.Ext(stem))
	}
	stem = reVol.ReplaceAllString(stem, "")
	stem = reInvalid.ReplaceAllString(stem, "_")
	stem = strings.TrimRight(stem, " .")
	stem = strings.TrimLeft(stem, " ")
	if stem == "" {
		return tr("folder.fallback")
	}
	if reReserved.MatchString(stem) {
		stem += "_"
	}
	return stem
}

// destinationFor computes the output folder for one archive. chosen is only
// used with DestChoose.
func destinationFor(m Mode, archive, chosen string) string {
	switch m.Dest {
	case DestFolder:
		return filepath.Join(filepath.Dir(archive), ExtractName(archive))
	case DestChoose:
		return chosen
	default:
		return filepath.Dir(archive)
	}
}

// planDestinations resolves, in this order and without touching any file:
//  1. the destination (with the native picker when the mode requires it);
//  2. the confirmation, only for destructive modes.
//
// It returns one destination per archive. ok is false if the user cancelled the
// picker or rejected the confirmation; nothing should start in that case.
// pick and confirm are injected so the logic can be tested without a UI.
func planDestinations(m Mode, archives []string, pick func(title string) (string, bool), confirm func() bool) (dests []string, ok bool) {
	chosen := ""
	if m.Dest == DestChoose {
		title := tr("picker.one", filepath.Base(archives[0]))
		if len(archives) > 1 {
			title = tr("picker.many", len(archives))
		}
		d, picked := pick(title)
		if !picked || d == "" {
			return nil, false
		}
		chosen = d
	}
	if m.Destructive && !confirm() {
		return nil, false
	}
	for _, a := range archives {
		dests = append(dests, destinationFor(m, a, chosen))
	}
	return dests, true
}

// ---- Windows context menu ------------------------------------------------

const (
	shellBase = `Software\Classes\SystemFileAssociations\`
	menuKey   = "ExtractLight"
)

// menuItem is one submenu action. The key order ("1...", "2...") is the order
// Windows displays.
type menuItem struct {
	key         string
	labelKey    string
	mode        string
	separatorUp bool // separator line before this item (start of destructive group)
}

var menuItems = []menuItem{
	{"1here", "menu.extract_here", "here", false},
	{"2folder", "menu.extract_folder", "folder", false},
	{"3choose", "menu.choose", "choose", false},
	{"4here-free", "menu.extract_here_free", "here-free", true},
	{"5folder-free", "menu.extract_folder_free", "folder-free", false},
	{"6choose-free", "menu.choose_free", "choose-free", false},
}

// regValue is one registry value; name == "" is the default value.
// If dword is true, value is a decimal number written as REG_DWORD.
type regValue struct {
	path, name, value string
	dword             bool
}

// menuRoot is the registry key of the main "ExtractLight" item for an extension.
func menuRoot(ext string) string { return shellBase + ext + `\shell\` + menuKey }

// menuCommandPath is the \command key of one action.
func menuCommandPath(ext string, it menuItem) string {
	return menuRoot(ext) + `\shell\` + it.key + `\command`
}

// menuRegistryValues returns every value written for an extension. Installation
// and verification use the same list, so they cannot drift apart.
func menuRegistryValues(ext, exe string) []regValue {
	quoted := `"` + exe + `"`
	icon := exe + ",0" // Icon is a resource path, not a command line.
	root := menuRoot(ext)
	vals := []regValue{
		{root, "MUIVerb", appName, false},
		{root, "Icon", icon, false},
		{root, "Position", "Bottom", false},
		{root, "SubCommands", "", false}, // marks the item as a submenu
	}
	for _, it := range menuItems {
		verb := root + `\shell\` + it.key
		vals = append(vals, regValue{verb, "MUIVerb", tr(it.labelKey), false})
		vals = append(vals, regValue{verb, "Icon", icon, false})
		if it.separatorUp {
			// ECF_SEPARATORBEFORE (0x20): line before the destructive group.
			// If Windows ignores it, the menu still works.
			vals = append(vals, regValue{verb, "CommandFlags", "32", true})
		}
		vals = append(vals, regValue{menuCommandPath(ext, it), "", quoted + " " + it.mode + ` "%1"`, false})
	}
	return vals
}

// menuLegacyPaths are keys from older versions that must always be removed
// before registering and when uninstalling.
func menuLegacyPaths(ext string) []string {
	return []string{menuRoot(ext), `Software\Classes\` + ext + `\shell\` + menuKey}
}

var archiveExtensions = []string{
	".rar", ".zip", ".7z", ".tar", ".gz", ".tgz", ".bz2", ".tbz2",
	".xz", ".txz", ".lz4", ".zst", ".br", ".lz", ".sz", ".s2", ".mz", ".zz",
}

// ---- One-time destructive warning ---------------------------------------

// acceptedMarker is the file that records that the user accepted the
// destructive extraction warning. It is removed on uninstall.
func acceptedMarker() string {
	base, err := os.UserConfigDir()
	if err != nil || base == "" {
		return ""
	}
	dir := filepath.Join(base, "ExtractLight")
	marker := filepath.Join(dir, "destructive-accepted")
	// 1.6.0 renamed the marker. Keep an acceptance made with 1.5.x so the
	// warning is not shown again after upgrading.
	legacy := filepath.Join(dir, "destructivo-aceptado")
	if _, err := os.Stat(marker); os.IsNotExist(err) {
		if _, err := os.Stat(legacy); err == nil {
			_ = os.Rename(legacy, marker)
		}
	}
	return marker
}

// confirmFirstTime shows the warning (ask) only if the user has not accepted it
// before. Acceptance is remembered in marker; rejection is not, so the warning
// appears again. If the marker cannot be written, the warning is shown every
// time.
func confirmFirstTime(marker string, ask func() bool) bool {
	if marker != "" {
		if _, err := os.Stat(marker); err == nil {
			return true
		}
	}
	if !ask() {
		return false
	}
	if marker != "" {
		if os.MkdirAll(filepath.Dir(marker), 0o755) == nil {
			_ = os.WriteFile(marker, []byte("1"), 0o644)
		}
	}
	return true
}
