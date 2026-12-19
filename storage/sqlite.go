package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/url"
	"path/filepath"
	"slices"
	"strings"

	"github.com/dinedal/textql/v2/inputs"
	"github.com/dinedal/textql/v2/sqlparser"
	"github.com/mattn/go-sqlite3"
)

// SQLite3Storage is an in-memory SQLite database. Close query rows before
// starting another operation: the database belongs to one connection.
type SQLite3Storage struct {
	db             *sql.DB
	firstTableName string
}

var _ Storage = (*SQLite3Storage)(nil)

// SQLite3Options are options passed into SQLite3 connection as needed.
type SQLite3Options struct{}

func init() {
	sql.Register("sqlite3_textql", &sqlite3.SQLiteDriver{
		ConnectHook: func(conn *sqlite3.SQLiteConn) error {
			// The extension is optional and has a platform-specific suffix.
			for _, suffix := range []string{".so", ".dylib", ".dll"} {
				if conn.LoadExtension("libgo-sqlite3-extension-functions"+suffix, "sqlite3_extension_init") == nil {
					break
				}
			}
			return conn.RegisterFunc("regexp", regExp, true)
		},
	})
}

// NewSQLite3StorageWithDefaults opens an in-memory database with default options.
func NewSQLite3StorageWithDefaults() (*SQLite3Storage, error) {
	return NewSQLite3Storage(&SQLite3Options{})
}

// NewSQLite3Storage opens an in-memory database.
func NewSQLite3Storage(_ *SQLite3Options) (*SQLite3Storage, error) {
	db, err := sql.Open("sqlite3_textql", ":memory:")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		return nil, errors.Join(err, db.Close())
	}
	return &SQLite3Storage{db: db}, nil
}

func quoteIdentifier(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

// LoadInput atomically creates a table or appends to one with the same header.
func (s *SQLite3Storage) LoadInput(input inputs.Input) error {
	name := input.Name()
	if ext := filepath.Ext(name); ext != name {
		name = strings.TrimSuffix(name, ext)
	}
	if name == "" || strings.ContainsRune(name, 0) {
		return fmt.Errorf("invalid table name %q", name)
	}
	header := input.Header()
	if len(header) == 0 {
		return fmt.Errorf("table %q has no columns", name)
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	table := quoteIdentifier(name)
	if err := prepareTable(tx, table, header); err != nil {
		return fmt.Errorf("prepare table %q: %w", name, err)
	}
	if err := insertRows(tx, table, len(header), input); err != nil {
		return fmt.Errorf("load table %q: %w", name, err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit table %q: %w", name, err)
	}
	if s.firstTableName == "" {
		s.firstTableName = name
	}
	return nil
}

func prepareTable(tx *sql.Tx, table string, header []string) error {
	columns := make([]string, len(header))
	for i, name := range header {
		if strings.ContainsRune(name, 0) {
			return fmt.Errorf("invalid column name %q", name)
		}
		columns[i] = quoteIdentifier(name) + " NUMERIC"
	}
	if _, err := tx.Exec("CREATE TABLE IF NOT EXISTS " + table + " (" + strings.Join(columns, ", ") + ")"); err != nil {
		return err
	}
	// Inserts are positional, so a different column order would corrupt data.
	rows, err := tx.Query("SELECT * FROM " + table + " LIMIT 0")
	if err != nil {
		return err
	}
	names, err := rows.Columns()
	if err := errors.Join(err, rows.Close()); err != nil {
		return err
	}
	if !slices.Equal(names, header) {
		return fmt.Errorf("columns %q do not match existing columns %q", header, names)
	}
	return nil
}

func insertRows(tx *sql.Tx, table string, width int, input inputs.Input) (err error) {
	stmt, err := tx.Prepare("INSERT INTO " + table + " VALUES (?" + strings.Repeat(",?", width-1) + ")")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, stmt.Close()) }()
	args := make([]any, width)
	for n := 1; ; n++ {
		row, err := input.ReadRecord()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return fmt.Errorf("record %d: %w", n, err)
		}
		if len(row) != width {
			return fmt.Errorf("record %d: got %d fields, expected %d", n, len(row), width)
		}
		for i, value := range row {
			if strings.TrimSpace(value) == "" {
				args[i] = nil
			} else {
				args[i] = value
			}
		}
		if _, err := stmt.Exec(args...); err != nil {
			return fmt.Errorf("record %d: %w", n, err)
		}
	}
}

func (s *SQLite3Storage) expand(query string) string {
	return sqlparser.Expand(query, s.firstTableName, func(candidate string) bool {
		stmt, err := s.db.Prepare(candidate)
		if err != nil {
			return false
		}
		return stmt.Close() == nil
	})
}

// ExecuteSQLString expands TextQL shorthand and returns rows for the caller to close.
func (s *SQLite3Storage) ExecuteSQLString(query string) (*sql.Rows, error) {
	if strings.TrimSpace(query) == "" {
		return nil, nil
	}
	return s.db.Query(s.expand(query))
}

// Exec expands TextQL shorthand and executes a statement without returning rows.
func (s *SQLite3Storage) Exec(query string) (sql.Result, error) {
	if strings.TrimSpace(query) == "" {
		return nil, nil
	}
	return s.db.Exec(s.expand(query))
}

// SaveTo copies the database to a file using SQLite's online backup API.
func (s *SQLite3Storage) SaveTo(path string) (err error) {
	if path == "" || strings.ContainsRune(path, 0) {
		return fmt.Errorf("invalid database path %q", path)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	// Escape filename characters that would otherwise be parsed as DSN options.
	// A Windows drive letter belongs in the URI path, not the authority.
	filename := filepath.ToSlash(abs)
	if !strings.HasPrefix(filename, "/") {
		filename = "/" + filename
	}
	uri := url.URL{Scheme: "file", Path: filename}
	src, err := s.db.Conn(context.Background())
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, src.Close()) }()
	dst, err := (&sqlite3.SQLiteDriver{}).Open(uri.String())
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, dst.Close()) }()
	return src.Raw(func(conn any) error {
		backup, err := dst.(*sqlite3.SQLiteConn).Backup("main", conn.(*sqlite3.SQLiteConn), "main")
		if err != nil {
			return err
		}
		done, err := backup.Step(-1)
		if err == nil && !done {
			err = errors.New("incomplete SQLite backup: database busy or locked")
		}
		return errors.Join(err, backup.Finish())
	})
}

// Close releases the in-memory database.
func (s *SQLite3Storage) Close() error {
	return s.db.Close()
}
