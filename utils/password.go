package utils

import (
	"crypto/subtle"
	"errors"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
)

// ErrPasswordMismatch menandai password salah tanpa membocorkan detail.
var ErrPasswordMismatch = errors.New("kredensial tidak cocok")

// MinPasswordLength & MaxPasswordLength mengikuti batas praktis bcrypt (72 byte).
const (
	MinPasswordLength = 8
	MaxPasswordLength = 72
)

// HashPassword menghasilkan hash bcrypt dengan cost tertentu.
func HashPassword(password string, cost int) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), cost)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}

// CheckPassword membandingkan password dengan hash bcrypt secara constant-time.
func CheckPassword(hash, password string) error {
	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)); err != nil {
		return ErrPasswordMismatch
	}
	return nil
}

// ValidatePassword memastikan password memenuhi batas minimal/maksimal.
func ValidatePassword(password string) error {
	if utf8.RuneCountInString(password) < MinPasswordLength {
		return errors.New("password minimal 8 karakter")
	}
	if len(password) > MaxPasswordLength {
		return errors.New("password maksimal 72 byte")
	}
	if strings.TrimSpace(password) == "" {
		return errors.New("password tidak boleh kosong")
	}
	return nil
}

// ConstantTimeEqual membandingkan dua string tanpa early-return.
func ConstantTimeEqual(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}
