export CGO_ENABLED := 1
VERSION := $(shell cat VERSION)
PLATFORM = $(shell go env GOOS)_$(shell go env GOARCH)
ARCHIVE = textql_$(VERSION)_$(PLATFORM).tar.gz
IMAGE ?= textql

.PHONY: all textql build fast test vet fmt-check install clean man archive checksums release docker-test

all: textql

textql: test build

fast: build

build:
	go build -trimpath -o build/textql .

test:
	go test ./...

vet:
	go vet ./...

fmt-check:
	@files=$$(gofmt -l *.go inputs outputs storage util test_util sqlparser/sql_mod*.go sqlparser/statements*.go) || exit 1; \
	if test -n "$$files"; then echo "Run gofmt on:"; echo "$$files"; exit 1; fi

install: test
	go install .

clean:
	rm -rf build

man:
	ronn -W --roff --html man/textql.1.ronn

archive: textql
	test "$$(build/textql -version)" = "$(VERSION)"
	COPYFILE_DISABLE=1 tar -czf build/$(ARCHIVE) LICENSE THIRD_PARTY_NOTICES man/textql.1 -C build textql

checksums: archive
	cd build && shasum -a 256 textql_$(VERSION)_*.tar.gz > checksums.txt

release: checksums

docker-test:
	sh scripts/test-image.sh "$(IMAGE)"
