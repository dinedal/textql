package util

import (
	"encoding/hex"
	"fmt"
	"strings"
	"unicode/utf8"
)

// DetermineSeparator accepts a single character, tab, or a UTF-8 hex code.
func DetermineSeparator(delimiter string) (rune, error) {
	value := delimiter
	if delimiter == "tab" {
		return '\t', nil
	}
	if encoded, ok := strings.CutPrefix(delimiter, "0x"); ok {
		decoded, err := hex.DecodeString(encoded)
		if err != nil {
			return 0, fmt.Errorf("invalid delimiter %q: %w", delimiter, err)
		}
		value = string(decoded)
	}
	separator, n := utf8.DecodeRuneInString(value)
	if n != len(value) || separator == utf8.RuneError || strings.ContainsRune("\x00\r\n\"", separator) {
		return 0, fmt.Errorf("invalid delimiter %q: expected one CSV delimiter character", delimiter)
	}
	return separator, nil
}
