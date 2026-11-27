// Package entity contains character-agent domain errors.
package entity

import "errors"

// ErrInvalidRequest marks a task that cannot be processed as supplied.
var ErrInvalidRequest = errors.New("invalid request")

// ErrNotFound marks a missing owned record.
var ErrNotFound = errors.New("not found")

// ErrUnavailable marks a failed downstream dependency.
var ErrUnavailable = errors.New("unavailable")

// ErrNeedsInput marks a task that requires orchestrator or human input.
var ErrNeedsInput = errors.New("needs input")
