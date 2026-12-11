//go:build windows

package main

var pGetUserDefaultUILanguage = kernel32.NewProc("GetUserDefaultUILanguage")

// preferredLanguage maps the Windows UI language to one of the supported
// languages. Spanish (primary language 0x0A) is the only special case;
// everything else falls back to English.
func preferredLanguage() lang {
	id, _, _ := pGetUserDefaultUILanguage.Call()
	if uint32(id)&0x3ff == 0x0a {
		return langES
	}
	return langEN
}
