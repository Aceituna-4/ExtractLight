//go:build windows

package main

import "testing"

func TestWindowsLanguageIDs(t *testing.T) {
	cases := map[uint32]lang{
		0x0401: langAR, // Arabic (Saudi Arabia)
		0x0804: langZH, // Chinese (PRC)
		0x0407: langDE, // German (Germany)
		0x0409: langEN, // English (United States)
		0x080a: langES, // Spanish (Mexico)
		0x040c: langFR, // French (France)
		0x0411: langJA, // Japanese
		0x0412: langKO, // Korean
		0x0416: langPT, // Portuguese (Brazil)
		0x0419: langRU, // Russian
		0x0410: langEN, // Italian is not translated: fall back to English
	}
	for id, want := range cases {
		if got := languageForWindowsID(id); got != want {
			t.Errorf("languageForWindowsID(%#x) = %v, want %v", id, got, want)
		}
	}
}
