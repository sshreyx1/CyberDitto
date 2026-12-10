package iam

import (
	"errors"
	"strings"
	"testing"
)

func TestNormalisePasskeyName(t *testing.T) {
	for _, c := range []struct {
		in, want string
		err      error
	}{
		{"  Work laptop ", "Work laptop", nil},
		{"", DefaultPasskeyName, nil},
		{"   ", DefaultPasskeyName, nil},
		{"Ключ телефона", "Ключ телефона", nil},
		{strings.Repeat("a", 64), strings.Repeat("a", 64), nil},
		{strings.Repeat("a", 65), "", ErrInvalidPasskeyName},
		{"bad\nname", "", ErrInvalidPasskeyName},
		{"bad\x7fname", "", ErrInvalidPasskeyName},
		{"bad\xffname", "", ErrInvalidPasskeyName},
	} {
		got, err := NormalisePasskeyName(c.in)
		if got != c.want || !errors.Is(err, c.err) {
			t.Errorf("NormalisePasskeyName(%q) = %q, %v; want %q, %v", c.in, got, err, c.want, c.err)
		}
	}
}
