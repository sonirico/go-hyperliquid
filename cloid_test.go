package hyperliquid

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// The server reads the cloid as 16 bytes and hashes it back as lower case hex.
// An upper case cloid is signed as given, so the server recovers another signer
// and answers "User or API Wallet 0x... does not exist" with an address that is
// not the caller's.
func TestNormalizeCloid(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "lower case with prefix",
			in:   "0x00000000000000000000000000abcdef",
			want: "0x00000000000000000000000000abcdef",
		},
		{
			name: "lower case without prefix",
			in:   "00000000000000000000000000abcdef",
			want: "0x00000000000000000000000000abcdef",
		},
		{
			name: "upper case hex",
			in:   "0x00000000000000000000000000ABCDEF",
			want: "0x00000000000000000000000000abcdef",
		},
		{
			name: "upper case without prefix",
			in:   "00000000000000000000000000ABCDEF",
			want: "0x00000000000000000000000000abcdef",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := tt.in
			got, err := normalizeCloid(&in)
			require.NoError(t, err)
			require.NotNil(t, got)
			require.Equal(t, tt.want, *got)
		})
	}

	t.Run("empty is no cloid", func(t *testing.T) {
		empty := ""
		got, err := normalizeCloid(&empty)
		require.NoError(t, err)
		require.Nil(t, got)
	})

	t.Run("wrong length", func(t *testing.T) {
		short := "0xabc"
		_, err := normalizeCloid(&short)
		require.Error(t, err)
	})

	t.Run("not hex", func(t *testing.T) {
		bad := "0x0000000000000000000000000000zzzz"
		_, err := normalizeCloid(&bad)
		require.Error(t, err)
	})
}
