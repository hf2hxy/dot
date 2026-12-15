// Package i18n turns the interface's English strings into another language
// through one shared table: the key is the English text itself, so a
// string that isn't translated falls back to English and nothing is ever
// blank.
//
// The table is shared by the desktop/pad interface (internal/ui) and the
// phone interface (android_mobile/ui): one translation serves both.
package i18n

import "fmt"

// Lang is the language the interface is shown in. "" or "en" is English
// (the table isn't looked up); "zh" is 中文.
var Lang = "zh"

// T returns the translation of s in the current language, or s itself if
// there is none.
func T(s string) string {
	if Lang == "" || Lang == "en" {
		return s
	}
	if v, ok := zh[s]; ok && v != "" {
		return v
	}
	return s
}

// Tf is T for a format string: its (fmt.Sprintf-style) format is looked
// up in the table, then filled in.
func Tf(format string, args ...any) string {
	return fmt.Sprintf(T(format), args...)
}

// Has reports whether s has a translation in the current language.
func Has(s string) bool {
	if Lang == "" || Lang == "en" {
		return false
	}
	v, ok := zh[s]
	return ok && v != ""
}

// Table returns a copy of the English→Chinese table (for reports and
// tests).
func Table() map[string]string {
	out := make(map[string]string, len(zh))
	for k, v := range zh {
		out[k] = v
	}
	return out
}
