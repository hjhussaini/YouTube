package entity

import "errors"

var (
	// ErrNotFound indicates that a scoped record does not exist.
	ErrNotFound = errors.New("not found")
	// ErrInvalidRequest indicates invalid workflow input.
	ErrInvalidRequest = errors.New("invalid request")
	// ErrUnavailable indicates that a required downstream service is unavailable.
	ErrUnavailable = errors.New("unavailable")
	// ErrConflict indicates an unresolved continuity conflict.
	ErrConflict = errors.New("continuity conflict")
)
