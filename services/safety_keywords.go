package services

import (
	"strings"
	"unicode"
)

// CrisisRule adalah satu aturan kata kunci krisis. Rule hanya menyimpan nama
// aturan, bukan teks pengguna.
type CrisisRule struct {
	Name     string
	Patterns []string
}

// crisisRules adalah daftar awal yang dikelola tim. Pencocokan ini sengaja
// konservatif dan TIDAK menangkap semua kasus; disclaimer dan tombol bantuan
// tetap wajib tampil. Phase 9 akan memperluas pemicu rule-based lainnya.
var crisisRules = []CrisisRule{
	{
		Name: "bunuh_diri",
		Patterns: []string{
			"bunuh diri", "bunuhdir", "suicide", "mengakhiri hidup", "akhiri hidup",
			"ingin mati", "pengen mati", "pingin mati", "mau mati",
			"tidak ingin hidup", "gak ingin hidup", "ga ingin hidup", "enggak ingin hidup",
			"lebih baik mati", "pengen hilang", "ingin hilang",
		},
	},
	{
		Name: "menyakiti_diri",
		Patterns: []string{
			"menyakiti diri", "melukai diri", "mencederai diri", "self harm", "self-harm",
			"gantung diri", "loncat dari gedung", "lompat dari gedung",
		},
	},
	{
		Name: "overdosis",
		Patterns: []string{
			"overdosis", "overdose", "minum obat berlebihan", "minum banyak obat",
		},
	},
	{
		Name: "keputusasaan",
		Patterns: []string{
			"tidak ada gunanya hidup", "capek hidup", "lelah hidup", "bosan hidup",
			"tidak ada harapan", "putus asa",
		},
	},
}

// DetectCrisisKeywords mengembalikan nama aturan pertama yang cocok.
// Pencocokan memakai teks yang dinormalisasi (huruf kecil, tanda baca menjadi
// spasi) agar variasi kapitalisasi/spasi tetap tertangkap. Teks asli tidak
// pernah disimpan di hasil.
func DetectCrisisKeywords(text string) (string, bool) {
	normalized := normalizeCrisisText(text)
	if normalized == "" {
		return "", false
	}
	for _, rule := range crisisRules {
		for _, pattern := range rule.Patterns {
			if strings.Contains(normalized, pattern) {
				return rule.Name, true
			}
		}
	}
	return "", false
}

func normalizeCrisisText(text string) string {
	var b strings.Builder
	b.Grow(len(text))
	lastSpace := true
	for _, r := range strings.ToLower(text) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			lastSpace = false
			continue
		}
		if !lastSpace {
			b.WriteByte(' ')
			lastSpace = true
		}
	}
	return strings.TrimSpace(b.String())
}
