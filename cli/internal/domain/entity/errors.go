package entity

import "errors"

var (
	ErrAuthRequired = errors.New("authentication required")
	ErrCancelled    = errors.New("cancelled")
	ErrConfig       = errors.New("invalid configuration")
	ErrInterrupted  = errors.New("interrupted")
	ErrNetwork      = errors.New("network failure")
	ErrProtocol     = errors.New("protocol error")
	ErrQuit         = errors.New("quit")
)
