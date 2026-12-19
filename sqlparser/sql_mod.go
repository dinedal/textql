package sqlparser

import (
	"slices"
	"strings"
)

// Magicify adds SELECT and FROM to simple TextQL queries without reformatting
// SQLite identifiers, literals or operators. It assumes unbound names refer to
// the input. Storage uses Expand to check bindings against the live database.
func Magicify(sql, tableName string) string {
	return Expand(sql, tableName, nil)
}

// Expand uses SQLite preparation to decide which derived tables require an
// input. A nil resolver uses only the syntactic shorthand rules.
func Expand(sql, tableName string, resolves func(string) bool) string {
	if tableName == "" {
		return sql
	}
	type scope struct {
		depth, first                         int
		source, from, done, column, compound bool
	}
	current := scope{source: true}
	var parents []scope
	type site struct{ at, depth int }
	var nested []site
	selectAt, fromAt := -1, -1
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
				selectAt = pos
			}
		} else if strings.EqualFold(prev, "replace") && beforePrev == "" && token != "(" {
			return sql // REPLACE statement rather than the replace() function
		}

		if prev == "(" && strings.EqualFold(token, "select") {
			source := depth == current.depth+1 && current.from && !current.compound &&
				(strings.EqualFold(beforePrev, "from") || strings.EqualFold(beforePrev, "join") || beforePrev == ",")
			parents = append(parents, current)
			current = scope{depth: depth, source: source, first: len(nested)}
		}
		if resolves == nil && current.source && current.depth > 0 && !current.done && !current.column {
			current.column = columnReference(beforePrev, prev, token)
		}
		if depth == current.depth {
			switch {
			case strings.EqualFold(token, "union"), strings.EqualFold(token, "except"), strings.EqualFold(token, "intersect"):
				if depth == 0 {
					return sql
				}
				// Leave only this compound expression alone, not its siblings.
				nested = nested[:current.first]
				current.compound, current.done = true, true
			case strings.EqualFold(token, "from"):
				if !strings.EqualFold(prev, "distinct") {
					current.from, current.done = true, true
				}
			case strings.EqualFold(token, "where"), strings.EqualFold(token, "group"), strings.EqualFold(token, "having"),
				strings.EqualFold(token, "order"), strings.EqualFold(token, "limit"), token == ")", token == ";":
				if !current.done && current.source {
					if depth == 0 {
						fromAt = lastEnd
					} else if resolves != nil || current.column {
						nested = append(nested, site{lastEnd, depth})
					}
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
	if !current.done {
		fromAt = lastEnd
	}
	if selectAt < 0 && fromAt < 0 && len(nested) == 0 {
		return sql
	}
	from := ` FROM "` + strings.ReplaceAll(tableName, `"`, `""`) + `"`
	render := func(sites []site) string {
		var out strings.Builder
		copied := 0
		insert := func(at int, text string) {
			out.WriteString(sql[copied:at])
			out.WriteString(text)
			copied = at
		}
		if selectAt >= 0 {
			insert(selectAt, "SELECT ")
		}
		root := fromAt
		for _, site := range sites {
			at := site.at
			if at < 0 {
				continue
			}
			if root >= 0 && root < at {
				insert(root, from)
				root = -1
			}
			insert(at, from)
		}
		if root >= 0 {
			insert(root, from)
		}
		if out.Len() == 0 {
			return sql
		}
		out.WriteString(sql[copied:])
		return out.String()
	}
	if resolves == nil || len(nested) == 0 {
		return render(nested)
	}

	// Let SQLite resolve aliases, correlated references, rowid and schema
	// changes before supplying any nested FROM. Never execute a probe.
	plain := render(nil)
	check := resolves
	// Requoting can itself change generated column names or invalidate a
	// SQLite string fallback. Only use strict probes if the expansion binds.
	if strings.Contains(sql, `"`) && resolves(strictIdentifiers(render(nested))) {
		check = func(query string) bool { return resolves(strictIdentifiers(query)) }
	}
	if check(plain) {
		return plain
	}
	// Drop enclosing inputs first: otherwise an inner column can bind to an
	// invented outer table, turning shorthand into a correlated subquery.
	if len(nested) > 1 {
		order := make([]int, len(nested))
		for i := range order {
			order[i] = i
		}
		slices.SortStableFunc(order, func(i, j int) int { return nested[i].depth - nested[j].depth })
		for _, i := range order {
			at := nested[i].at
			nested[i].at = -1
			if !check(render(nested)) {
				nested[i].at = at
			}
		}
	}
	expanded := render(nested)
	if !check(expanded) {
		return plain
	}
	return expanded
}

// SQLite can interpret an unbound double-quoted identifier as a string. Use
// strict identifier quoting for preparation only; execute the original tokens.
func strictIdentifiers(sql string) string {
	if !strings.Contains(sql, `"`) {
		return sql
	}
	var out strings.Builder
	copied := 0
	for pos, token := range sqlTokens(sql) {
		if !strings.HasPrefix(token, `"`) {
			continue
		}
		name := strings.ReplaceAll(token[1:len(token)-1], `""`, `"`)
		out.WriteString(sql[copied:pos])
		out.WriteByte('`')
		out.WriteString(strings.ReplaceAll(name, "`", "``"))
		out.WriteByte('`')
		copied = pos + len(token)
	}
	if copied == 0 {
		return sql
	}
	out.WriteString(sql[copied:])
	return out.String()
}

func constant(token string) bool {
	switch strings.ToLower(token) {
	case "true", "false", "null", "current_timestamp", "current_date", "current_time":
		return true
	}
	return false
}

func columnReference(before, token, after string) bool {
	if token == "" || after == "(" || strings.EqualFold(before, "as") || strings.EqualFold(before, "collate") {
		return false
	}
	if token == "*" {
		return strings.EqualFold(before, "select") || strings.EqualFold(before, "distinct") || before == "," || before == "."
	}
	if before != "" && (before[0] >= '0' && before[0] <= '9' || before[0] == '\'' || before == ")" || constant(before)) {
		return false // implicit alias
	}
	switch token[0] {
	case '"', '`', '[':
		return true
	}
	if !wordByte(token[0]) || token[0] >= '0' && token[0] <= '9' || strings.HasPrefix(after, "'") {
		return false
	}
	_, keyword := keywords[strings.ToLower(token)]
	return !keyword && !constant(token) && !strings.EqualFold(token, "collate")
}
