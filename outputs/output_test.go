package outputs

import (
	"database/sql"
	"errors"
	"io"
	"testing"

	_ "github.com/mattn/go-sqlite3"
)

type fullDisk struct{}

func (fullDisk) Write([]byte) (int, error) { return 0, io.ErrShortWrite }

func TestOutputErrors(t *testing.T) {
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for name, output := range map[string]Output{
		"csv":    NewCSVOutput(&CSVOutputOptions{WriteTo: fullDisk{}, Separator: ','}),
		"pretty": NewPrettyCSVOutput(&PrettyCSVOutputOptions{WriteTo: fullDisk{}}),
	} {
		t.Run(name, func(t *testing.T) {
			// Return one row before overflowing so the error occurs during iteration.
			rows, err := db.Query("select 1 union all select abs(-9223372036854775808)")
			if err != nil {
				t.Fatal(err)
			}
			if err := output.Show(rows); err == nil || err.Error() != "integer overflow" {
				t.Fatalf("lost SQLite iteration error: %v", err)
			}
			rows, err = db.Query("select 42")
			if err != nil {
				t.Fatal(err)
			}
			if err := output.Show(rows); !errors.Is(err, io.ErrShortWrite) {
				t.Fatalf("lost buffered write error: %v", err)
			}
		})
	}
}
