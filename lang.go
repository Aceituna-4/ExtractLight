package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type lang int

const (
	langEN lang = iota
	langES
	langPT
	langFR
	langDE
	langRU
	langZH
	langJA
	langKO
	langAR
)

// allLanguages is both the detection order and the order of the picker.
var allLanguages = []lang{
	langEN, langES, langPT, langFR, langDE,
	langRU, langZH, langJA, langKO, langAR,
}

// languageNames holds each language's autonym. They are deliberately not
// translated: a user looking for their own language finds it faster this way.
var languageNames = map[lang]string{
	langEN: "English",
	langES: "Español",
	langPT: "Português",
	langFR: "Français",
	langDE: "Deutsch",
	langRU: "Русский",
	langZH: "简体中文",
	langJA: "日本語",
	langKO: "한국어",
	langAR: "العربية",
}

// uiLang is fixed at startup. A saved choice wins over the system language, and
// the EXTRACTLIGHT_LANG environment variable overrides both, which is useful
// for testing.
var uiLang = detectLang()

func detectLang() lang {
	if l, ok := parseLang(os.Getenv("EXTRACTLIGHT_LANG")); ok {
		return l
	}
	if l, ok := savedLang(); ok {
		return l
	}
	return preferredLanguage()
}

// parseLang accepts BCP 47 tags, POSIX locale names and the bare codes used by
// EXTRACTLIGHT_LANG. Only the primary subtag matters.
func parseLang(s string) (lang, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if i := strings.IndexAny(s, "_-.:@"); i >= 0 {
		s = s[:i]
	}
	switch s {
	case "en":
		return langEN, true
	case "es":
		return langES, true
	case "pt":
		return langPT, true
	case "fr":
		return langFR, true
	case "de":
		return langDE, true
	case "ru":
		return langRU, true
	case "zh":
		return langZH, true
	case "ja":
		return langJA, true
	case "ko":
		return langKO, true
	case "ar":
		return langAR, true
	}
	return langEN, false
}

// languageFile stores the user's explicit choice. It lives next to the
// destructive-warning marker so uninstalling removes both.
func languageFile() string {
	base, err := os.UserConfigDir()
	if err != nil || base == "" {
		return ""
	}
	return filepath.Join(base, "ExtractLight", "language")
}

func savedLang() (lang, bool) {
	path := languageFile()
	if path == "" {
		return langEN, false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return langEN, false
	}
	return parseLang(string(data))
}

func saveLang(l lang) error {
	path := languageFile()
	if path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(l.String()), 0o644)
}

// tr returns the message for key in the active language. Missing keys fall back
// to English, and a key missing everywhere returns itself so it is easy to spot
// during testing.
func tr(key string, args ...any) string {
	s, ok := messages[uiLang][key]
	if !ok {
		if s, ok = messages[langEN][key]; !ok {
			return key
		}
	}
	if len(args) > 0 {
		return fmt.Sprintf(s, args...)
	}
	return s
}

func (l lang) String() string {
	switch l {
	case langES:
		return "es"
	case langPT:
		return "pt"
	case langFR:
		return "fr"
	case langDE:
		return "de"
	case langRU:
		return "ru"
	case langZH:
		return "zh"
	case langJA:
		return "ja"
	case langKO:
		return "ko"
	case langAR:
		return "ar"
	}
	return "en"
}
