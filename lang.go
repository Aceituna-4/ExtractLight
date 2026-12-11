package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type lang int

const (
	langES lang = iota
	langEN
)

// uiLang is fixed at startup. A saved choice wins over the system language, and
// the EXTRACTLIGHT_LANG environment variable (es, en) overrides both, which is
// useful for testing.
var uiLang = detectLang()

func detectLang() lang {
	switch v := strings.ToLower(strings.TrimSpace(os.Getenv("EXTRACTLIGHT_LANG"))); {
	case strings.HasPrefix(v, "es"):
		return langES
	case strings.HasPrefix(v, "en"):
		return langEN
	}
	if l, ok := savedLang(); ok {
		return l
	}
	return preferredLanguage()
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
	switch strings.ToLower(strings.TrimSpace(string(data))) {
	case "es":
		return langES, true
	case "en":
		return langEN, true
	}
	return langEN, false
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

// tr returns the message for key in the active language. Missing keys return
// the key itself so they are easy to spot during testing.
func tr(key string, args ...any) string {
	m, ok := catalog[key]
	if !ok {
		return key
	}
	s := m[uiLang]
	if len(args) > 0 {
		return fmt.Sprintf(s, args...)
	}
	return s
}

func (l lang) String() string {
	if l == langES {
		return "es"
	}
	return "en"
}
