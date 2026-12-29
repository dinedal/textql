package main

import (
	"bytes"
	"database/sql"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func fixture(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

// A regular file models redirected stdin; the null device models no pipe.
func invoke(t *testing.T, stdin string, args ...string) (int, string, string) {
	t.Helper()
	file, err := os.Open(stdin)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	var out, diag bytes.Buffer
	code := run(args, file, &out, &diag)
	return code, out.String(), diag.String()
}

func success(t *testing.T, stdin, want string, args ...string) {
	t.Helper()
	code, out, diag := invoke(t, stdin, args...)
	if code != 0 || out != want || diag != "" {
		t.Fatalf("%q: exit %d, stdout %q (want %q), stderr %q", args, code, out, want, diag)
	}
}

func TestQueries(t *testing.T) {
	file := fixture(t, "1234.csv", "\ufeffFirst Name,Family Name,n\nAda,Lovelace,6\nGrace,Hopper,7\n")
	success(t, file, "13\n", "-header", "-sql", "select sum(n) from stdin;\n")
	success(t, os.DevNull, "2\n", "-header", "-sql", "count(1)", file)
	success(t, file, "Ada\nGrace\n", "-header", "-sql", "select [First Name]")
	success(t, file, "Ada Lovelace\nGrace Hopper\n", "-header", "-sql", `select "First Name" || ' ' || "Family Name" from stdin`)
	success(t, file, "Ada Lovelace\nGrace Hopper\n", "-header", "-sql", `concat("First Name", ' ', "Family Name")`)
	success(t, file, "+0000-00-01 00:00:00.000\n", "-header", "-sql", `select timediff('2026-01-02','2026-01-01') limit 1`)
	query := fixture(t, "query.sql", "\ufeff-- opening; note\nUPDATE stdin SET n = n+1; SELECT 'it''s;a', sum(n) FROM stdin;\n\n")
	success(t, file, "it's;a,15\n", "-header", "-sqlfile", query)
	success(t, file, "13\n", "-header", "-sqlfile", query, "-sql", "sum(n)")
}

func TestCarriageReturnRecords(t *testing.T) {
	// More than SQLite's column limit if the file is read as a single row.
	file := fixture(t, "records.csv", strings.Repeat("1,2\r", 3000))
	success(t, os.DevNull, "3000,6000\n", "-sql", "select count(*),sum(c1) from records", file)
	success(t, file, "3000\n", "-sql", "count(*)")
}

func checkSavedInt(t *testing.T, path, query string, want int) {
	t.Helper()
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var got int
	if err := db.QueryRow(query).Scan(&got); err != nil || got != want {
		t.Fatalf("%q on saved database: got %d, want %d, error = %v", query, got, want, err)
	}
}

func TestFlagAliases(t *testing.T) {
	file := fixture(t, "items.csv", "qty\n6\n7\n")
	success(t, file, "13\n", "--header", "--sql", "sum(qty)")
	path := filepath.Join(t.TempDir(), "saved.db")
	success(t, os.DevNull, "13\n", "-H", "-S", path, "-sql", "sum(qty)", file)
	checkSavedInt(t, path, "select sum(qty) from items", 13)
	if code, out, diag := invoke(t, file, "-q", "-sql", "select missing"); code != 1 || out != "" || diag != "" {
		t.Fatalf("-q: exit %d, stdout %q, stderr %q", code, out, diag)
	}
	if code, _, diag := invoke(t, os.DevNull, "-h"); code != 0 || !strings.Contains(diag, "Usage:") {
		t.Fatalf("-h: exit %d, stderr %q", code, diag)
	}
}

func TestExitOnEmpty(t *testing.T) {
	file := fixture(t, "items.csv", "qty\n6\n7\n")
	const empty = "select qty from stdin where qty > 7"
	success(t, file, "", "-header", "-sql", empty)
	for _, tc := range []struct {
		query string
		args  []string
		code  int
		out   string
	}{
		{empty, nil, 3, ""},
		{empty, []string{"-output-header"}, 3, "qty\n"},
		{empty, []string{"-output-file="}, 3, ""},
		{"select qty from stdin", []string{"-output-file="}, 0, ""},
		{"select null from stdin limit 1", nil, 0, "\n"},
		{"select count(*) from stdin where 0", nil, 0, "0\n"},
		{"update stdin set qty=0", nil, 0, ""},
		{empty + "; update stdin set qty=0; " + empty, nil, 3, ""},
		{empty + "; select sum(qty) from stdin", nil, 0, "13\n"},
		{"select sum(qty) from stdin; " + empty, nil, 0, "13\n"},
	} {
		args := append([]string{"-H", "--exit-on-empty", "-sql", tc.query}, tc.args...)
		if code, out, diag := invoke(t, file, args...); code != tc.code || out != tc.out || diag != "" {
			t.Fatalf("%q: exit %d, stdout %q, stderr %q; want %d, %q", args, code, out, diag, tc.code, tc.out)
		}
	}
	for _, query := range []string{empty + "; select missing from stdin", "select 1 union all select abs(-9223372036854775808)"} {
		code, _, diag := invoke(t, file, "-H", "-exit-on-empty", "-output-file=", "-sql", query)
		if code != 1 || diag == "" {
			t.Fatalf("%q: exit %d, stderr %q", query, code, diag)
		}
	}
}

func TestExitOnEmptyWithSave(t *testing.T) {
	file := fixture(t, "items.csv", "qty\n6\n7\n")
	script := fixture(t, "query.sql", "update stdin set qty=qty+1; select qty from stdin where qty > 8")
	path := filepath.Join(t.TempDir(), "items.db")
	code, out, diag := invoke(t, file, "-H", "-pretty", "-output-header", "-exit-on-empty", "-sqlfile", script, "--save-to", path)
	if code != 3 || !strings.Contains(out, "qty") || diag != "" {
		t.Fatalf("empty result: exit %d, stdout %q, stderr %q", code, out, diag)
	}
	checkSavedInt(t, path, "select sum(qty) from stdin", 15)
}

func TestSubqueries(t *testing.T) {
	file := fixture(t, "numbers.csv", "1\n2\n")
	for _, query := range []string{
		"select count(*) from stdin join (select 1)",
		"select count(*) from stdin, (select 1)",
		"select count(*) from (select *)",
	} {
		success(t, file, "2\n", "-sql", query)
	}
	success(t, file, "1\n1\n", "-sql", "select (select count(*) from (select 1)) from stdin")
	success(t, file, "1\n", "-sql", "select * from (select count(*))")
	success(t, file, "1\n", "-sql", "select * from (select 1 as c0)")
	success(t, file, "1\n2\n", "-sql", `select * from (select "c0")`)
	success(t, file, "1\n2\n", "-sql", "select * from (select [c0])")
	success(t, file, "1\n2\n", "-sql", "select * from (select distinct c0)")
	success(t, file, "1\n2\n", "-sql", "select * from (select * from (select *))")
	success(t, file, "3\n", "-sql", "select * from (select sum(c0))")
	success(t, file, "x,1\nx,2\n", "-sql", "select * from (select 'x', c0)")
	success(t, file, "4\n", "-sql", "select count(*) from stdin join (select c0)")
	success(t, file, "4\n", "-sql", "select count(*) from stdin, (select c0)")
}

func TestSQLiteBindingsInDerivedTables(t *testing.T) {
	file := fixture(t, "values.csv", "c0,x\n1,1\n2,2\n")
	for _, source := range []string{"(select 1 c0)", "(select x'01')", "(select 1 as x)", "(select count(*))"} {
		success(t, file, "1\n", "-header", "-sql", "select count(*) from "+source)
		success(t, file, "2\n", "-header", "-sql", "select count(*) from stdin join "+source)
		success(t, file, "2\n", "-header", "-sql", "select count(*) from stdin, "+source)
	}
	success(t, file, "1\n1\n", "-header", "-sql", "select (select count(*) from (select c0)) from stdin")
	success(t, file, "2\n", "-header", "-sql", "select n from (select (select count(*) from (select c0)) as n)")
	success(t, file, "2\n", "-header", "-sql", "select n from (select (select count(*) from (select c0)) as n) join (select 1)")
	success(t, file, "1\n1\n", "-header", "-sql", `select [length("c0")] from (select length("c0") from stdin) join (select 1)`)
	success(t, file, "1\n1\n1\n1\n", "-header", "-sql", `select [length("c0")] from (select length("c0") from stdin) join (select x)`)
	success(t, file, "literal\n", "-header", "-sql", `select "literal" from (select 1)`)
	success(t, file, "1,literal\n2,literal\n", "-header", "-sql", `select * from (select "c0", "literal")`)
	success(t, file, "1\n1\n1\n1\n", "-header", "-sql", `select [length("c0")] from (select length("c0") from stdin) join (select "x")`)
	success(t, file, "1,1\n1,2\n2,1\n2,2\n", "-header", "-sql", `select c0,x from (select c0) join (select "x", "literal") order by c0,x`)
	success(t, file, "1\n2\n", "-header", "-sql", "select c0 from stdin where exists (select 1 from (select c0) where c0=stdin.c0)")
	success(t, file, "1\n2\n", "-header", "-sql", "select c0 from stdin where c0 in (select * from (select c0))")
	success(t, file, "1,1\n2,1\n", "-header", "-sql", "select c0, (select 1 union select 2)")
	success(t, file, "1,1\n2,1\n", "-header", "-sql", "select c0, (select 1 except select 2)")
	success(t, file, "1,1\n2,1\n", "-header", "-sql", "select c0, (select 1 intersect select 1)")
	success(t, file, "4\n", "-header", "-sql", "select count(*) from (select c0) join (select 1 union select 2)")
	success(t, file, "2\n", "-header", "-sql", "select count(*) from (select c0) join (select 1 x)")
	success(t, file, "1\n2\n", "-header", "-sql", "alter table stdin rename column c0 to qty; select * from (select qty)")
	for _, id := range []string{"rowid", "_rowid_", "oid"} {
		success(t, file, "1\n2\n", "-header", "-sql", "select * from (select "+id+")")
	}
}

func TestWindowClauseShorthand(t *testing.T) {
	file := fixture(t, "numbers.csv", "n\n1\n2\n3\n")
	for _, query := range []string{
		"select n, sum(n) over w window w as (order by n)",
		"n, sum(n) over w window w as (order by n)",
		"select * from (select n, sum(n) over w window w as (order by n))",
	} {
		success(t, file, "1,1\n2,3\n3,6\n", "-header", "-sql", query)
	}
	success(t, file, "3,6\n2,3\n", "-header", "-sql", "select n, sum(n) over w window w as (order by n) order by n desc limit 2")
	success(t, file, "1,1\n", "-header", "-sql", "select * from (select 1, sum(1) over w window w as (order by 1))")
	winCol := fixture(t, "window.csv", "window\n4\n5\n")
	success(t, winCol, "4\n5\n", "-header", "-sql", "select window")
	success(t, file, "1\n2\n3\n", "-header", "-sql", "select n window")
	success(t, file, "1\n2\n3\n", "-header", "-sql", "select n as window")
}

func TestQuotedColumnNames(t *testing.T) {
	file := fixture(t, "source.csv", "Parent First Name,Parent Email,Student Email\nAda,a@x,a@x\nGrace,g@x,s@x\n")
	query := `SELECT trim("Parent First Name"), "Parent Email" NOT IN (SELECT "Student Email" FROM source) AS notin FROM source`
	success(t, os.DevNull, "Ada,0\nGrace,1\n", "-header", "-sql", query, file)
}

func TestFileAndTableOutput(t *testing.T) {
	people := fixture(t, "people.tsv", "id\tname\n1\tAda\n2\tGrace\n")
	orders := fixture(t, "orders.tsv", "id\tqty\n2\t10\n")
	out := filepath.Join(t.TempDir(), "data.txt")
	success(t, os.DevNull, "", "-header", "-dlm", "tab", "-sql", "select name,qty from people join sales using(id)", "-output-header", "-output-dlm", "0x7c", "-output-file", out, people, "sales:"+orders)
	if got, err := os.ReadFile(out); err != nil || string(got) != "name|qty\nGrace|10\n" {
		t.Fatalf("file output %q, error %v", got, err)
	}
	code, pretty, diag := invoke(t, people, "-header", "-dlm", "tab", "-pretty", "-sql", "select name where id=1; select name where id=2")
	if code != 0 || strings.Count(pretty, "Ada") != 1 || strings.Count(pretty, "Grace") != 1 {
		t.Fatalf("unexpected tables: %q (%s)", pretty, diag)
	}
}

func TestSavingWithoutOutput(t *testing.T) {
	file := fixture(t, "numbers.csv", "n\n6\n7\n")
	for _, tc := range []struct {
		args []string
		sum  int
	}{
		{nil, 13},
		{[]string{"-sql", "select *; update numbers set n=n+1; select *", "-output-file="}, 15},
	} {
		path := filepath.Join(t.TempDir(), "saved data.db")
		args := append([]string{"-header", "-save-to", path}, tc.args...)
		success(t, os.DevNull, "", append(args, file)...)
		db, err := sql.Open("sqlite3", path)
		if err != nil {
			t.Fatal(err)
		}
		var sum int
		err = db.QueryRow("select sum(n) from numbers").Scan(&sum)
		db.Close()
		if err != nil || sum != tc.sum {
			t.Fatalf("saved sum = %d, want %d: %v", sum, tc.sum, err)
		}
	}
}

func TestSaveRequiresInputOrSQL(t *testing.T) {
	path := filepath.Join(t.TempDir(), "saved.db")
	success(t, os.DevNull, "", "-save-to", path, "-sql", "create table t(n); insert into t values(42)")
	for _, args := range [][]string{nil, {t.TempDir()}, {"-sql", "-- no statements\n; /* empty */"}} {
		code, _, diag := invoke(t, os.DevNull, append([]string{"-save-to", path}, args...)...)
		if code == 0 || !strings.Contains(diag, "without input or SQL") {
			t.Fatalf("%q: exit %d, stderr %q", args, code, diag)
		}
	}
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var n int
	if err := db.QueryRow("select n from t").Scan(&n); err != nil || n != 42 {
		t.Fatalf("saved value = %d, error = %v", n, err)
	}
}

func TestFailedQueryDoesNotSave(t *testing.T) {
	file := fixture(t, "numbers.csv", "1\n2\n")
	path := filepath.Join(t.TempDir(), "saved.db")
	query := "select 1 union all select abs(-9223372036854775808); update numbers set c0=42"
	code, out, diag := invoke(t, os.DevNull, "-save-to", path, "-output-file=", "-sql", query, file)
	if code == 0 || out != "" || !strings.Contains(diag, "integer overflow") {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out, diag)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("unexpected backup after failed query: %v", err)
	}
}

func TestUnterminatedSQLPreservesOutput(t *testing.T) {
	output := fixture(t, "report.csv", "original\n")
	query := "select 1; select 'unfinished"
	script := fixture(t, "query.sql", query)
	for _, sql := range [][]string{{"-sql", query}, {"-sqlfile", script}} {
		for _, style := range []string{"-pretty", "-pretty=false"} {
			args := append([]string{"-output-file", output, style}, sql...)
			code, _, diag := invoke(t, os.DevNull, args...)
			if code == 0 || !strings.Contains(diag, "unterminated") {
				t.Fatalf("%q: exit %d, stderr %q", args, code, diag)
			}
			if data, err := os.ReadFile(output); err != nil || string(data) != "original\n" {
				t.Fatalf("output %q, error %v", data, err)
			}
		}
	}
}

func TestConsoleWithoutSQL(t *testing.T) {
	if _, err := exec.LookPath("sqlite3"); err != nil {
		t.Skip("console integration needs the optional sqlite3 executable")
	}
	file := fixture(t, "numbers.csv", "n\n6\n7\n")
	path := filepath.Join(t.TempDir(), "saved.db")
	success(t, os.DevNull, "", "-header", "-console", "-save-to", path, file)
	got, err := exec.Command("sqlite3", path, "select sum(n) from numbers").Output()
	if err != nil || strings.TrimSpace(string(got)) != "13" {
		t.Fatalf("sqlite3 read %q: %v", got, err)
	}
	success(t, os.DevNull, "", "-header", "-console", file)
	success(t, os.DevNull, "", "-console")
	if code, _, diag := invoke(t, os.DevNull, "-console", "-save-to", path); code == 0 || !strings.Contains(diag, "without input or SQL") {
		t.Fatalf("empty console backup: exit %d, stderr %q", code, diag)
	}
}

func TestDiagnostics(t *testing.T) {
	file := fixture(t, "example.csv", "n\n1\n")
	empty := fixture(t, "empty.csv", "")
	missing := filepath.Join(t.TempDir(), "missing", "file")
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"-save-to", missing, file}, "save "},
		{[]string{"-sqlfile", missing, file}, "missing"},
		{[]string{"-sql", "*", empty}, "empty input"},
		{[]string{"-sql", "select unknown", file}, "no such column"},
		{[]string{"-sql", "select 'unterminated", file}, "unterminated"},
		{[]string{"-sql", "select abs(-9223372036854775808)", file}, "overflow"},
		{[]string{"-header", file}, "specify -sql"},
	} {
		code, out, diag := invoke(t, os.DevNull, tc.args...)
		if code != 1 || out != "" || !strings.Contains(diag, tc.want) {
			t.Fatalf("%q: exit %d, stdout %q, stderr %q; want %q", tc.args, code, out, diag, tc.want)
		}
	}
	if code, out, diag := invoke(t, file, "-quiet", "-console"); code == 0 || out != "" || diag != "" {
		t.Fatalf("-quiet -console with stdin: exit %d, stdout %q, stderr %q", code, out, diag)
	}
}
