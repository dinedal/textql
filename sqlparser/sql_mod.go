package sqlparser

import "strings"

// Magicify supplies an omitted SELECT and FROM for simple TextQL queries.
// Columns identify input references in derived tables. Insert into the original
// SQL: formatting the legacy parser's AST changes SQLite identifiers and operators.
func Magicify(sql string, tableName string, columns ...string) string {
	if tableName == "" {
		return sql
	}

	var out strings.Builder
	copied := 0
	insertFrom := func(at int) {
		out.WriteString(sql[copied:at])
		out.WriteString(` FROM "`)
		out.WriteString(strings.ReplaceAll(tableName, `"`, `""`))
		out.WriteByte('"')
		copied = at
	}

	// Parentheses can introduce a function, a scalar query or a table source.
	// Only table sources that reference input columns need nested shorthand.
	type scope struct {
		depth                         int
		source, usesInput, from, done bool
	}
	current := scope{source: true, usesInput: true}
	var parents []scope
	var prev, beforePrev string
	var depth, lastEnd int
	for pos, token := range sqlTokens(sql) {
		if token == "" || prev == ";" {
			return sql
		}
		if prev == "" {
			switch strings.ToUpper(token) {
			case "ALTER", "ANALYZE", "ATTACH", "BEGIN", "COMMIT", "CREATE", "DELETE",
				"DETACH", "DROP", "END", "EXPLAIN", "INSERT", "PRAGMA", "REINDEX",
				"RELEASE", "ROLLBACK", "SAVEPOINT", "UPDATE", "VACUUM", "VALUES", "WITH",
				"WHERE", "GROUP", "HAVING", "ORDER", "LIMIT", "FROM", ")", ";":
				return sql
			case "SELECT":
			default:
				out.WriteString(sql[:pos])
				out.WriteString("SELECT ")
				copied = pos
			}
		} else if strings.EqualFold(prev, "replace") && beforePrev == "" && token != "(" {
			return sql // REPLACE statement rather than the replace() function
		}

		if prev == "(" && strings.EqualFold(token, "select") {
			source := depth == current.depth+1 && current.from &&
				(strings.EqualFold(beforePrev, "from") || strings.EqualFold(beforePrev, "join") || beforePrev == ",")
			parents = append(parents, current)
			current = scope{depth: depth, source: source}
		}
		if current.source && !current.done && !current.usesInput {
			// Test the preceding token so function names and AS aliases don't
			// count as column references, nor does the star in count(*).
			if prev == "*" {
				current.usesInput = depth == current.depth && (strings.EqualFold(beforePrev, "select") ||
					strings.EqualFold(beforePrev, "distinct") || beforePrev == "," || beforePrev == ".")
			} else if token != "(" && !strings.EqualFold(beforePrev, "as") && !strings.EqualFold(prev, "select") {
				current.usesInput = inputColumn(prev, columns)
			}
		}
		if depth == current.depth {
			switch {
			case strings.EqualFold(token, "union"), strings.EqualFold(token, "except"), strings.EqualFold(token, "intersect"):
				return sql
			case strings.EqualFold(token, "from"):
				if !strings.EqualFold(prev, "distinct") {
					current.from, current.done = true, true
				}
			case strings.EqualFold(token, "where"), strings.EqualFold(token, "group"), strings.EqualFold(token, "having"),
				strings.EqualFold(token, "order"), strings.EqualFold(token, "limit"), token == ")", token == ";":
				if !current.done && current.usesInput {
					insertFrom(lastEnd)
				}
				current.from, current.done = false, true
			}
		}
		switch token {
		case "(":
			depth++
		case ")":
			depth--
			if depth < 0 {
				return sql
			}
			if depth < current.depth {
				current = parents[len(parents)-1]
				parents = parents[:len(parents)-1]
			}
		}
		beforePrev, prev = prev, token
		lastEnd = pos + len(token)
	}
	if prev == "" || depth != 0 {
		return sql
	}
	if !current.done && current.usesInput {
		insertFrom(lastEnd)
	}
	if out.Len() == 0 {
		return sql
	}
	out.WriteString(sql[copied:])
	return out.String()
}

func inputColumn(token string, columns []string) bool {
	if token == "" {
		return false
	}
	switch c := token[0]; c {
	case '"', '`':
		token = strings.ReplaceAll(token[1:len(token)-1], token[:1]+token[:1], token[:1])
	case '[':
		token = token[1 : len(token)-1]
	default:
		if !wordByte(c) || c >= '0' && c <= '9' {
			return false
		}
	}
	for _, name := range columns {
		if strings.EqualFold(token, name) {
			return true
		}
	}
	return false
}
