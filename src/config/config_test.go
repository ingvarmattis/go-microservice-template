package config

import (
	"errors"
	"testing"
)

func TestTelegramNeedsChats(t *testing.T) {
	for _, tc := range []struct {
		name, token, chats string
		want               error
	}{
		{"telegram off", "", "", nil},
		{"token with chats", "123:abc", "1,2", nil},
		{"token without chats", "123:abc", "", ErrTelegramChats},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("EXAMPLE_POSTGRES_URL", "postgres://localhost/test")
			t.Setenv("EXAMPLE_TELEGRAM_TOKEN", tc.token)
			t.Setenv("EXAMPLE_TELEGRAM_ALLOWED_CHAT_IDS", tc.chats)

			if _, err := FromEnv(); !errors.Is(err, tc.want) {
				t.Fatalf("FromEnv() error = %v, want %v", err, tc.want)
			}
		})
	}
}
