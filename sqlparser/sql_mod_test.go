package sqlparser

import "testing"

func TestMagicifyPreservesSQLite(t *testing.T) {
	for _, sql := range []string{
		`SELECT trim("Parent First Name"), "Parent Email" NOT IN (SELECT "Student Email" FROM source) AS notin FROM source`,
		`SELECT "First" || ' ' || "Last" AS "Full Name" FROM source -- preserve case`,
		`WITH ids AS (SELECT 1 AS id) SELECT * FROM ids`,
		`SELECT 1 UNION ALL SELECT 2`,
		`INSERT INTO source VALUES ('from')`,
		`CREATE VIEW v AS SELECT * FROM source`,
		`SELECT (SELECT 1) FROM source`,
		`SELECT * FROM (SELECT 1)`,
		`SELECT * FROM (SELECT count(*))`,
		`SELECT * FROM (SELECT x'01')`,
		`SELECT * FROM (SELECT current_date)`,
		`SELECT count(*) FROM (SELECT null c0)`,
		`SELECT * FROM (SELECT true c0, false c1)`,
		`SELECT * FROM (SELECT current_date d, current_timestamp t, current_time h)`,
		`SELECT * FROM (SELECT 'a' COLLATE nocase)`,
		`SELECT * FROM (SELECT 1, sum(1) OVER w WINDOW w AS (ORDER BY 1))`,
		`SELECT count(*) FROM (SELECT 1 window)`,
		`SELECT count(*) FROM source JOIN (SELECT 1)`,
		`SELECT (SELECT count(*) FROM (SELECT 1)) FROM source`,
		`SELECT 'unfinished`,
		`/* comment only */`,
	} {
		if got := Magicify(sql, "source"); got != sql {
			t.Errorf("Magicify(%q) = %q, want unchanged", sql, got)
		}
	}
}

func TestMagicifyShorthand(t *testing.T) {
	for _, tt := range []struct{ sql, want string }{
		{`*`, `SELECT * FROM "a]""b"`},
		{`"Parent First Name" AS "First" FROM source`, `SELECT "Parent First Name" AS "First" FROM source`},
		{`SELECT trim("from") || ' it''s WHERE' AS "Name" WHERE [group] != ''`, `SELECT trim("from") || ' it''s WHERE' AS "Name" FROM "a]""b" WHERE [group] != ''`},
		{`/* from */ Count(*) -- tail`, `/* from */ SELECT Count(*) FROM "a]""b" -- tail`},
		{"SELECT * -- FROM\nORDER BY id;", "SELECT * FROM \"a]\"\"b\" -- FROM\nORDER BY id;"},
		{`count(*) from (select *)`, `SELECT count(*) from (select * FROM "a]""b")`},
		{`select * FROM (select x LIMIT 2) AS t`, `select * FROM (select x FROM "a]""b" LIMIT 2) AS t`},
		{`row_number() OVER (ORDER BY x) AS n`, `SELECT row_number() OVER (ORDER BY x) AS n FROM "a]""b"`},
		{`n, sum(n) OVER w WINDOW w AS (ORDER BY n)`, `SELECT n, sum(n) OVER w FROM "a]""b" WINDOW w AS (ORDER BY n)`},
		{`SELECT n, sum(n) OVER w /* note */ WINDOW /* c */ "w" AS (ORDER BY n) ORDER BY n DESC LIMIT 2`, `SELECT n, sum(n) OVER w FROM "a]""b" /* note */ WINDOW /* c */ "w" AS (ORDER BY n) ORDER BY n DESC LIMIT 2`},
		{`SELECT * FROM (SELECT n, sum(n) OVER w WINDOW w AS (ORDER BY n))`, `SELECT * FROM (SELECT n, sum(n) OVER w FROM "a]""b" WINDOW w AS (ORDER BY n))`},
		{`SELECT window`, `SELECT window FROM "a]""b"`},
		{`SELECT window AS x`, `SELECT window AS x FROM "a]""b"`},
		{`SELECT n window`, `SELECT n window FROM "a]""b"`},
		{`SELECT n AS window`, `SELECT n AS window FROM "a]""b"`},
	} {
		if got := Magicify(tt.sql, `a]"b`); got != tt.want {
			t.Errorf("Magicify(%q) = %q, want %q", tt.sql, got, tt.want)
		}
	}
}
