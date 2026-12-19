#!/bin/sh
set -eu
image=$1
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
mkdir "$work/data"
chmod 777 "$work/data"
printf 'name\nAda\n' > "$work/data/people.csv"
chmod 644 "$work/data/people.csv"

test "$(docker run --rm "$image" -version)" = "$(cat VERSION)"
test "$(docker run --rm --entrypoint id "$image" -u)" != 0
docker run --rm --entrypoint sqlite3 "$image" -version
result=$(docker run --rm -i "$image" -header -sql 'select name' < "$work/data/people.csv")
test "$result" = Ada
docker run --rm --user 12345:12345 -v "$work/data:/data" "$image" \
    -header -sql 'select name from people' -output-file result.csv -save-to data.db people.csv
test "$(cat "$work/data/result.csv")" = Ada
result=$(docker run --rm --user 12345:12345 -v "$work/data:/data" --entrypoint sqlite3 "$image" data.db 'select name from people')
test "$result" = Ada
