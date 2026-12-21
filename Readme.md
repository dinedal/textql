# TextQL

[![CI](https://github.com/dinedal/textql/actions/workflows/ci.yml/badge.svg?branch=master)](https://github.com/dinedal/textql/actions/workflows/ci.yml)

Run SQL on CSV, TSV and other delimited files. TextQL loads the data into an in-memory SQLite database and writes query results to standard output.

```sh
printf 'item,qty\napples,6\npears,7\n' | textql -header -sql 'select sum(qty) from stdin'
```

Result: `13`.

## Install

**With [Homebrew](https://formulae.brew.sh/formula/textql) on macOS or Linux:**

```sh
brew install textql
```

**Linux, macOS and Windows:** download the archive for your OS and architecture from [GitHub Releases](https://github.com/dinedal/textql/releases/latest). Compare its SHA-256 against `checksums.txt`, extract it and put `textql` (`textql.exe` on Windows) on your `PATH`. Run `textql -version` to check the installation. [Debian](https://packages.debian.org/stable/textql) also packages TextQL, but may ship an older version.

**With Go:** install Go 1.26 or later and a C compiler (Clang or GCC). The SQLite driver uses cgo. On macOS, the Xcode Command Line Tools include Clang.

```sh
CGO_ENABLED=1 go install github.com/dinedal/textql/v2@latest
```

To build a checkout instead, run `CGO_ENABLED=1 go install .` at the repository root. Add the directory printed by `go env GOBIN` to your `PATH`, or `$(go env GOPATH)/bin` if `GOBIN` is unset. Only `-console` requires a separate `sqlite3` executable.

## Usage

```text
textql [options] [[table:]path ...]
```

Put flags **before** paths. Long flags accept one or two dashes: `-header` and `--header` are equivalent. Use `-H` for headers and `-h` for help.

Each file becomes a table named after the file without its final extension. A directory loads its files in filename order, without recursing. Piped or redirected input becomes the `stdin` table and loads first. Use `table:path` to assign a name; repeat the same name to append files with matching columns in the same order.

Records can end with LF, CRLF or CR. A bare CR inside a quoted field remains part of the value.

Without `-header`, columns are named `c0`, `c1`, and so on. With `-header`, the first record names the columns. Double-quote identifiers such as `"First Name"` and single-quote SQL strings. SQLite's `NUMERIC` affinity converts numeric-looking values, including IDs with leading zeros. Empty and whitespace-only fields become `NULL`. Short rows are padded; extra fields and empty files produce errors.

### Query a file

```sh
printf 'item,qty\napples,6\npears,7\n' > orders.csv
textql -header -output-header -sql 'select item, qty from orders where qty > 6' orders.csv
```

For a simple query, omit `SELECT` and the `FROM` clause. TextQL uses the first table:

```sh
textql -header -sql 'sum(qty)' orders.csv
```

### Join files and save the result

```sh
printf 'item,price\napples,2\npears,3\n' > prices.csv
textql -header -sql 'select sum(qty * price) as total from orders join costs using(item)' \
  -output-header -output-file totals.csv orders.csv costs:prices.csv
```

`totals.csv` contains the heading `total` and the value `33`.

### Read TSV or a SQL script

```sh
printf 'city\tcount\nOslo\t3\n' | textql -dlm tab -header -sql 'city, count'
printf 'update orders set qty = qty + 1;\nselect sum(qty) from orders;\n' > report.sql
textql -header -sqlfile report.sql orders.csv
```

Statements run in order against the same database. `-sql` takes precedence over `-sqlfile`. Use trusted SQL: SQLite statements can access files. Updates do not rewrite the input CSV.

### Save or inspect the database

```sh
textql -header -save-to orders.db orders.csv
textql -header -console orders.csv
```

`-save-to` writes a snapshot, **replacing the destination database**, not appending to it. `-console` opens the `sqlite3` shell after any queries. It needs a file rather than piped input. Without `-save-to`, the console database is temporary.

## Options

| Flag | Effect |
| --- | --- |
| `-sql SQL`, `-sqlfile PATH` | Run inline SQL or a script containing semicolon-separated statements. |
| `-header` (`-H`), `-output-header` | Read column names from input or write them to output. |
| `-dlm CHAR`, `-output-dlm CHAR` | Set the input or output delimiter. Default: comma. Use `tab` or a hexadecimal UTF-8 value such as `0x7c` for a vertical bar. |
| `-output-file PATH` | Write to a file instead of stdout. `-output-file=''` executes statements without printing results. |
| `-pretty` | Display each result set as a table instead of CSV. |
| `-save-to PATH` (`-S PATH`), `-console` | Save the database or open the SQLite shell. Neither requires `-sql`. |
| `-quiet` (`-q`) | Suppress runtime diagnostics. Failures still return a nonzero exit status. |
| `-exit-on-empty` | Exit with status `3` if SQL produces result sets but no data rows. |
| `-version`, `-help` (`-h`) | Print the version or help and exit. |

For scripts, `--exit-on-empty` checks rows across all statements, even with `-output-file=''`. Headers don't count. A row containing `NULL` or a count of zero still counts. Statements without result sets and save-only commands keep their normal status. TextQL finishes any requested save before returning `3`. Runtime errors return `1` and invalid flags return `2`.

TextQL uses [SQLite SQL](https://sqlite.org/lang.html) and provides `REGEXP` using Go's regular expressions. For additional functions such as `stdev` and `median`, install [go-sqlite3-extension-functions](https://github.com/dinedal/go-sqlite3-extension-functions) in a trusted system library search path. The optional extension is not bundled.

## Docker

Use `-i` without a TTY for a pipe. The image includes the SQLite shell and runs as a non-root user in `/data`.

```sh
printf '6\n7\n' | docker run --rm -i ghcr.io/dinedal/textql:2.1.0 -sql 'sum(c0)'
docker run --rm --user "$(id -u):$(id -g)" -v "$PWD:/data" ghcr.io/dinedal/textql:2.1.0 \
  -header -sql 'sum(qty)' orders.csv
```

For an interactive console add `-it` to `docker run`. To build the image locally, run `docker build -t textql .` and substitute `textql` for the image name.

## Project

[Changes and migration](CHANGELOG.md) · [Contributing](CONTRIBUTING.md) · [Code of conduct](CODE_OF_CONDUCT.md) · [Security](SECURITY.md)

[MIT license](LICENSE). See [third-party notices](THIRD_PARTY_NOTICES) for dependencies and the bundled parser.
