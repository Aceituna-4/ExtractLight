package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestParseModeSixActions(t *testing.T) {
	want := map[string]Mode{
		"here":        {"here", DestHere, false},
		"folder":      {"folder", DestFolder, false},
		"choose":      {"choose", DestChoose, false},
		"here-free":   {"here-free", DestHere, true},
		"folder-free": {"folder-free", DestFolder, true},
		"choose-free": {"choose-free", DestChoose, true},
	}
	if len(modes) != 6 {
		t.Fatalf("want 6 modes, got %d", len(modes))
	}
	for id, w := range want {
		got, ok := ParseMode(id)
		if !ok || got != w {
			t.Errorf("ParseMode(%q) = %+v, %v; want %+v", id, got, ok, w)
		}
	}
	for _, bad := range []string{"", "free", "HERE", "install", "here "} {
		if _, ok := ParseMode(bad); ok {
			t.Errorf("ParseMode(%q) should not be valid", bad)
		}
	}
}

func TestOnlyFreeModesAreDestructive(t *testing.T) {
	for _, m := range modes {
		if m.Destructive != strings.HasSuffix(m.ID, "-free") {
			t.Errorf("%s: Destructive=%v inconsistent with its name", m.ID, m.Destructive)
		}
	}
	// Every destination exists in both modes.
	seen := map[[2]int]bool{}
	for _, m := range modes {
		d := 0
		if m.Destructive {
			d = 1
		}
		seen[[2]int{int(m.Dest), d}] = true
	}
	if len(seen) != 6 {
		t.Errorf("the three destinations must exist in both modes; combinations: %d", len(seen))
	}
}

func TestExtractName(t *testing.T) {
	old := uiLang
	uiLang = langEN
	defer func() { uiLang = old }()

	cases := map[string]string{
		"Photos.zip":              "Photos",
		`C:\x\Photos.ZIP`:         "Photos",
		"/a/b/Data.tar.gz":        "Data",
		"Data.tar.zst":            "Data",
		"Data.tgz":                "Data",
		"Book.part1.rar":          "Book",
		"Book.part01.rar":         "Book",
		"Book.part001.rar":        "Book",
		"my.file.v2.7z":           "my.file.v2",
		"report.txt.gz":           "report.txt",
		"name with spaces.rar":    "name with spaces",
		"CON.zip":                 "CON_",
		"end.dot..zip":            "end.dot",
		".zip":                    "Extracted",
		"a:b.zip":                 "a_b",
	}
	for in, want := range cases {
		if got := ExtractName(in); got != want {
			t.Errorf("ExtractName(%q) = %q; want %q", in, got, want)
		}
	}
}

func TestDestinationFor(t *testing.T) {
	a := filepath.Join("data", "Photos.zip")
	here, _ := ParseMode("here")
	folder, _ := ParseMode("folder-free")
	choose, _ := ParseMode("choose")
	if got := destinationFor(here, a, "X"); got != "data" {
		t.Errorf("here: %q", got)
	}
	if got := destinationFor(folder, a, "X"); got != filepath.Join("data", "Photos") {
		t.Errorf("folder: %q", got)
	}
	if got := destinationFor(choose, a, "X"); got != "X" {
		t.Errorf("choose: %q", got)
	}
}

type fakeUI struct {
	pickCalls, confirmCalls int
	pickDir                 string
	pickOK, confirmOK       bool
}

func (f *fakeUI) pick(string) (string, bool) { f.pickCalls++; return f.pickDir, f.pickOK }
func (f *fakeUI) confirm() bool              { f.confirmCalls++; return f.confirmOK }

func plan(id string, f *fakeUI, files ...string) ([]string, bool) {
	m, _ := ParseMode(id)
	return planDestinations(m, files, f.pick, f.confirm)
}

func TestNormalModesNeverConfirmNorArmDestructive(t *testing.T) {
	for _, id := range []string{"here", "folder", "choose"} {
		m, _ := ParseMode(id)
		if m.Destructive {
			t.Fatalf("%s must not be destructive", id)
		}
		f := &fakeUI{pickDir: "D", pickOK: true, confirmOK: false}
		if _, ok := plan(id, f, "a.zip"); !ok {
			t.Errorf("%s: normal mode must not depend on confirmation", id)
		}
		if f.confirmCalls != 0 {
			t.Errorf("%s: must not ask for destructive confirmation", id)
		}
	}
}

func TestDestructiveModesAlwaysConfirm(t *testing.T) {
	for _, id := range []string{"here-free", "folder-free", "choose-free"} {
		f := &fakeUI{pickDir: "D", pickOK: true, confirmOK: false}
		if _, ok := plan(id, f, "a.zip"); ok {
			t.Errorf("%s: must not continue without confirmation", id)
		}
		if f.confirmCalls != 1 {
			t.Errorf("%s: must ask for confirmation exactly once (%d)", id, f.confirmCalls)
		}
		f = &fakeUI{pickDir: "D", pickOK: true, confirmOK: true}
		if _, ok := plan(id, f, "a.zip"); !ok || f.confirmCalls != 1 {
			t.Errorf("%s: must continue after confirmation", id)
		}
	}
}

func TestCancelPickerStartsNothing(t *testing.T) {
	for _, id := range []string{"choose", "choose-free"} {
		f := &fakeUI{pickOK: false, confirmOK: true}
		dests, ok := plan(id, f, "a.zip")
		if ok || dests != nil {
			t.Errorf("%s: cancelling the picker must not start extraction", id)
		}
		if f.confirmCalls != 0 {
			t.Errorf("%s: cancelling the picker must not ask for confirmation", id)
		}
	}
	// An empty folder returned by the picker is not valid either.
	f := &fakeUI{pickDir: "", pickOK: true, confirmOK: true}
	if _, ok := plan("choose", f, "a.zip"); ok {
		t.Error("an empty destination must be treated as cancellation")
	}
}

func TestPickerOnlyForChooseModes(t *testing.T) {
	for _, m := range modes {
		f := &fakeUI{pickDir: "D", pickOK: true, confirmOK: true}
		planDestinations(m, []string{"a.zip"}, f.pick, f.confirm)
		if (f.pickCalls == 1) != (m.Dest == DestChoose) {
			t.Errorf("%s: picker called %d times", m.ID, f.pickCalls)
		}
	}
}

func TestMultipleArchivesDestinations(t *testing.T) {
	f := &fakeUI{pickOK: true, confirmOK: true}
	d, _ := plan("folder", f, filepath.Join("x", "A.zip"), filepath.Join("y", "B.7z"))
	if len(d) != 2 || d[0] != filepath.Join("x", "A") || d[1] != filepath.Join("y", "B") {
		t.Errorf("one folder per archive: %v", d)
	}
	f = &fakeUI{pickDir: "Z", pickOK: true, confirmOK: true}
	d, _ = plan("choose-free", f, "A.zip", "B.zip")
	if len(d) != 2 || d[0] != "Z" || d[1] != "Z" || f.pickCalls != 1 {
		t.Errorf("shared chosen destination: %v (%d picks)", d, f.pickCalls)
	}
}

func TestMenuHasSixActionsMatchingModes(t *testing.T) {
	old := uiLang
	uiLang = langEN
	defer func() { uiLang = old }()

	if len(menuItems) != 6 {
		t.Fatalf("the submenu must have 6 actions, got %d", len(menuItems))
	}
	keys := map[string]bool{}
	var prev string
	for i, it := range menuItems {
		if keys[it.key] {
			t.Errorf("duplicate key %s", it.key)
		}
		keys[it.key] = true
		if it.key <= prev {
			t.Errorf("keys must be sorted alphabetically: %s after %s", it.key, prev)
		}
		prev = it.key
		m, ok := ParseMode(it.mode)
		if !ok || m != modes[i] {
			t.Errorf("action %d (%s) does not match mode %s", i+1, it.key, modes[i].ID)
		}
		if it.separatorUp != (i == 3) {
			t.Errorf("the separator must precede only the first destructive item (action %d)", i+1)
		}
	}
	wantLabels := []string{
		"Extract here",
		"Extract to a folder named after the archive",
		"Choose destination…",
		"Extract here and free the original",
		"Extract to a folder named after the archive and free the original",
		"Choose destination and free the original",
	}
	for i, want := range wantLabels {
		if got := tr(menuItems[i].labelKey); got != want {
			t.Errorf("label %d: %q; want %q", i+1, got, want)
		}
	}
}

func TestRegistryValues(t *testing.T) {
	exe := `C:\Users\x y\AppData\Local\Programs\ExtractLight\ExtractLight.exe`
	for _, ext := range archiveExtensions {
		vals := menuRegistryValues(ext, exe)
		root := menuRoot(ext)
		mains, cmds := 0, 0
		iconCount := 0
		for _, v := range vals {
			if v.name == "Icon" {
				iconCount++
				if v.value != exe+",0" {
					t.Errorf("%s: Icon must be a resource path without quotes: %q", ext, v.value)
				}
			}
			if v.path == root && v.name == "MUIVerb" {
				mains++
				if v.value != "ExtractLight" {
					t.Errorf("%s: main item %q", ext, v.value)
				}
			}
			if strings.HasSuffix(v.path, `\command`) {
				cmds++
			}
		}
		hasSub := false
		for _, v := range vals {
			if v.path == root && v.name == "SubCommands" {
				hasSub = true
			}
			if strings.Contains(v.path, "ExtendedSubCommandsKey") {
				t.Errorf("%s: ExtendedSubCommandsKey must not be used", ext)
			}
		}
		if !hasSub {
			t.Errorf("%s: SubCommands missing on the main item", ext)
		}
		if mains != 1 {
			t.Errorf("%s: must have a single main item, got %d", ext, mains)
		}
		if iconCount != len(menuItems)+1 {
			t.Errorf("%s: must have an icon on the main item and the six actions, got %d", ext, iconCount)
		}
		if cmds != 6 {
			t.Errorf("%s: must have 6 commands, got %d", ext, cmds)
		}
		// Every command passes the right mode and the quoted path; verification
		// reads exactly the keys that were written.
		written := map[string]string{}
		for _, v := range vals {
			if v.name == "" {
				written[v.path] = v.value
			}
		}
		for _, it := range menuItems {
			got, ok := written[menuCommandPath(ext, it)]
			want := `"` + exe + `" ` + it.mode + ` "%1"`
			if !ok || got != want {
				t.Errorf("%s/%s: command %q; want %q", ext, it.key, got, want)
			}
		}
	}
}

func TestOnlyOneTopLevelEntryPerExtensionAndLegacyCleanup(t *testing.T) {
	for _, ext := range archiveExtensions {
		for _, v := range menuRegistryValues(ext, "x.exe") {
			if !strings.HasPrefix(v.path, menuRoot(ext)) {
				t.Errorf("%s: key outside the main item: %s", ext, v.path)
			}
		}
		legacy := menuLegacyPaths(ext)
		if legacy[0] != menuRoot(ext) {
			t.Errorf("%s: uninstall must delete the menu root", ext)
		}
	}
	// Old keys from 1.4.0 ("2here-free") live under the root that is deleted
	// before registering, so they cannot survive.
	for _, ext := range archiveExtensions {
		old := menuRoot(ext) + `\shell\2here-free`
		if !strings.HasPrefix(old, menuLegacyPaths(ext)[0]) {
			t.Errorf("%s: old key outside the cleanup", ext)
		}
	}
}

func TestConfirmFirstTimeOnly(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "sub", "ok")
	calls := 0
	ask := func(ans bool) func() bool { return func() bool { calls++; return ans } }

	if confirmFirstTime(marker, ask(false)) || calls != 1 {
		t.Fatal("rejecting must not continue")
	}
	if confirmFirstTime(marker, ask(false)) || calls != 2 {
		t.Fatal("after rejecting, it must ask again")
	}
	if !confirmFirstTime(marker, ask(true)) || calls != 3 {
		t.Fatal("accepting must continue")
	}
	if !confirmFirstTime(marker, ask(false)) || calls != 3 {
		t.Fatal("after accepting, it must not ask again")
	}
	// Without a usable marker, it asks every time.
	if !confirmFirstTime("", ask(true)) || calls != 4 || !confirmFirstTime("", ask(true)) || calls != 5 {
		t.Fatal("without a marker it must ask every time")
	}
}
