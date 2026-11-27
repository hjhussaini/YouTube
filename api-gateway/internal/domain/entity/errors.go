package entity

import "errors"

var (
	ErrInvalidRequest      = errors.New("invalid request")
	ErrAuthRequired        = errors.New("authentication required")
	ErrAuthUnavailable     = errors.New("auth-server unavailable")
	ErrWorkflowUnavailable = errors.New("orchestrator unavailable")
	ErrDownstream          = errors.New("downstream error")
)
