package services

// SafetyDisclaimer menegaskan bahwa safety net bersifat rule-based dan bukan
// alat diagnosis. Disclaimer ini ikut di setiap response safety.
const SafetyDisclaimer = "Safety net bersifat rule-based dan bukan alat diagnosis. Pencocokan kata kunci tidak menangkap semua kasus; tombol bantuan selalu tersedia dan tidak menggantikan layanan darurat atau profesional."

// HelpResource adalah satu kanal bantuan pada layar safety. Share dengan AI
// Coach agar nomor dan pesan bantuan selalu konsisten.
type HelpResource struct {
	Name    string
	Contact string
	Note    string
}

// DefaultHelpResources mengembalikan kanal bantuan yang dikelola tim.
// Nomor wajib diverifikasi ulang sebelum dipakai di materi publik.
func DefaultHelpResources() []HelpResource {
	return []HelpResource{
		{Name: "Kemenkes RI", Contact: "119 ext. 8", Note: "Layanan kesehatan jiwa. Verifikasi nomor sebelum digunakan."},
		{Name: "Darurat", Contact: "112", Note: "Jika ada bahaya langsung atau keadaan darurat."},
		{Name: "Orang tepercaya", Contact: "Hubungi orang tepercaya atau profesional", Note: "Kamu tidak harus menghadapinya sendiri."},
	}
}

const (
	// SafetyHelpTitleActive dipakai saat safety event aktif. Nada tenang,
	// bukan alarm.
	SafetyHelpTitleActive = "Kamu tidak sendirian"
	// SafetyHelpTitleIdle dipakai saat tidak ada pemicu aktif. Tombol bantuan
	// tetap perlu terlihat.
	SafetyHelpTitleIdle = "Butuh bantuan?"
)

// SafetyHelpMessageActive adalah pesan layar bantuan saat pemicu aktif.
func SafetyHelpMessageActive() string {
	return "Keselamatanmu yang terpenting. Kamu tidak harus menghadapi ini sendiri. Hubungi layanan kesehatan jiwa Kemenkes 119 ext. 8, orang tepercaya, atau profesional. Jika ada bahaya langsung, hubungi 112 atau 119. Kamu bisa berhenti dari aktivitas lain dan memilih langkah kecil yang paling mungkin dilakukan sekarang."
}

// SafetyHelpMessageIdle mengingatkan bahwa bantuan selalu tersedia.
func SafetyHelpMessageIdle() string {
	return "Kamu bisa menghubungi layanan kesehatan jiwa Kemenkes 119 ext. 8, orang tepercaya, atau profesional kapan saja. Jika ada bahaya langsung, hubungi 112 atau 119. Tidak perlu menunggu sampai keadaan terasa berat."
}
