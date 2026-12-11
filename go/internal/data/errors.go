package data

import "errors"

// ErrNoDatabase is returned when no database pool has been configured.
var ErrNoDatabase = errors.New("no database connection pool")

// ErrUnknownColumn is returned when a value is assigned to a column that
// the table does not have.
var ErrUnknownColumn = errors.New("unknown column")

// ErrInvalidValue is returned when a value cannot be stored in a column.
var ErrInvalidValue = errors.New("invalid column value")
