// Package apperr holds the typed errors services return; adapters map them to status codes.
package apperr

import "errors"

var (
	ErrNotFound    = errors.New("not found")
	ErrForbidden   = errors.New("forbidden")
	ErrRateLimited = errors.New("rate limited")
	ErrConflict    = errors.New("conflict") // changed elsewhere since the caller read it
	ErrGone        = errors.New("gone")     // deleted for good; never comes back
)

type ValidationError struct {
	Field string
	Msg   string
}

func (e *ValidationError) Error() string { return e.Field + ": " + e.Msg }

func Invalid(field, msg string) error { return &ValidationError{Field: field, Msg: msg} }
