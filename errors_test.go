package hyperliquid

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestErrorMessages(t *testing.T) {
	t.Run("APIError carries the code and the message", func(t *testing.T) {
		err := APIError{Code: 429, Message: "rate limited"}

		require.EqualError(t, err, "API error 429: rate limited")
	})

	t.Run("ValidationError carries the field and the message", func(t *testing.T) {
		err := ValidationError{Field: "size", Message: "must be positive"}

		require.EqualError(t, err, "validation error on field size: must be positive")
	})
}

func TestIsWalletDoesNotExistError(t *testing.T) {
	type testCase struct {
		name string
		err  error
		want bool
	}

	testCases := []testCase{
		{name: "nil error", err: nil, want: false},
		{
			name: "server message for an unknown wallet",
			err:  errors.New("User or API Wallet 0xabc does not exist."),
			want: true,
		},
		{
			name: "something else does not exist",
			err:  errors.New("order does not exist"),
			want: false,
		},
		{name: "unrelated error", err: errors.New("insufficient margin"), want: false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got := IsWalletDoesNotExistError(tc.err)

			require.Equal(t, tc.want, got)
		})
	}
}
