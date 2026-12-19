package outputs

import (
	"database/sql"
	"encoding/csv"
	"io"
)

// CSVOutput writes delimited query results.
type CSVOutput struct {
	writer      *csv.Writer
	writeHeader bool
}

// CSVOutputOptions configures CSV output.
type CSVOutputOptions struct {
	WriteHeader bool
	Separator   rune
	WriteTo     io.Writer
}

func NewCSVOutput(opts *CSVOutputOptions) *CSVOutput {
	writer := csv.NewWriter(opts.WriteTo)
	writer.Comma = opts.Separator
	return &CSVOutput{writer: writer, writeHeader: opts.WriteHeader}
}

// Show writes one result set, including any errors buffered by encoding/csv.
func (out *CSVOutput) Show(rows *sql.Rows) error {
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return err
	}
	if out.writeHeader && len(cols) > 0 {
		if err := out.writer.Write(cols); err != nil {
			return err
		}
	}
	if err := writeRows(rows, len(cols), out.writer.Write); err != nil {
		return err
	}
	out.writer.Flush()
	return out.writer.Error()
}
