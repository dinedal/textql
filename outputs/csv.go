package outputs

import (
	"bufio"
	"database/sql"
	"encoding/csv"
	"errors"
	"io"
)

// CSVOutput writes delimited query results.
type CSVOutput struct {
	rowSummary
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
func (out *CSVOutput) Show(rows *sql.Rows) (err error) {
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return err
	}
	// csv.NewWriter otherwise adopts a caller's bufio buffer. Keep unfinished
	// records private and flush any completed writes before returning.
	dst := out.opts.WriteTo
	if buffered, ok := dst.(*bufio.Writer); ok {
		dst = struct{ io.Writer }{buffered}
		defer func() { err = errors.Join(err, buffered.Flush()) }()
	}
	writer := csv.NewWriter(dst)
	writer.Comma = out.opts.Separator
	if out.opts.WriteHeader && len(cols) > 0 {
		if err := writer.Write(cols); err != nil {
			return err
		}
	}
	if err := out.writeRows(rows, len(cols), writer.Write); err != nil {
		return err
	}
	writer.Flush()
	return writer.Error()
}
