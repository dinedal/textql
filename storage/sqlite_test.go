package storage

import (
	"database/sql"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dinedal/textql/v2/inputs"
)

const simpleCSV = `a,b,c
1,2,3
4,5,6`

func newStorage(t *testing.T) *SQLite3Storage {
	t.Helper()
	s, err := NewSQLite3StorageWithDefaults()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	return s
}

func csvInput(t *testing.T, name, data string) inputs.Input {
	t.Helper()
	in, err := inputs.NewCSVInput(&inputs.CSVInputOptions{
		HasHeader: true,
		Separator: ',',
		ReadFrom:  strings.NewReader(data),
	})
	if err != nil {
		t.Fatal(err)
	}
	in.SetName(name)
	return in
}

func load(t *testing.T, s *SQLite3Storage, name, data string) {
	t.Helper()
	if err := s.LoadInput(csvInput(t, name, data)); err != nil {
		t.Fatal(err)
	}
}

func checkScalar(t *testing.T, s *SQLite3Storage, query string, want any) {
	t.Helper()
	rows, err := s.ExecuteSQLString(query)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	if !rows.Next() {
		t.Fatalf("%q returned no rows: %v", query, rows.Err())
	}
	var got any
	if err := rows.Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("%q returned %v, want %v", query, got, want)
	}
	if rows.Next() || rows.Err() != nil {
		t.Fatalf("expected one row for %q: %v", query, rows.Err())
	}
}

func TestSQLiteStorageExecuteSQLString(t *testing.T) {
	s := newStorage(t)
	load(t, s, "example.csv", simpleCSV)
	for _, query := range []string{"select count(*) from example", "count(*) from example", "count(*)", "count(*) from (select *)"} {
		checkScalar(t, s, query, int64(2))
	}
	checkScalar(t, s, "select count(*) from example where cast(a as text) regexp '^1$'", int64(1))
	result, err := s.Exec("insert into example values (7,8,9)")
	if err != nil {
		t.Fatal(err)
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		t.Fatalf("affected %d rows, want 1: %v", n, err)
	}
	checkScalar(t, s, "count(*)", int64(3))
}

func TestExecResolvesCurrentSchema(t *testing.T) {
	s := newStorage(t)
	load(t, s, "example.csv", simpleCSV)
	if _, err := s.Exec("alter table example rename column a to qty"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Exec("select * from (select qty, rowid)"); err != nil {
		t.Fatal(err)
	}
	checkScalar(t, s, "select sum(qty) from (select qty)", int64(5))
	checkScalar(t, s, "select n from (select (select count(*) from (select qty)) as n)", int64(2))
}

func TestEmptySQL(t *testing.T) {
	s := newStorage(t)
	for _, query := range []string{"", " \t\r\n"} {
		if rows, err := s.ExecuteSQLString(query); err != nil || rows != nil {
			t.Fatalf("unexpected query output for %q: %v, %v", query, rows, err)
		}
		if result, err := s.Exec(query); err != nil || result != nil {
			t.Fatalf("unexpected exec output for %q: %v, %v", query, result, err)
		}
	}
}

func TestWhitespaceLoadsAsNull(t *testing.T) {
	s := newStorage(t)
	load(t, s, "example.csv", "a,b,c\n  , ,\n1,2,3\n4,5,6")
	checkScalar(t, s, "max(a)", int64(4))
	checkScalar(t, s, "max(b)", int64(5))
	checkScalar(t, s, "select count(*) from example where a is null and b is null and c is null", int64(1))
	checkScalar(t, s, "select count(*) from example where typeof(a) = 'integer' and typeof(b) = 'integer'", int64(2))
}

func TestQuotedIdentifiersAndAppend(t *testing.T) {
	s := newStorage(t)
	const name = `sales ]".csv.csv`
	load(t, s, name, `"unit ]"" cost",qty
10,2`)
	load(t, s, name, `"unit ]"" cost",qty
20,3`)
	if err := s.LoadInput(csvInput(t, name, `qty,"unit ]"" cost"
3,20`)); err == nil {
		t.Fatal("accepted reordered columns")
	}
	checkScalar(t, s, `select sum("unit ]"" cost" * qty) from "sales ]"".csv"`, int64(80))
	checkScalar(t, s, "count(*)", int64(2))
}

type failingInput struct{ inputs.Input }

func (in failingInput) ReadRecord() ([]string, error) {
	row, err := in.Input.ReadRecord()
	if err == io.EOF {
		return nil, io.ErrUnexpectedEOF
	}
	return row, err
}

func TestImportRollback(t *testing.T) {
	s := newStorage(t)
	if err := s.LoadInput(failingInput{csvInput(t, "broken", simpleCSV)}); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("expected read error, got %v", err)
	}
	load(t, s, "example", simpleCSV)
	checkScalar(t, s, "select count(*) from sqlite_master where name = 'broken'", int64(0))
	if _, err := s.Exec("create unique index unique_a on example(a)"); err != nil {
		t.Fatal(err)
	}
	for _, data := range []string{"a,b,c\n7,8,9\n1,2,3", "a,b,c\n7,8,9\n1,2,3,4"} {
		if err := s.LoadInput(csvInput(t, "example", data)); err == nil {
			t.Fatalf("accepted invalid input %q", data)
		}
		checkScalar(t, s, "count(*)", int64(2))
	}
}

func TestSQLiteStorageSaveTo(t *testing.T) {
	first, second := newStorage(t), newStorage(t)
	load(t, first, "example", simpleCSV)
	load(t, second, "example", "a,b,c\n7,8,9")
	dir := t.TempDir()
	if err := first.SaveTo(filepath.Join(dir, "missing", "test.db")); err == nil {
		t.Fatal("saving into a nonexistent directory succeeded")
	}
	path := filepath.Join(dir, "saved data.db")
	checkBackup(t, first, path, 5)
	checkBackup(t, second, path, 7)
}

func checkBackup(t *testing.T, s *SQLite3Storage, path string, want int) {
	t.Helper()
	if err := s.SaveTo(path); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var integrity string
	if err := db.QueryRow("pragma integrity_check").Scan(&integrity); err != nil || integrity != "ok" {
		t.Fatalf("backup integrity: %q, %v", integrity, err)
	}
	var got int
	if err := db.QueryRow("select sum(a) from example").Scan(&got); err != nil || got != want {
		t.Fatalf("saved sum = %d, want %d: %v", got, want, err)
	}
}
