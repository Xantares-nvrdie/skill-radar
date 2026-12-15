package model

import (
	"errors"
	"fmt"
)

var (
	ErrRoleNotFound        = errors.New("role not found")
	ErrSameRole            = errors.New("role_a and role_b must be distinct")
	ErrNotFound            = errors.New("resource not found")
	ErrEmailTaken          = errors.New("email already registered")
	ErrInvalidCredentials  = errors.New("invalid credentials")
	ErrUnauthorized        = errors.New("unauthorized")
	ErrTokenExpired        = errors.New("access token expired")
	ErrInvalidRefreshToken = errors.New("invalid refresh token")
	ErrTokenRotated        = errors.New("refresh token recently rotated")
	ErrRefreshTokenReused  = errors.New("refresh token reuse detected")
	ErrSessionExpired      = errors.New("session absolute lifetime expired")
	ErrTooManyAttempts     = errors.New("too many failed login attempts")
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
