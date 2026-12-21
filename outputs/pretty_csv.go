package outputs

import (
	"bufio"
	"database/sql"
	"io"

	"github.com/olekukonko/tablewriter"
)

// PrettyCSVOutput renders each result set as a separate table.
type PrettyCSVOutput struct {
	rowSummary
	writer      *bufio.Writer
	writeHeader bool
}

// PrettyCSVOutputOptions configures table output.
type PrettyCSVOutputOptions struct {
	WriteHeader bool
	WriteTo     io.Writer
}

func NewPrettyCSVOutput(opts *PrettyCSVOutputOptions) *PrettyCSVOutput {
	// tablewriter does not return write errors. Flush exposes the first failure.
	return &PrettyCSVOutput{writer: bufio.NewWriter(opts.WriteTo), writeHeader: opts.WriteHeader}
}

func (out *PrettyCSVOutput) Show(rows *sql.Rows) error {
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return err
	}
	table := tablewriter.NewWriter(out.writer)
	if out.writeHeader && len(cols) > 0 {
		table.SetAutoFormatHeaders(false)
		table.SetHeader(cols)
	}
	if err := out.writeRows(rows, len(cols), func(record []string) error {
		table.Append(record)
		return nil
	}); err != nil {
		return err
	}
	if len(cols) > 0 {
		table.Render()
	}
	return out.writer.Flush()
}
