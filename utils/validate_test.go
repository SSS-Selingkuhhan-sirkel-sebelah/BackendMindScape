package utils

import (
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
)

func TestValidatorEmail(t *testing.T) {
	v := NewValidator()
	v.Email("email", "bukan-email")
	if v.Err() == nil {
		t.Fatal("email invalid harus menghasilkan error")
	}

	v = NewValidator()
	v.Email("email", "rani@example.com")
	if err := v.Err(); err != nil {
		t.Fatalf("email valid ditolak: %v", err)
	}
}

func TestValidatorCollectsAllFields(t *testing.T) {
	v := NewValidator()
	v.Required("display_name", " ")
	v.OneOf("timezone", "Mars/Olympus", "Asia/Jakarta", "UTC")

	err := v.Err()
	appErr, ok := err.(*AppError)
	if !ok {
		t.Fatalf("harus *AppError, dapat %T", err)
	}
	if appErr.Code != CodeValidation || appErr.Status != 400 {
		t.Fatalf("code/status salah: %+v", appErr)
	}
	details, ok := appErr.Details.(FieldErrors)
	if !ok {
		t.Fatalf("details harus FieldErrors, dapat %T", appErr.Details)
	}
	if _, ok := details["display_name"]; !ok {
		t.Error("error display_name tidak terkumpul")
	}
	if _, ok := details["timezone"]; !ok {
		t.Error("error timezone tidak terkumpul")
	}
}

func TestValidatorLenRangeAndTimezone(t *testing.T) {
	v := NewValidator()
	v.LenRange("display_name", "Rani", 1, 100)
	v.Timezone("timezone", "Asia/Jakarta")
	if err := v.Err(); err != nil {
		t.Fatalf("input valid ditolak: %v", err)
	}

	v = NewValidator()
	v.Timezone("timezone", "Bukan/Zona")
	if v.Err() == nil {
		t.Fatal("timezone invalid harus error")
	}
}

func TestParsePaginationBounds(t *testing.T) {
	app := fiber.New()
	app.Get("/", func(c *fiber.Ctx) error {
		page, perPage := ParsePagination(c, 20, 100)
		return OK(c, fiber.Map{"page": page, "per_page": perPage})
	})

	req := httptest.NewRequest("GET", "/?page=0&per_page=500", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	defer resp.Body.Close()

	var body Envelope
	if err := decodeJSON(resp.Body, &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	data := body.Data.(map[string]any)
	if data["page"] != float64(1) {
		t.Errorf("page harus 1, dapat %v", data["page"])
	}
	if data["per_page"] != float64(100) {
		t.Errorf("per_page harus dibatasi 100, dapat %v", data["per_page"])
	}
}

func TestBuildMeta(t *testing.T) {
	meta := BuildMeta(2, 10, 25)
	if meta.TotalPages != 3 {
		t.Fatalf("TotalPages = %d, want 3", meta.TotalPages)
	}
	if meta.Page != 2 || meta.PerPage != 10 || meta.Total != 25 {
		t.Fatalf("meta tidak sesuai: %+v", meta)
	}
}
