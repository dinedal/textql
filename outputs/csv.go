package outputs

import (
	"database/sql"
	"encoding/csv"
	"io"
)

// CSVOutput writes delimited query results.
type CSVOutput struct {
	opts CSVOutputOptions
}

// CSVOutputOptions configures CSV output.
type CSVOutputOptions struct {
	WriteHeader bool
	Separator   rune
	WriteTo     io.Writer
}

func NewCSVOutput(opts *CSVOutputOptions) *CSVOutput {
	return &CSVOutput{opts: *opts}
}

// Show writes one result set, including any errors buffered by encoding/csv.
func (out *CSVOutput) Show(rows *sql.Rows) error {
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return err
	}
	// Give each result its own buffer so a failed query cannot leak into the next.
	writer := csv.NewWriter(out.opts.WriteTo)
	writer.Comma = out.opts.Separator
	if out.opts.WriteHeader && len(cols) > 0 {
		if err := writer.Write(cols); err != nil {
			return err
		}
	}
	if err := writeRows(rows, len(cols), writer.Write); err != nil {
		return err
	}
	writer.Flush()
	return writer.Error()
}
