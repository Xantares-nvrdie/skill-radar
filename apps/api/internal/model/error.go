package model

import (
	"errors"
	"fmt"
)

var (
	ErrRoleNotFound = errors.New("role not found")
	ErrSameRole     = errors.New("role_a and role_b must be distinct")
)

type FieldError struct {
	Field   string
	Message string
}

type ValidationError struct {
	Message string
	Details []FieldError
}

func (e *ValidationError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	if len(e.Details) > 0 {
		return fmt.Sprintf("validation failed on %s: %s", e.Details[0].Field, e.Details[0].Message)
	}
	return "validation failed"
}

func NewValidationError(details ...FieldError) *ValidationError {
	return &ValidationError{
		Message: "Request validation failed",
		Details: details,
	}
}
