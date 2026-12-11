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
	base := messages[langEN]
	if len(base) == 0 {
		t.Fatal("the English catalog is empty")
	}
	for _, l := range allLanguages {
		m, ok := messages[l]
		if !ok || len(m) == 0 {
			t.Errorf("%v: no catalog", l)
			continue
		}
		for key, en := range base {
			s, ok := m[key]
			if !ok {
				t.Errorf("%v: missing %s", l, key)
				continue
			}
			if strings.TrimSpace(s) == "" {
				t.Errorf("%v: empty %s", l, key)
				continue
			}
			ven, v := verbs(en), verbs(s)
			if len(ven) != len(v) {
				t.Errorf("%v %s: %d verbs in English, %d in the translation", l, key, len(ven), len(v))
				continue
			}
			for i := range ven {
				if ven[i] != v[i] {
					t.Errorf("%v %s: verb %d is %%%c in English and %%%c in the translation", l, key, i+1, ven[i], v[i])
				}
			}
		}
		for key := range m {
			if _, ok := base[key]; !ok {
				t.Errorf("%v: extra key %s", l, key)
			}
		}
	}
}

func TestLanguageNames(t *testing.T) {
	seen := map[string]bool{}
	for _, l := range allLanguages {
		name := languageNames[l]
		if name == "" {
			t.Errorf("%v: no name", l)
		}
		if seen[name] {
			t.Errorf("%q is listed twice", name)
		}
		seen[name] = true
		if code := l.String(); code == "" {
			t.Errorf("%v: no code", l)
		}
	}
}

func TestTrUnknownKey(t *testing.T) {
	if got := tr("definitely.not.a.key"); got != "definitely.not.a.key" {
		t.Errorf("unknown key should return the key, got %q", got)
	}
}

func TestParseLang(t *testing.T) {
	cases := map[string]lang{
		"en":          langEN,
		"en-US":       langEN,
		"es_ES.UTF-8": langES,
		"pt_BR":       langPT,
		"fr_FR.UTF-8": langFR,
		"de":          langDE,
		"ru_RU":       langRU,
		"zh_CN":       langZH,
		"zh-Hans":     langZH,
		"ja_JP":       langJA,
		"ko_KR":       langKO,
		"ar_EG":       langAR,
	}
	for in, want := range cases {
		if got, ok := parseLang(in); !ok || got != want {
			t.Errorf("parseLang(%q) = %v, %v; want %v", in, got, ok, want)
		}
	}
	for _, in := range []string{"", "C", "POSIX", "it_IT"} {
		if _, ok := parseLang(in); ok {
			t.Errorf("parseLang(%q) should not match", in)
		}
	}
}

func TestDetectLangEnvironmentOverride(t *testing.T) {
	for _, code := range []string{"es", "en", "de", "pt-BR", "zh_CN", "ar"} {
		t.Setenv("EXTRACTLIGHT_LANG", code)
		want := allLanguages[0]
		for _, l := range allLanguages {
			if strings.HasPrefix(code, l.String()) {
				want = l
				break
			}
		}
		if got := detectLang(); got != want {
			t.Errorf("EXTRACTLIGHT_LANG=%q: got %v, want %v", code, got, want)
		}
	}
}

func TestSavedLanguageWins(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)         // Windows
	t.Setenv("XDG_CONFIG_HOME", dir) // Linux and BSD
	t.Setenv("EXTRACTLIGHT_LANG", "")

	if err := saveLang(langDE); err != nil {
		t.Fatalf("saveLang: %v", err)
	}
	if got, ok := savedLang(); !ok || got != langDE {
		t.Fatalf("savedLang: got %v, %v", got, ok)
	}
	if got := detectLang(); got != langDE {
		t.Errorf("detectLang should prefer the saved language, got %v", got)
	}
}
