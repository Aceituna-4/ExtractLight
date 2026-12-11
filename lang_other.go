//go:build !windows

package main

import "os"

// preferredLanguage reads the usual POSIX locale variables. LC_ALL and
// LC_MESSAGES take precedence over LANGUAGE and LANG, matching the standard
// lookup order.
func preferredLanguage() lang {
	for _, name := range []string{"LC_ALL", "LC_MESSAGES", "LANGUAGE", "LANG"} {
		if l, ok := parseLang(os.Getenv(name)); ok {
			return l
		}
	}
	return langEN
}
