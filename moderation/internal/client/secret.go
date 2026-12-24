package client

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
)

const (
	// The start of every key tells people and secret scanners what it is.
	secretStart = "lsm_"
	// prefixLength is the part that stays readable, to tell keys apart.
	prefixLength = len(secretStart) + 8
)

func newSecret() string {
	random := make([]byte, 32)
	_, _ = rand.Read(random) // never fails, see crypto/rand
	return secretStart + base64.RawURLEncoding.EncodeToString(random)
}

// hashSecret uses a fast hash: a key has 256 random bits, so it cannot be
// guessed like a password, and it is checked on every request.
func hashSecret(secret string) []byte {
	sum := sha256.Sum256([]byte(secret))
	return sum[:]
}
