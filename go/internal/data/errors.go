package data

import "errors"

// ErrNoDatabase is returned when no database pool has been configured.
var ErrNoDatabase = errors.New("no database connection pool")
