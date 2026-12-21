// Command textql runs SQLite queries over delimited text.
package main

import (
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/dinedal/textql/v2/inputs"
	"github.com/dinedal/textql/v2/outputs"
	"github.com/dinedal/textql/v2/sqlparser"
	"github.com/dinedal/textql/v2/storage"
	"github.com/dinedal/textql/v2/util"
)

//go:embed VERSION
var version string

type options struct {
	sql, sqlFile, saveTo, outputFile string
	delimiter, outputDelimiter       string
	header, outputHeader, pretty     bool
	console, quiet, version          bool
	exitOnEmpty, emptyResult         bool
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin *os.File, stdout, stderr io.Writer) int {
	var opts options
	flags := flag.NewFlagSet("textql", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.StringVar(&opts.sql, "sql", "", "SQL statements to run")
	flags.StringVar(&opts.sqlFile, "sqlfile", "", "Read SQL from a file instead of -sql")
	flags.StringVar(&opts.delimiter, "dlm", ",", "Input delimiter: a character, tab, or a hex code such as 0x7c")
	flags.BoolVar(&opts.header, "header", false, "Use the first record as column names")
	flags.BoolVar(&opts.header, "H", false, "Alias for -header")
	flags.BoolVar(&opts.outputHeader, "output-header", false, "Include column names in output")
	flags.StringVar(&opts.outputDelimiter, "output-dlm", ",", "Output delimiter: a character, tab, or a hex code such as 0x7c")
	flags.StringVar(&opts.outputFile, "output-file", "stdout", "Write results to this file; an empty name suppresses output")
	flags.StringVar(&opts.saveTo, "save-to", "", "Save the SQLite database to this file, replacing its contents")
	flags.StringVar(&opts.saveTo, "S", "", "Alias for -save-to")
	flags.BoolVar(&opts.console, "console", false, "Open the sqlite3 console after loading files and running SQL")
	flags.BoolVar(&opts.version, "version", false, "Print the version and exit")
	flags.BoolVar(&opts.quiet, "quiet", false, "Suppress runtime diagnostics")
	flags.BoolVar(&opts.quiet, "q", false, "Alias for -quiet")
	flags.BoolVar(&opts.exitOnEmpty, "exit-on-empty", false, "Exit with status 3 if all result sets are empty")
	flags.BoolVar(&opts.pretty, "pretty", false, "Print results as a table")
	flags.Usage = func() {
		fmt.Fprintln(stderr, "Usage: textql [options] [[table:]path ...]")
		fmt.Fprintln(stderr, "Long options accept one or two dashes. Use -h or --help for help.")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if opts.version {
		fmt.Fprintln(stdout, strings.TrimSpace(version))
		return 0
	}
	if len(args) == 0 {
		flags.Usage()
		return 0
	}
	if err := opts.execute(flags.Args(), stdin, stdout, stderr); err != nil {
		if !opts.quiet {
			fmt.Fprintln(stderr, "textql:", err)
		}
		return 1
	}
	if opts.exitOnEmpty && opts.emptyResult {
		return 3
	}
	return 0
}

func (opts *options) execute(paths []string, stdin *os.File, stdout, stderr io.Writer) (err error) {
	if opts.sql == "" && opts.sqlFile != "" {
		path, err := util.CleanPath(opts.sqlFile)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		opts.sql = string(data)
	}
	queries, err := sqlparser.SplitStatements(opts.sql)
	if err != nil {
		return err
	}
	if len(queries) == 0 && !opts.console && opts.saveTo == "" {
		return errors.New("specify -sql, -sqlfile, -save-to or -console")
	}
	stat, err := stdin.Stat()
	if err != nil {
		return err
	}
	piped := stat.Mode()&os.ModeCharDevice == 0
	if opts.console {
		if piped {
			return errors.New("cannot use -console with piped input; supply a file instead")
		}
		if _, err := exec.LookPath("sqlite3"); err != nil {
			return fmt.Errorf("-console requires sqlite3 on PATH: %w", err)
		}
	}
	separator, err := util.DetermineSeparator(opts.delimiter)
	if err != nil {
		return err
	}
	db, err := storage.NewSQLite3StorageWithDefaults()
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, db.Close()) }()
	loaded := false
	load := func(file *os.File, label string) error {
		input, err := inputs.NewCSVInput(&inputs.CSVInputOptions{ReadFrom: file, HasHeader: opts.header, Separator: separator})
		if err != nil {
			return fmt.Errorf("%s: %w", file.Name(), err)
		}
		if label != "" {
			input.SetName(label)
		}
		if err := db.LoadInput(input); err != nil {
			return fmt.Errorf("%s: %w", file.Name(), err)
		}
		loaded = true
		return nil
	}
	if piped {
		if err := load(stdin, "stdin"); err != nil {
			return err
		}
	}
	for _, source := range paths {
		if err := loadSource(source, load); err != nil {
			return err
		}
	}
	if len(queries) > 0 {
		if err := opts.query(db, queries, stdout); err != nil {
			return err
		}
	} else if !loaded && opts.saveTo != "" {
		return errors.New("cannot save a database without input or SQL")
	}
	if !opts.console && opts.saveTo == "" {
		return nil
	}
	path, err := util.CleanPath(opts.saveTo)
	if err != nil {
		return err
	}
	if path == "" {
		dir, err := os.MkdirTemp("", "textql-*")
		if err != nil {
			return err
		}
		defer os.RemoveAll(dir)
		path = filepath.Join(dir, "console.db")
	}
	if err := db.SaveTo(path); err != nil {
		return fmt.Errorf("save %s: %w", path, err)
	}
	if opts.console {
		args := []string{path}
		if opts.outputHeader {
			args = []string{"-header", path}
		}
		cmd := exec.Command("sqlite3", args...)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, stdout, stderr
		return cmd.Run()
	}
	return nil
}

func loadSource(source string, load func(*os.File, string) error) error {
	label, path := util.SplitSource(source)
	path, err := util.CleanPath(path)
	if err != nil {
		return err
	}
	loadFile := func(path, label string) error {
		file, err := os.Open(path)
		if err != nil {
			return err
		}
		defer file.Close()
		return load(file, label)
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return loadFile(path, label)
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			if err := loadFile(filepath.Join(path, entry.Name()), ""); err != nil {
				return err
			}
		}
	}
	return nil
}

func (opts *options) query(db *storage.SQLite3Storage, queries []string, stdout io.Writer) (err error) {
	var output interface {
		outputs.Output
		Empty() bool
	}
	if opts.outputFile == "" {
		output = &outputs.DiscardOutput{}
	} else {
		separator, delimErr := util.DetermineSeparator(opts.outputDelimiter)
		if delimErr != nil {
			return delimErr
		}
		if opts.outputFile != "stdout" {
			path, pathErr := util.CleanPath(opts.outputFile)
			if pathErr != nil {
				return pathErr
			}
			file, openErr := os.Create(path)
			if openErr != nil {
				return openErr
			}
			defer func() { err = errors.Join(err, file.Close()) }()
			stdout = file
		}
		if opts.pretty {
			output = outputs.NewPrettyCSVOutput(&outputs.PrettyCSVOutputOptions{WriteHeader: opts.outputHeader, WriteTo: stdout})
		} else {
			output = outputs.NewCSVOutput(&outputs.CSVOutputOptions{WriteHeader: opts.outputHeader, WriteTo: stdout, Separator: separator})
		}
	}
	for _, query := range queries {
		rows, err := db.ExecuteSQLString(query)
		if err != nil {
			return err
		}
		if rows == nil {
			continue
		}
		if err := output.Show(rows); err != nil {
			return err
		}
	}
	opts.emptyResult = output.Empty()
	return nil
}
