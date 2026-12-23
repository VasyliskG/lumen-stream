package identity

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"runtime"
	"strings"

	"golang.org/x/crypto/argon2"
)

// Argon2id parameters from the OWASP Password Storage Cheat Sheet. They are
// stored in every hash, so they can be raised later without breaking old ones.
const (
	argonMemory  = 19 * 1024 // KiB
	argonTime    = 2
	argonThreads = 1
	saltLength   = 16
	keyLength    = 32
)

var errMalformedHash = errors.New("malformed password hash")

// hashSlots bounds parallel hashing: each one needs about 19 MiB of memory.
var hashSlots = make(chan struct{}, max(2, runtime.NumCPU()))

// hashPassword returns an Argon2id hash in the PHC string format.
func hashPassword(password string) string {
	salt := make([]byte, saltLength)
	_, _ = rand.Read(salt) // crypto/rand.Read never fails
	key := deriveKey(password, salt, argonTime, argonMemory, argonThreads, keyLength)
	enc := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, argonMemory, argonTime, argonThreads,
		enc.EncodeToString(salt), enc.EncodeToString(key))
}

// verifyPassword reports whether the password matches the PHC string.
func verifyPassword(password, encoded string) (bool, error) {
	var (
		version, memory, time uint32
		threads               uint8
		rest                  string
	)
	n, err := fmt.Sscanf(encoded, "$argon2id$v=%d$m=%d,t=%d,p=%d$%s", &version, &memory, &time, &threads, &rest)
	if err != nil || n != 5 || version != argon2.Version || time == 0 || threads == 0 {
		return false, errMalformedHash
	}
	salt, key, err := decodeSaltAndKey(rest)
	if err != nil {
		return false, err
	}
	got := deriveKey(password, salt, time, memory, threads, uint32(len(key))) //nolint:gosec // decodeSaltAndKey bounds the length
	return subtle.ConstantTimeCompare(got, key) == 1, nil
}

func decodeSaltAndKey(s string) (salt, key []byte, err error) {
	saltPart, keyPart, ok := strings.Cut(s, "$")
	if !ok {
		return nil, nil, errMalformedHash
	}
	salt, err = base64.RawStdEncoding.DecodeString(saltPart)
	if err != nil {
		return nil, nil, errMalformedHash
	}
	key, err = base64.RawStdEncoding.DecodeString(keyPart)
	if err != nil || len(key) < 16 || len(key) > 64 {
		return nil, nil, errMalformedHash
	}
	return salt, key, nil
}

func deriveKey(password string, salt []byte, time, memory uint32, threads uint8, length uint32) []byte {
	hashSlots <- struct{}{}
	defer func() { <-hashSlots }()
	return argon2.IDKey([]byte(password), salt, time, memory, threads, length)
}
