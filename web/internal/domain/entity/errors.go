package entity

import "errors"

var (
	ErrUnauthorized = errors.New("unauthorized")
	ErrUnavailable  = errors.New("gateway unavailable")
	ErrInvalid      = errors.New("invalid request")
)
