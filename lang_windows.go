//go:build windows

package main

var pGetUserDefaultUILanguage = kernel32.NewProc("GetUserDefaultUILanguage")

// preferredLanguage maps the Windows UI language to a supported language. The
// low 10 bits hold the primary language, so regional variants map to the same
// catalog. Anything unrecognized falls back to English.
func preferredLanguage() lang {
	id, _, _ := pGetUserDefaultUILanguage.Call()
	return languageForWindowsID(uint32(id))
}

func languageForWindowsID(id uint32) lang {
	switch id & 0x3ff {
	case 0x01:
		return langAR
	case 0x04:
		return langZH
	case 0x07:
		return langDE
	case 0x09:
		return langEN
	case 0x0a:
		return langES
	case 0x0c:
		return langFR
	case 0x11:
		return langJA
	case 0x12:
		return langKO
	case 0x16:
		return langPT
	case 0x19:
		return langRU
	}
	return langEN
}
