// Package leaktest checks what an error would show a user, for tests that
// secrets and private input stay out of it.
package leaktest

import "strings"

// Discloses reports whether err's message contains any of values. A nil
// error discloses nothing.
func Discloses(err error, values ...string) bool {
	if err == nil {
		return false
	}
	for _, value := range values {
		if strings.Contains(err.Error(), value) {
			return true
		}
	}
	return false
}
