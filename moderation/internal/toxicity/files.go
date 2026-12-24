package toxicity

import (
	"crypto/sha256"
	_ "embed" // for the checksums
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// checksums has the format of sha256sum, so "make moderation-model" checks the
// prepared files with the same list.
//
//go:embed model.sha256
var checksums string

// verify compares the files in the directory with the list.
func verify(dir, list string) error {
	for line := range strings.Lines(list) {
		want, name, ok := strings.Cut(strings.TrimSpace(line), "  ")
		if !ok {
			return fmt.Errorf("bad line in the list of checksums: %q", line)
		}
		got, err := sum(filepath.Join(dir, name))
		if err != nil {
			return fmt.Errorf("read the model: %w", err)
		}
		if got != want {
			return fmt.Errorf("model file %s has the SHA-256 %s, want %s", filepath.Join(dir, name), got, want)
		}
	}
	return nil
}

func sum(path string) (string, error) {
	file, err := os.Open(path) // #nosec G304 -- the administrator gives the path
	if err != nil {
		return "", err
	}
	defer func() { _ = file.Close() }()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}
