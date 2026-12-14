package utils

import (
	"strings"
	"testing"
)

func TestHashAndCheckPassword(t *testing.T) {
	hash, err := HashPassword("rahasia12345", 10)
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if hash == "rahasia12345" {
		t.Fatal("password tersimpan dalam bentuk plaintext")
	}
	if err := CheckPassword(hash, "rahasia12345"); err != nil {
		t.Fatalf("password benar ditolak: %v", err)
	}
	if err := CheckPassword(hash, "salah"); err != ErrPasswordMismatch {
		t.Fatalf("password salah harus ErrPasswordMismatch, dapat %v", err)
	}
}

func TestValidatePassword(t *testing.T) {
	cases := []struct {
		name     string
		password string
		wantErr  bool
	}{
		{"valid", "rahasia12345", false},
		{"terlalu pendek", "pendek", true},
		{"kosong", "", true},
		{"terlalu panjang", strings.Repeat("a", 73), true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidatePassword(tc.password)
			if (err != nil) != tc.wantErr {
				t.Fatalf("ValidatePassword(%q) err=%v, wantErr=%v", tc.password, err, tc.wantErr)
			}
		})
	}
}

func TestConstantTimeEqual(t *testing.T) {
	if !ConstantTimeEqual("abc", "abc") {
		t.Fatal("string sama harus true")
	}
	if ConstantTimeEqual("abc", "abd") {
		t.Fatal("string beda harus false")
	}
}
