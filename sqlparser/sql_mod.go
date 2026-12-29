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
				strings.EqualFold(token, "order"), strings.EqualFold(token, "limit"), token == ")", token == ";",
				prev != "" && strings.EqualFold(token, "window") && startsWindowClause(sql[pos+len(token):]):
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
	type probe struct {
		start, end int
		identifier string
	}
	var probes []probe
	render := func(sites []site) string {
		var out strings.Builder
		copied := 0
		remaining := probes
		insert := func(at int, text string) {
			for len(remaining) > 0 && remaining[0].start < at {
				p := remaining[0]
				out.WriteString(sql[copied:p.start])
				out.WriteString(p.identifier)
				copied, remaining = p.end, remaining[1:]
			}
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
		if out.Len() == 0 && len(remaining) == 0 {
			return sql
		}
		insert(len(sql), "")
		return out.String()
	}
	if resolves == nil || len(nested) == 0 {
		return render(nested)
	}

	// Let SQLite resolve aliases, correlated references, rowid and schema
	// changes before supplying any nested FROM. Never execute a probe.
	// A double-quoted name may silently become a string without FROM. Probe
	// with strict quoting only where SQLite can bind it; preserve the spelling
	// of string fallbacks and any expressions referenced by generated name.
	if strings.Contains(sql, `"`) {
		for pos, token := range sqlTokens(sql) {
			if strings.HasPrefix(token, `"`) {
				name := strings.ReplaceAll(token[1:len(token)-1], `""`, `"`)
				quoted := "`" + strings.ReplaceAll(name, "`", "``") + "`"
				probes = append(probes, probe{pos, pos + len(token), quoted})
			}
		}
		if len(probes) > 0 && !resolves(render(nested)) {
			all := probes
			probes = probes[:0]
			for _, p := range all {
				probes = append(probes, p)
				if !resolves(render(nested)) {
					probes = probes[:len(probes)-1]
				}
			}
		}
	}
	if resolves(render(nil)) {
		probes = nil
		return render(nil)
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
			if !resolves(render(nested)) {
				nested[i].at = at
			}
		}
	}
	if !resolves(render(nested)) {
		nested = nil
	}
	probes = nil // Execute original SQL tokens, never the probe spelling.
	return render(nested)
}

func constant(token string) bool {
	switch strings.ToLower(token) {
	case "true", "false", "null", "current_timestamp", "current_date", "current_time":
		return true
	}
	return false
}

func columnReference(before, token, after string) bool {
	if token == "" || after == "(" || strings.EqualFold(before, "as") || strings.EqualFold(before, "collate") || strings.EqualFold(before, "over") {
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

// SQLite treats WINDOW as a clause only before "<name> AS ("; bare window
// remains usable as a column name or alias.
func startsWindowClause(rest string) bool {
	step := 0
	for _, token := range sqlTokens(rest) {
		if token == "" {
			return false
		}
		switch step {
		case 0:
			switch token[0] {
			case '"', '`', '[':
			default:
				if !wordByte(token[0]) || token[0] >= '0' && token[0] <= '9' {
					return false
				}
			}
		case 1:
			if !strings.EqualFold(token, "as") {
				return false
			}
		case 2:
			return token == "("
		}
		step++
	}
	return false
}
