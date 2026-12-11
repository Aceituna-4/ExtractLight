package main

import "fmt"

// messages holds every user-facing string, grouped by language. The English
// map is the reference: the catalog test checks that every language defines the
// same keys and format verbs. A missing key falls back to English at runtime so
// an incomplete translation never shows a raw key.
var messages = map[lang]map[string]string{
	langEN: english,
	langES: spanish,
	langPT: portuguese,
	langFR: french,
	langDE: german,
	langRU: russian,
	langZH: chinese,
	langJA: japanese,
	langKO: korean,
	langAR: arabic,
}

// errorf builds an error from a catalog format. Callers pass arguments, so the
// translation may use %w without going through tr's formatting step.
func errorf(key string, args ...any) error {
	return fmt.Errorf(tr(key), args...)
}
