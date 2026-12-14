package utils

import (
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gofiber/fiber/v2"
)

// FieldErrors memetakan nama field ke pesan kesalahan yang aman ditampilkan.
type FieldErrors map[string]string

func (f FieldErrors) Error() string {
	if len(f) == 0 {
		return ""
	}
	parts := make([]string, 0, len(f))
	for k, v := range f {
		parts = append(parts, k+": "+v)
	}
	return strings.Join(parts, "; ")
}

// Validator mengumpulkan error per field agar klien bisa menandai input
// yang salah sekaligus, bukan satu per satu.
type Validator struct {
	Errs FieldErrors
}

// NewValidator membuat Validator kosong.
func NewValidator() *Validator {
	return &Validator{Errs: FieldErrors{}}
}

func (v *Validator) add(field, message string) {
	if _, exists := v.Errs[field]; !exists {
		v.Errs[field] = message
	}
}

// Required memastikan nilai tidak kosong setelah di-trim.
func (v *Validator) Required(field, value string) {
	if strings.TrimSpace(value) == "" {
		v.add(field, "wajib diisi")
	}
}

// Email memvalidasi format alamat email.
func (v *Validator) Email(field, value string) {
	value = strings.TrimSpace(value)
	if value == "" {
		v.add(field, "wajib diisi")
		return
	}
	if len(value) > 254 {
		v.add(field, "terlalu panjang")
		return
	}
	addr, err := mail.ParseAddress(value)
	if err != nil || addr.Address != value {
		v.add(field, "format email tidak valid")
	}
}

// LenRange memvalidasi panjang karakter (bukan byte).
func (v *Validator) LenRange(field, value string, min, max int) {
	n := utf8.RuneCountInString(strings.TrimSpace(value))
	if n < min {
		v.add(field, "minimal "+itoa(min)+" karakter")
		return
	}
	if n > max {
		v.add(field, "maksimal "+itoa(max)+" karakter")
	}
}

// OneOf memastikan nilai termasuk daftar yang diizinkan (case-sensitive).
func (v *Validator) OneOf(field, value string, allowed ...string) {
	for _, a := range allowed {
		if value == a {
			return
		}
	}
	v.add(field, "nilai tidak dikenali")
}

// Timezone memastikan nama zona waktu IANA valid.
func (v *Validator) Timezone(field, value string) {
	if strings.TrimSpace(value) == "" {
		return
	}
	if _, err := time.LoadLocation(value); err != nil {
		v.add(field, "zona waktu tidak valid")
	}
}

// Err mengembalikan *AppError bila ada error, atau nil bila valid.
func (v *Validator) Err() error {
	if len(v.Errs) == 0 {
		return nil
	}
	return New(fiber.StatusBadRequest, CodeValidation, "Data yang dikirim tidak valid").
		WithDetails(v.Errs)
}

// Add menambahkan error manual.
func (v *Validator) Add(field, message string) {
	v.add(field, message)
}

// ParsePagination membaca query page/per_page dengan batas aman.
func ParsePagination(c *fiber.Ctx, defaultPerPage, maxPerPage int) (page int, perPage int) {
	page = c.QueryInt("page", 1)
	perPage = c.QueryInt("per_page", defaultPerPage)
	if page < 1 {
		page = 1
	}
	if perPage < 1 {
		perPage = defaultPerPage
	}
	if perPage > maxPerPage {
		perPage = maxPerPage
	}
	return page, perPage
}

// BuildMeta menghitung metadata pagination.
func BuildMeta(page, perPage int, total int64) *Meta {
	totalPages := int((total + int64(perPage) - 1) / int64(perPage))
	return &Meta{Page: page, PerPage: perPage, Total: total, TotalPages: totalPages}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
