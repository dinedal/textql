# Changelog

## 2.2.0

- Read CSV and TSV files with CR-only line endings without splitting quoted fields at embedded carriage returns. LF and CRLF still work. (#74)
- Use `-H` for `-header`, `-q` for `-quiet` and `-S` for `-save-to`. `-h` still shows help. (#73)
- Use `-exit-on-empty` to return status `3` when SQL produces result sets but no data rows across all statements. Headers do not count. Without this flag, empty results still return `0`. (#116)
- Update the Docker runtime to Alpine 3.25. (#148)

## 2.1.0

TextQL now ships native archives for Linux and macOS (amd64 and arm64) and Windows (amd64), SHA-256 checksums, and a non-root Docker image for both Linux architectures. The binary is still named `textql`.

- Install with `CGO_ENABLED=1 go install github.com/dinedal/textql/v2@v2.1.0` using Go 1.26+ and a C compiler, or download a binary. No Glide or `go get` is required.
- Run SQL from a file with `-sqlfile`, assign table names with `table:path`, format tables with `-pretty`, and use `REGEXP` or the optional SQLite extension functions. These changes were previously available only from source.
- Preserve quoted identifiers and semicolons in SQL strings and comments. Ignore trailing empty statements, including a final semicolon followed by a newline.
- Read UTF-8 BOMs and quoted headers, handle numeric filenames and Windows drive paths, and support newer SQLite functions such as `concat` and `timediff`.
- Restore `-console` and `-save-to` without SQL. Report read, insert, output and backup failures with a nonzero exit status. Empty files, extra fields and mismatched headers on appended tables now fail rather than silently losing data.
- Docker users: mount files at `/data` instead of `/tmp`. Use `-i` for pipelines, not `-it`.
- Go users: the module is now `github.com/dinedal/textql/v2`, and the command moved from `./textql` to `.`. Update package imports to include `/v2` and handle errors returned by CSV reads, storage operations and result writers. Pinned pre-module-path revisions remain unchanged.

Thanks to [@fuadsn](https://github.com/dinedal/textql/pull/146) for correcting the installation instructions, [@jawn-smith](https://github.com/dinedal/textql/pull/136) for the filename test fix, and everyone who contributed since 2.0.3.

## 2.0.3

Last pre-module release, December 2015. The 2.x CLI replaced `-source` with positional paths, renamed `-outputHeader` to `-output-header`, and introduced multiple inputs, joins, SQL shorthand and configurable output files and delimiters.
