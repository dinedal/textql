package outputs

import "database/sql"

// Output implementors should accept sql.Rows and transform them
// however they need to in order to represent them in their specific format.
type Output interface {
	// Show consumes and closes rows, reporting query and output errors.
	Show(*sql.Rows) error
}

// writeRows reuses the scan buffers for one result set. A NULL is an empty field.
func writeRows(rows *sql.Rows, width int, write func([]string) error) error {
	raw := make([]sql.RawBytes, width)
	record := make([]string, width)
	dest := make([]any, width)
	for i := range raw {
		dest[i] = &raw[i]
	}
	for rows.Next() {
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
