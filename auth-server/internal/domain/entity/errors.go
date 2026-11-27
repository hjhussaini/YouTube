package entity

import "errors"

var (
	ErrInvalidCredentials = errors.New("invalid_credentials")
	ErrAccountDisabled    = errors.New("account_disabled")
	ErrRateLimited        = errors.New("rate_limited")
	ErrUnauthorized       = errors.New("unauthorized")
	ErrForbidden          = errors.New("forbidden")
	ErrInvalidInput       = errors.New("invalid_input")
	ErrNotFound           = errors.New("not_found")
	ErrConflict           = errors.New("conflict")
	ErrUnavailable        = errors.New("error")
)

type AppError struct {
	Code    string
	Message string
}

func (e *AppError) Error() string { return e.Message }

func Error(code, message string) *AppError {
	return &AppError{Code: code, Message: message}
}

func Code(err error) string {
	if err == nil {
		return ""
	}
	var appErr *AppError
	if errors.As(err, &appErr) {
		return appErr.Code
	}
	switch {
	case errors.Is(err, ErrInvalidCredentials):
		return "invalid_credentials"
	case errors.Is(err, ErrAccountDisabled):
		return "account_disabled"
	case errors.Is(err, ErrRateLimited):
		return "rate_limited"
	case errors.Is(err, ErrUnauthorized):
		return "unauthorized"
	case errors.Is(err, ErrForbidden):
		return "forbidden"
	case errors.Is(err, ErrInvalidInput):
		return "invalid_input"
	case errors.Is(err, ErrNotFound):
		return "not_found"
	case errors.Is(err, ErrConflict):
		return "conflict"
	default:
		return "error"
	}
}

func Message(err error) string {
	if err == nil {
		return ""
	}
	var appErr *AppError
	if errors.As(err, &appErr) {
		return appErr.Message
	}
	switch {
	case errors.Is(err, ErrInvalidCredentials):
		return "Invalid username or password."
	case errors.Is(err, ErrAccountDisabled):
		return "This account is not available."
	case errors.Is(err, ErrRateLimited):
		return "Too many attempts. Try again later."
	case errors.Is(err, ErrUnauthorized):
		return "A valid session is required."
	case errors.Is(err, ErrForbidden):
		return "You do not have access to this operation."
	case errors.Is(err, ErrInvalidInput):
		return "One or more fields are invalid."
	case errors.Is(err, ErrNotFound):
		return "The requested account was not found."
	case errors.Is(err, ErrConflict):
		return "The requested change conflicts with the current account state."
	default:
		return "The operation could not be completed."
	}
}
