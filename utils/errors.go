package utils

import (
	"errors"
	"fmt"
	"net/http"
)

// Kode error yang stabil untuk dikonsumsi frontend.
const (
	CodeValidation      = "VALIDATION_ERROR"
	CodeInvalidJSON     = "INVALID_JSON"
	CodeUnauthorized    = "UNAUTHORIZED"
	CodeTokenExpired    = "TOKEN_EXPIRED"
	CodeForbidden       = "FORBIDDEN"
	CodeConsentRequired = "CONSENT_REQUIRED"
	CodeNotFound        = "NOT_FOUND"
	CodeConflict        = "CONFLICT"
	CodeRateLimited     = "RATE_LIMITED"
	CodeInternal        = "INTERNAL_ERROR"
)

// AppError adalah error aplikasi dengan status HTTP, kode stabil, pesan aman,
// dan detail opsional (mis. field yang gagal validasi).
type AppError struct {
	Status  int
	Code    string
	Message string
	Details any
	cause   error
}

func (e *AppError) Error() string {
	if e.cause != nil {
		return fmt.Sprintf("%s: %s: %v", e.Code, e.Message, e.cause)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func (e *AppError) Unwrap() error { return e.cause }

// New membuat AppError baru.
func New(status int, code, message string) *AppError {
	return &AppError{Status: status, Code: code, Message: message}
}

// Wrap melampirkan error internal sebagai cause (tidak dikirim ke klien).
func (e *AppError) Wrap(cause error) *AppError {
	e.cause = cause
	return e
}

// WithDetails melampirkan detail yang aman ditampilkan ke klien.
func (e *AppError) WithDetails(details any) *AppError {
	e.Details = details
	return e
}

func BadRequest(code, message string) *AppError {
	return New(http.StatusBadRequest, code, message)
}

func Unauthorized(message string) *AppError {
	return New(http.StatusUnauthorized, CodeUnauthorized, message)
}

func TokenExpired(message string) *AppError {
	return New(http.StatusUnauthorized, CodeTokenExpired, message)
}

func Forbidden(message string) *AppError {
	return New(http.StatusForbidden, CodeForbidden, message)
}

func ConsentRequired(signal string) *AppError {
	return New(http.StatusForbidden, CodeConsentRequired,
		"Persetujuan (consent) untuk sinyal ini belum diberikan").
		WithDetails(map[string]string{"signal": signal})
}

func NotFound(message string) *AppError {
	return New(http.StatusNotFound, CodeNotFound, message)
}

func Conflict(code, message string) *AppError {
	return New(http.StatusConflict, code, message)
}

func RateLimited(message string) *AppError {
	return New(http.StatusTooManyRequests, CodeRateLimited, message)
}

// Internal membungkus error tak terduga. Pesan internal TIDAK pernah
// dikirim ke klien; hanya dicatat di log.
func Internal(cause error) *AppError {
	return New(http.StatusInternalServerError, CodeInternal,
		"Terjadi kesalahan pada server").Wrap(cause)
}

// AsAppError mengubah error apa pun menjadi *AppError.
func AsAppError(err error) *AppError {
	var appErr *AppError
	if errors.As(err, &appErr) {
		return appErr
	}
	return Internal(err)
}
