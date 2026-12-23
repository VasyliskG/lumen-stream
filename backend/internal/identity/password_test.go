package identity

import (
	"strings"
	"testing"
)

func TestPasswordRoundTrip(t *testing.T) {
	const password = "правильний пароль 1"
	hash := hashPassword(password)

	if !strings.HasPrefix(hash, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Errorf("unexpected hash format: %s", hash)
	}
	if hash == hashPassword(password) {
		t.Error("two hashes of one password must differ by salt")
	}
	for candidate, want := range map[string]bool{password: true, password + " ": false, "": false} {
		got, err := verifyPassword(candidate, hash)
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("verifyPassword(%q) = %v, want %v", candidate, got, want)
		}
	}
}

func TestVerifyMalformedHash(t *testing.T) {
	for _, hash := range []string{
		"",
		"plain",
		"$argon2i$v=19$m=19456,t=2,p=1$c2FsdHNhbHQ$a2V5",
		"$argon2id$v=19$m=19456,t=0,p=1$c2FsdHNhbHQ$" + strings.Repeat("A", 43),
		"$argon2id$v=19$m=19456,t=2,p=1$c2FsdHNhbHQ",
		"$argon2id$v=19$m=19456,t=2,p=1$c2FsdHNhbHQ$short",
	} {
		if ok, err := verifyPassword("x", hash); ok || err == nil {
			t.Errorf("verifyPassword with hash %q = %v, %v; want an error", hash, ok, err)
		}
	}
}
