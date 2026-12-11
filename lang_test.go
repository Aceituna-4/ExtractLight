package main

import (
	"strings"
	"testing"
)

// verbs extracts the ordered format verbs from a catalog string. "%%" is a
// literal percent sign and is ignored.
func verbs(s string) []byte {
	var out []byte
	for i := 0; i < len(s); i++ {
		if s[i] != '%' {
			continue
		}
		if i+1 < len(s) && s[i+1] == '%' {
			i++
			continue
		}
		j := i + 1
		for j < len(s) && strings.ContainsRune("+-# 0.123456789*[]", rune(s[j])) {
			j++
		}
		if j < len(s) {
			out = append(out, s[j])
			i = j
		}
	}
	return out
}

func TestCatalogParity(t *testing.T) {
	for key, m := range catalog {
		es, en := m[0], m[1]
		if strings.TrimSpace(es) == "" || strings.TrimSpace(en) == "" {
			t.Errorf("%s: both languages must be present", key)
			continue
		}
		ves, ven := verbs(es), verbs(en)
		if len(ves) != len(ven) {
			t.Errorf("%s: %d verbs in Spanish, %d in English", key, len(ves), len(ven))
			continue
		}
		for i := range ves {
			if ves[i] != ven[i] {
				t.Errorf("%s: verb %d is %%%c in Spanish and %%%c in English", key, i+1, ves[i], ven[i])
			}
		}
	}
}

func TestTrUnknownKey(t *testing.T) {
	if got := tr("definitely.not.a.key"); got != "definitely.not.a.key" {
		t.Errorf("unknown key should return the key, got %q", got)
	}
}

func TestDetectLangEnvironmentOverride(t *testing.T) {
	t.Setenv("EXTRACTLIGHT_LANG", "es")
	if got := detectLang(); got != langES {
		t.Errorf("EXTRACTLIGHT_LANG=es: got %v", got)
	}
	t.Setenv("EXTRACTLIGHT_LANG", "en")
	if got := detectLang(); got != langEN {
		t.Errorf("EXTRACTLIGHT_LANG=en: got %v", got)
	}
}

func TestSavedLanguageWins(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)         // Windows
	t.Setenv("XDG_CONFIG_HOME", dir) // Linux and BSD
	t.Setenv("EXTRACTLIGHT_LANG", "")

	if err := saveLang(langES); err != nil {
		t.Fatalf("saveLang: %v", err)
	}
	if got, ok := savedLang(); !ok || got != langES {
		t.Fatalf("savedLang: got %v, %v", got, ok)
	}
	if got := detectLang(); got != langES {
		t.Errorf("detectLang should prefer the saved language, got %v", got)
	}
}
