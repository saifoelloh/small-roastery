// Package textutil holds text checks shared by the services.
package textutil

import "unicode/utf8"

// Clean reports whether s is valid UTF-8 without control characters; multiline text may keep \n, \r and \t.
func Clean(s string, multiline bool) bool {
	if !utf8.ValidString(s) {
		return false
	}
	for _, r := range s {
		if multiline && (r == '\n' || r == '\r' || r == '\t') {
			continue
		}
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}
