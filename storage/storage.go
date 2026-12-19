package storage

import (
	"database/sql"

	"github.com/dinedal/textql/v2/inputs"
)

// Storage loads tabular data into a database and executes TextQL queries.
type Storage interface {
	// LoadInput should make all the data in the input accessible to queries.
	LoadInput(inputs.Input) error
	// SaveTo should write the entire database of the SQL backend to the path given as a string.
	// Failure in any way should return an error, and nil if the operation was successful.
	SaveTo(string) error
	// ExecuteSQLString should first convert from TextQL shorthand SQL to normal SQL,
	// apply the query or transformation given to the SQL backend and return either nil
	// or the sql.Rows that were returned from the query.
	ExecuteSQLString(string) (*sql.Rows, error)
	// Close should cleanly close the database backend, cleaning up data on disk if required.
	Close() error
	// Exec executes statements that do not return rows.
	Exec(string) (sql.Result, error)
}
