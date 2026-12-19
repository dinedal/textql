package util

import (
	"os"
	"path/filepath"
	"strings"
)

// CleanPath expands ~/ without requiring an account for ordinary paths.
func CleanPath(path string) (string, error) {
	if path == "" {
		return "", nil
	}
	if rest, ok := strings.CutPrefix(path, "~/"); ok {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		path = filepath.Join(home, rest)
	}
	return filepath.Abs(path)
}

// SplitSource separates a label:path argument without splitting a Windows drive.
func SplitSource(source string) (label, path string) {
	if filepath.IsAbs(source) && filepath.VolumeName(source) != "" {
		return "", source
	}
	if label, path, ok := strings.Cut(source, ":"); ok {
		return label, path
	}
	return "", source
}
