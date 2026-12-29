package identity

import (
	_ "embed"
	"strings"
	"sync"
)

// The most used passwords of at least ten characters, in lower case. The source is
// the list of the British NCSC from https://github.com/danielmiessler/SecLists (MIT).
//
//go:embed common_passwords.txt
var commonPasswordsFile string

var commonPasswords = sync.OnceValue(func() map[string]struct{} {
	known := map[string]struct{}{}
	for line := range strings.Lines(commonPasswordsFile) {
		known[strings.TrimSpace(line)] = struct{}{}
	}
	return known
})

func isCommonPassword(password string) bool {
	_, found := commonPasswords()[strings.ToLower(password)]
	return found
}
