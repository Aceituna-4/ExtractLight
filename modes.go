package main

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// This file holds the logic shared by all platforms: the six menu modes, how
// destinations are computed and the definition of the Windows registry
// entries. It does not depend on the Windows API, so it can be tested
// with "go test" on any system.

// DestKind says where to extract.
type DestKind int

const (
	DestHere   DestKind = iota // next to the archive
	DestFolder                 // into a folder named after the archive
	DestChoose                 // into a folder chosen with the native picker
)

// Mode is one of the six submenu actions.
type Mode struct {
	ID          string // command-line argument written to the registry
	Dest        DestKind
	Destructive bool // true: the original is progressively consumed
}

// The first three identifiers already existed (1.2.0 / 1.4.0); the "-liberar"
// ("free") suffix marks the destructive variant of each destination.
var modes = []Mode{
	{"aqui", DestHere, false},
	{"carpeta", DestFolder, false},
	{"elegir", DestChoose, false},
	{"aqui-liberar", DestHere, true},
	{"carpeta-liberar", DestFolder, true},
	{"elegir-liberar", DestChoose, true},
}

// ParseMode turns the command-line argument into a mode.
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

// ExtractName returns the folder name for "extract into a folder named after
// the archive": the archive name without its extension.
//
//	Photos.zip        -> Photos
//	Data.tar.gz       -> Data
//	Book.part1.rar    -> Book
func ExtractName(archivePath string) string {
	// path.Base, not filepath.Base: on Windows filepath.Base reads "a:b.zip" as a
	// path with a volume ("a:") and returns just "b.zip". Here it is a file name,
	// not a path, so the ":" must end up being replaced.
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
		return "Extracted"
	}
	if reReserved.MatchString(stem) {
		stem += "_"
	}
	return stem
}

// destinationFor computes the output folder for a file. chosen is only used
// with DestChoose.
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
//  1. the destination (with the native picker if the mode asks for it);
//  2. the confirmation, only if the mode is destructive.
//
// It returns one destination per file. ok is false if the user cancelled the
// picker or rejected the confirmation: in that case nothing must start.
// pick and confirm are injected so the logic can be tested without a UI.
func planDestinations(m Mode, archives []string, pick func(title string) (string, bool), confirm func() bool) (dests []string, ok bool) {
	chosen := ""
	if m.Dest == DestChoose {
		title := "Choose the folder to extract to"
		if len(archives) == 1 {
			title += " " + filepath.Base(archives[0])
		} else {
			title = fmt.Sprintf("%s (%d files)", title, len(archives))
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

// ---- Windows context menu -------------------------------------------------

const (
	shellBase = `Software\Classes\SystemFileAssociations\`
	menuKey   = "ExtractLight"
)

// menuItem is a submenu action. The order of the keys ("1...", "2...")
// is the order in which Windows shows them.
type menuItem struct {
	key         string
	label       string
	mode        string
	separatorUp bool // separator line before it (start of the destructive group)
}

var menuItems = []menuItem{
	{"1aqui", "Extract here", "aqui", false},
	{"2carpeta", "Extract to a folder named after the archive", "carpeta", false},
	{"3elegir", "Choose destination…", "elegir", false},
	{"4aqui-liberar", "Extract here and free the original", "aqui-liberar", true},
	{"5carpeta-liberar", "Extract to a folder named after the archive and free the original", "carpeta-liberar", false},
	{"6elegir-liberar", "Choose destination and free the original", "elegir-liberar", false},
}

// regValue is a registry value; name == "" is the default value.
// If dword is true, value is a decimal number written as REG_DWORD.
type regValue struct {
	path, name, value string
	dword             bool
}

// menuRoot is the key of the main "ExtractLight" item for an extension.
func menuRoot(ext string) string { return shellBase + ext + `\shell\` + menuKey }

// menuCommandPath is the \command key of an action.
func menuCommandPath(ext string, it menuItem) string {
	return menuRoot(ext) + `\shell\` + it.key + `\command`
}

// menuRegistryValues returns every value written for an extension.
// Installation and verification use this same list, so they
// cannot drift apart.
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
		vals = append(vals, regValue{verb, "MUIVerb", it.label, false})
		vals = append(vals, regValue{verb, "Icon", icon, false})
		if it.separatorUp {
			// ECF_SEPARATORBEFORE (0x20): separator line before the destructive
			// group. If Windows ignored it, the menu would still work.
			vals = append(vals, regValue{verb, "CommandFlags", "32", true})
		}
		vals = append(vals, regValue{menuCommandPath(ext, it), "", quoted + " " + it.mode + ` "%1"`, false})
	}
	return vals
}

// menuLegacyPaths are the keys from earlier versions that must always be
// removed before registering and when uninstalling.
func menuLegacyPaths(ext string) []string {
	return []string{menuRoot(ext), `Software\Classes\` + ext + `\shell\` + menuKey}
}

var archiveExtensions = []string{
	".rar", ".zip", ".7z", ".tar", ".gz", ".tgz", ".bz2", ".tbz2",
	".xz", ".txz", ".lz4", ".zst", ".br", ".lz", ".sz", ".s2", ".mz", ".zz",
}

// ---- Destructive warning, first time only ---------------------------------

// acceptedMarker is the file that remembers that the user already accepted the
// destructive extraction warning. Uninstalling deletes it.
func acceptedMarker() string {
	base, err := os.UserConfigDir()
	if err != nil || base == "" {
		return ""
	}
	return filepath.Join(base, "ExtractLight", "destructivo-aceptado")
}

// confirmFirstTime shows the warning (ask) only if the user has not accepted it
// before. Accepting is remembered in marker. Rejecting is not: it will ask
// again. If the marker cannot be saved, it simply asks every time.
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
