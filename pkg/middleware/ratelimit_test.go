package middleware

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestClientIP(t *testing.T) {
	const peer = "10.0.0.9:51234"
	tests := []struct {
		name, xff string
		hops      int
		want      string
	}{
		{"no proxy trusted ignores the header", "1.2.3.4", 0, "10.0.0.9"},
		{"one hop: Vercel overwrites the header", "1.2.3.4", 1, "1.2.3.4"},
		{"one hop: Cloud Run appends, client entry ignored", "6.6.6.6, 1.2.3.4", 1, "1.2.3.4"},
		{"two hops: Vercel rewrite then Cloud Run", "1.2.3.4, 76.76.21.9", 2, "1.2.3.4"},
		{"two hops: spoofed entry left of the real ones is skipped", "6.6.6.6, 1.2.3.4, 76.76.21.9", 2, "1.2.3.4"},
		{"fewer entries than hops uses the left-most", "1.2.3.4", 2, "1.2.3.4"},
		{"IPv6 entry", "2001:db8::1", 1, "2001:db8::1"},
		{"garbage falls back to the peer", "not-an-ip", 1, "10.0.0.9"},
		{"empty header falls back to the peer", "", 1, "10.0.0.9"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, clientIP(tt.xff, peer, tt.hops))
		})
	}
}
