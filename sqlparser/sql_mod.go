package sqlparser

import "strings"

// Magicify supplies an omitted SELECT and FROM for simple TextQL queries.
// Insert into the original SQL: formatting the legacy parser's AST changes
// SQLite quoted identifiers, aliases and operators.
func Magicify(sql string, tableName string) string {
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

	var prev, beforePrev string
	var depth, selectDepth, lastEnd int
	var needsFrom bool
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
			needsFrom = true
		} else if strings.EqualFold(prev, "replace") && beforePrev == "" && token != "(" {
			return sql // REPLACE statement rather than the replace() function
		}

		// Only FROM subqueries get shorthand. Scalar subqueries such as
		// SELECT (SELECT 1) FROM t must keep their SQLite semantics.
		if prev == "(" && strings.EqualFold(token, "select") &&
			(strings.EqualFold(beforePrev, "from") || strings.EqualFold(beforePrev, "join")) {
			selectDepth, needsFrom = depth, true
		}
		if depth == selectDepth {
			switch {
			case strings.EqualFold(token, "union"), strings.EqualFold(token, "except"), strings.EqualFold(token, "intersect"):
				return sql
			case strings.EqualFold(token, "from"):
				if !strings.EqualFold(prev, "distinct") {
					needsFrom = false
				}
			case strings.EqualFold(token, "where"), strings.EqualFold(token, "group"), strings.EqualFold(token, "having"),
				strings.EqualFold(token, "order"), strings.EqualFold(token, "limit"), token == ")", token == ";":
				if needsFrom {
					insertFrom(lastEnd)
					needsFrom = false
				}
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
			if depth < selectDepth {
				selectDepth = depth
			}
		}
		beforePrev, prev = prev, token
		lastEnd = pos + len(token)
	}
	if depth != 0 {
		return sql
	}
	if needsFrom {
		insertFrom(lastEnd)
	}
	if out.Len() == 0 {
		return sql
	}
	out.WriteString(sql[copied:])
	return out.String()
}
