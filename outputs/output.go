package outputs

import "database/sql"

// Output implementors should accept sql.Rows and transform them
// however they need to in order to represent them in their specific format.
type Output interface {
	// Show consumes and closes rows, reporting query and output errors.
	Show(*sql.Rows) error
}

// Track actual result rows across statements, not headers or formatted bytes.
type rowSummary struct {
	hasColumns bool
	hasRows    bool
}

// Empty reports whether there were result sets but none contained data rows.
func (s *rowSummary) Empty() bool { return s.hasColumns && !s.hasRows }

// DiscardOutput consumes results without formatting or writing them.
type DiscardOutput struct{ rowSummary }

func (out *DiscardOutput) Show(rows *sql.Rows) error {
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return err
	}
	return out.writeRows(rows, len(cols), nil)
}

// writeRows reuses the scan buffers for one result set. A NULL is an empty field.
func (s *rowSummary) writeRows(rows *sql.Rows, width int, write func([]string) error) error {
	s.hasColumns = s.hasColumns || width > 0
	if write == nil {
		// Even discarded results can fail after the first row.
		for rows.Next() {
			s.hasRows = true
		}
		return rows.Err()
	}
	raw := make([]sql.RawBytes, width)
	record := make([]string, width)
	dest := make([]any, width)
	for i := range raw {
		dest[i] = &raw[i]
	}
	for rows.Next() {
		s.hasRows = true
		if err := rows.Scan(dest...); err != nil {
			return err
		}
		for i, value := range raw {
			record[i] = string(value)
		}
		if err := write(record); err != nil {
			return err
		}
	}
	return rows.Err()
}
