package lookup

import "errors"

// ErrUnknownService is returned for a service key without an implementation.
var ErrUnknownService = errors.New("unknown lookup service")

// ErrService is returned when a service answers with an error status.
var ErrService = errors.New("lookup service error")
