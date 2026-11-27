package entity

import "errors"

var (
	ErrUnauthorized  = errors.New("unauthorized")
	ErrDenied        = errors.New("denied")
	ErrForbidden     = errors.New("forbidden")
	ErrInvalidScope  = errors.New("invalid_scope")
	ErrInvalidInput  = errors.New("invalid_input")
	ErrNotFound      = errors.New("not_found")
	ErrUnavailable   = errors.New("error")
	ErrInternal      = errors.New("error")
	ErrInvalidStatus = errors.New("invalid_input")
)

type ToolError struct {
	Code    string
	Message string
}

func (e *ToolError) Error() string { return e.Message }

func Error(code, message string) *ToolError {
	return &ToolError{Code: code, Message: message}
}

func FromError(err error) *ToolError {
	if err == nil {
		return nil
	}
	var toolErr *ToolError
	if errors.As(err, &toolErr) {
		return toolErr
	}
	switch {
	case errors.Is(err, ErrUnauthorized):
		return Error("unauthorized", "The calling agent is not authorized.")
	case errors.Is(err, ErrDenied):
		return Error("denied", "The calling agent does not have access to this tool.")
	case errors.Is(err, ErrForbidden):
		return Error("forbidden", "The requested data is outside the caller's ownership scope.")
	case errors.Is(err, ErrInvalidScope):
		return Error("invalid_scope", "A required scope field is missing or invalid.")
	case errors.Is(err, ErrInvalidInput) || errors.Is(err, ErrInvalidStatus):
		return Error("invalid_input", "One or more tool arguments are invalid.")
	case errors.Is(err, ErrNotFound):
		return Error("not_found", "No matching record exists within the caller's scope.")
	default:
		return Error("error", "The tool call could not be completed.")
	}
}

func Outcome(err error) (string, string) {
	toolErr := FromError(err)
	if toolErr == nil {
		return "ok", ""
	}
	switch toolErr.Code {
	case "denied":
		return "denied", toolErr.Message
	case "forbidden":
		return "denied", toolErr.Message
	case "invalid_scope", "invalid_input":
		return "invalid_scope", toolErr.Message
	case "not_found":
		return "not_found", toolErr.Message
	default:
		return "error", toolErr.Message
	}
}
