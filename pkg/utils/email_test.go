package utils

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMaskEmail(t *testing.T) {
	for in, want := range map[string]string{
		"anu.sharma@gmail.com": "an•••••@gmail.com",
		"anu@example.com":      "a•••••@example.com",
		"a@x.io":               "a•••••@x.io",
		"ab@x.io":              "a•••••@x.io",
		"abcd@x.io":            "ab•••••@x.io",
		"élodie@mail.fr":       "él•••••@mail.fr",
		"not-an-email":         "•••••",
		"@nolocal.com":         "•••••",
	} {
		require.Equal(t, want, MaskEmail(in), in)
	}
}

func TestMaskEmailHidesTheLength(t *testing.T) {
	require.Equal(t, len(MaskEmail("abcdef@x.io")), len(MaskEmail("abcdefghijklmnop@x.io")))
}
