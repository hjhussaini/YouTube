// Package entity contains continuity-agent domain errors.
package entity

import "errors"

var ErrInvalidRequest = errors.New("invalid request")
var ErrNotFound = errors.New("not found")
var ErrUnavailable = errors.New("unavailable")
var ErrNeedsInput = errors.New("needs input")
