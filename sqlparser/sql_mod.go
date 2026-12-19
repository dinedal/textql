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

		// Only a direct FROM (SELECT column ...) can use nested shorthand.
		// Scalar and joined subqueries must not acquire extra input rows.
		if depth == 1 && !needsFrom && prev == "(" && strings.EqualFold(beforePrev, "from") &&
			strings.EqualFold(token, "select") && columnProjection(sql[pos+len(token):]) {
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

// A bare column or wildcard needs an input table. Literals and function calls
// such as SELECT 1 and SELECT count(*) are complete SQLite queries on their own.
func columnProjection(sql string) bool {
	first := true
	for _, token := range sqlTokens(sql) {
		if !first {
			return token != "(" && !strings.HasPrefix(token, "'")
		}
		first = false
		if token == "*" {
			return true
		}
		if token == "" || !(token[0] == '_' || token[0] >= 'a' && token[0] <= 'z' || token[0] >= 'A' && token[0] <= 'Z') {
			return false
		}
		switch strings.ToUpper(token) {
		case "TRUE", "FALSE", "NULL", "CURRENT_TIMESTAMP", "CURRENT_DATE", "CURRENT_TIME", "DISTINCT", "ALL", "CASE", "CAST", "NOT", "EXISTS":
			return false
		}
	}
	return false
}
