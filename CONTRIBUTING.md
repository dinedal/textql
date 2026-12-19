# Contributing to TextQL

TextQL is a command-line tool. Keep changes focused and preserve existing flags, pipeline behavior and SQLite query results. For new features or compatibility changes, open an issue before implementing them. Read the [code of conduct](CODE_OF_CONDUCT.md) and report security concerns [privately](SECURITY.md).

## Build and test

Use a supported Go release (minimum 1.26), cgo and a C compiler. Install `sqlite3` to exercise the optional interactive console integration. The other tests use the SQLite driver directly.

```sh
make fmt-check vet test build
printf '6\n7\n' | build/textql -sql 'sum(c0)'
```

The example should print `13`. Format changed Go files with `gofmt`. Include a small regression case for a bug and check both output and exit status for CLI changes. Use synthetic input, not customer data. For flag changes update the README and `man/textql.1.ronn`; run `make man` with [ronn-ng](https://github.com/apjanke/ronn-ng) 0.9.1 and include the generated files.

For container changes, run `docker build -t textql .` and `make docker-test`. CI tests Linux, macOS and Windows. Release archives target Linux and macOS on amd64 and arm64.

## Releases

Update `VERSION` and add a matching `## X.Y.Z` section to [the changelog](CHANGELOG.md). `make release` creates a local archive and checksums in `build/`; it does not publish. Verify the branch CI artifacts before pushing the matching `vX.Y.Z` tag. Tag CI publishes the tested archives and checksums on GitHub and the Linux images on GHCR. Check anonymous downloads, `go install` at that version, and both image architectures after publishing. Never move a published tag.
