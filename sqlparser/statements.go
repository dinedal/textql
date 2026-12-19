package sqlparser

import (
	"errors"
	"strings"
)

// SplitStatements separates SQLite statements at unquoted semicolons, ignoring
// empty statements and comments without SQL. Validate quotes before any writes.
func SplitStatements(sql string) ([]string, error) {
	sql = strings.TrimPrefix(sql, "\ufeff")
	var statements []string
	start, hasSQL := 0, false
	for pos, token := range sqlTokens(sql) {
		if token == "" {
			return nil, errors.New("unterminated SQL quote")
		}
		if token != ";" {
			hasSQL = true
			continue
		}
		if hasSQL {
			statements = append(statements, strings.TrimSpace(sql[start:pos]))
		}
		start, hasSQL = pos+1, false
	}
	if hasSQL {
		statements = append(statements, strings.TrimSpace(sql[start:]))
	}
	return statements, nil
}

// sqlTokens yields byte offsets and original spellings, skipping whitespace
// and comments. An empty token signals an unterminated quote.
func sqlTokens(sql string) func(func(int, string) bool) {
	return func(yield func(int, string) bool) {
		for i := 0; i < len(sql); {
			start, c := i, sql[i]
			i++
			switch {
			case c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f':
				continue
			case c == '-' && i < len(sql) && sql[i] == '-':
				for i < len(sql) && sql[i] != '\n' {
					i++
				}
				continue
			case c == '/' && i < len(sql) && sql[i] == '*':
				end := strings.Index(sql[i+1:], "*/")
				if end < 0 {
					return // SQLite treats the rest of the input as a comment.
				}
				i += end + 3
				continue
			case c == '\'' || c == '"' || c == '`' || c == '[':
				if c == '[' {
					c = ']'
				}
				for {
					end := strings.IndexByte(sql[i:], c)
					if end < 0 {
						yield(start, "")
						return
					}
					i += end + 1
					if c == ']' || i == len(sql) || sql[i] != c {
						break
					}
					i++ // doubled delimiter
				}
			case wordByte(c) || c == ':' || c == '@':
				for i < len(sql) && wordByte(sql[i]) {
					i++
				}
			}
			if !yield(start, sql[start:i]) {
				return
			}
		}
	}
}

func wordByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '$' || c >= 0x80
}
