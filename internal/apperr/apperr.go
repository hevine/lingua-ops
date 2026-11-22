// Package apperr defines the typed error vocabulary of the console. Handlers
// never invent HTTP codes; they map domain errors through this package so the
// client always receives the same JSON envelope.
package apperr

import (
	"errors"
	"fmt"
	"net/http"
)

type Kind string

const (
	KindInvalid  Kind = "invalid_argument"
	KindNotFound Kind = "not_found"
	KindConflict Kind = "conflict"
	KindForbidden Kind = "forbidden"
	KindInternal Kind = "internal"
)

// Error carries a stable code plus a human readable message safe to expose.
type Error struct {
	Kind    Kind           `json:"-"`
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Meta    map[string]any `json:"meta,omitempty"`
	wrapped error
}

func (e *Error) Error() string {
	if e.wrapped != nil {
		return fmt.Sprintf("%s: %s: %v", e.Code, e.Message, e.wrapped)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func (e *Error) Unwrap() error { return e.wrapped }

// WithMeta returns a copy carrying extra context for the client.
func (e *Error) WithMeta(k string, v any) *Error {
	cp := *e
	cp.Meta = map[string]any{}
	for k2, v2 := range e.Meta {
		cp.Meta[k2] = v2
	}
	cp.Meta[k] = v
	return &cp
}

func New(kind Kind, code, message string) *Error {
	return &Error{Kind: kind, Code: code, Message: message}
}

func Invalid(code, message string) *Error { return New(KindInvalid, code, message) }
func NotFound(code, message string) *Error { return New(KindNotFound, code, message) }
func Conflict(code, message string) *Error { return New(KindConflict, code, message) }
func Forbidden(code, message string) *Error { return New(KindForbidden, code, message) }
func Internal(code, message string) *Error { return New(KindInternal, code, message) }

func Wrap(code, message string, err error) *Error {
	return &Error{Kind: KindInternal, Code: code, Message: message, wrapped: err}
}

// HTTPStatus maps a domain error to a status code. Unknown errors degrade to 500
// and must be logged with the request id before being returned.
func HTTPStatus(err error) (int, *Error) {
	var e *Error
	if errors.As(err, &e) {
		switch e.Kind {
		case KindInvalid:
			return http.StatusBadRequest, e
		case KindNotFound:
			return http.StatusNotFound, e
		case KindConflict:
			return http.StatusConflict, e
		case KindForbidden:
			return http.StatusForbidden, e
		default:
			return http.StatusInternalServerError, e
		}
	}
	return http.StatusInternalServerError, &Error{
		Kind:    KindInternal,
		Code:    "internal_error",
		Message: "服务内部错误，请查看服务端日志",
	}
}
