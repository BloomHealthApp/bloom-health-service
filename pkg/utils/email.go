package utils

import "strings"

// MaskEmail hides most of an address's local part so a sign-in screen can say where a code went without showing the
// whole address: "anu.sharma@gmail.com" becomes "an•••••@gmail.com". At most the first two characters are kept (one
// for local parts of three or fewer), followed by a fixed five dots, so the mask doesn't reveal the local part's
// length. The domain is kept, so people recognise which inbox to check.
func MaskEmail(email string) string {
	at := strings.LastIndex(email, "@")
	if at <= 0 {
		return "•••••"
	}
	local := []rune(email[:at])
	keep := 2
	if len(local) <= 3 {
		keep = 1
	}
	return string(local[:keep]) + "•••••" + email[at:]
}
