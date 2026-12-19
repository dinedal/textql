package inputs

import (
	"bufio"
	"encoding/csv"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
)

// CSVInput reads records from a delimited file or stream.
type CSVInput struct {
	reader   *csv.Reader
	firstRow []string
	header   []string
	name     string
}

// CSVInputOptions describes a CSV source and its format.
type CSVInputOptions struct {
	HasHeader bool
	Separator rune
	ReadFrom  io.Reader
}

// NewCSVInput reads the first record to determine the table schema.
func NewCSVInput(opts *CSVInputOptions) (*CSVInput, error) {
	// Strip a UTF-8 BOM before CSV parsing, including before a quoted field.
	source := bufio.NewReader(opts.ReadFrom)
	prefix, err := source.Peek(3)
	if err != nil && err != io.EOF {
		return nil, err
	}
	if string(prefix) == "\ufeff" {
		source.Discard(3)
	}
	reader := csv.NewReader(source)
	reader.FieldsPerRecord = -1
	reader.Comma = opts.Separator
	reader.LazyQuotes = true
	first, err := reader.Read()
	if err == io.EOF {
		return nil, errors.New("empty input: expected at least one record")
	}
	if err != nil {
		return nil, err
	}
	input := &CSVInput{reader: reader, name: "pipe"}
	if file, ok := opts.ReadFrom.(*os.File); ok {
		input.name = filepath.Base(file.Name())
	}
	if opts.HasHeader {
		input.header = first
	} else {
		input.firstRow = first
		input.header = make([]string, len(first))
		for i := range first {
			input.header[i] = "c" + strconv.Itoa(i)
		}
	}
	return input, nil
}

// Name returns the base filename, or "pipe" for non-file streams.
func (input *CSVInput) Name() string { return input.name }

// SetName overrides the input's table name.
func (input *CSVInput) SetName(name string) { input.name = name }

// Header returns the source header or generated names starting with c0.
func (input *CSVInput) Header() []string { return input.header }

// ReadRecord pads short records with empty fields and returns io.EOF at end of input.
func (input *CSVInput) ReadRecord() ([]string, error) {
	if input.firstRow != nil {
		row := input.firstRow
		input.firstRow = nil
		return row, nil
	}
	row, err := input.reader.Read()
	if err != nil {
		return nil, err
	}
	if missing := len(input.header) - len(row); missing > 0 {
		row = append(row, make([]string, missing)...)
	}
	return row, nil
}
