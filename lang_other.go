//go:build !windows

package main

import (
	"os"
	"strings"
)

func preferredLanguage() lang {
	for _, name := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := strings.ToLower(os.Getenv(name)); v != "" {
			if strings.HasPrefix(v, "es") {
				return langES
			}
			if strings.HasPrefix(v, "en") {
				return langEN
			}
		}
	}
	return langEN
}
