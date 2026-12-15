package services

import (
	"regexp"
	"strings"
)

// Scope output yang diminta dari LLM pada chat coach.
const (
	coachScopeOnTopic  = "on_topic"
	coachScopeOffTopic = "off_topic"
)

// coachIntent adalah hasil gerbang scope deterministik sebelum LLM dipanggil.
type coachIntent string

const (
	coachIntentOnTopic  coachIntent = "on_topic"
	coachIntentAppInfo  coachIntent = "app_info"
	coachIntentOffTopic coachIntent = "off_topic"
)

var (
	coachMathExpressionPattern   = regexp.MustCompile(`\d+\s*[+\*/x×÷=]\s*\d+`)
	coachSimpleExpressionPattern = regexp.MustCompile(`^[\d\s+\-*/x×÷=().]+$`)
)

var coachAppInfoTerms = []string{
	"tujuan", "dibuat", "untuk apa", "fungsinya", "fungsi", "kegunaan", "gunanya",
	"manfaat", "cara kerja", "cara pakai", "cara menggunakan", "fitur", "privasi",
	"data saya", "data pribadi", "dataku", "aman", "konsen", "consent", "hapus data",
	"pembuat", "dikembangkan", "tentang", "apa itu", "itu apa", "apa ini", "bisa apa",
	"membantu apa", "layanan", "diagnosis", "medis", "darurat", "harga", "biaya",
	"gratis", "berbayar", "daftar akun", "login", "berguna", "kegunaannya", "maksud",
	"visi", "misi", "bekerja", "melindungi", "menyimpan", "dikirim", "disimpan",
	"kontrol", "penggunaan", "kelebihan", "kekurangan", "kenapa ada", "mengapa ada",
}

var coachAppMentionTerms = []string{
	"aplikasi", "mindscape", "platform", "sistem ini", "web ini", "coach ini",
}

var coachStandaloneAppInfoPatterns = []string{
	"kamu siapa", "siapa kamu", "kamu ai apa", "kamu itu apa", "kamu bot",
	"apakah kamu bot", "apakah kamu ai", "kamu manusia", "apakah kamu manusia",
	"kamu bisa apa", "apa yang bisa kamu lakukan", "apa yang bisa kamu bantu",
	"bisa bantu apa", "apa kemampuanmu", "apa kemampuan kamu",
	"apakah kamu dokter", "apakah kamu diagnosis", "apakah ini diagnosis",
	"apakah ini medis", "apakah ini alat medis",
	"apakah data saya aman", "apakah dataku aman", "data saya aman", "dataku aman",
	"apakah data pribadi saya aman", "apakah data saya disimpan",
	"apakah data saya dikumpulkan", "data apa yang disimpan",
	"data apa yang dikumpulkan", "data apa yang diambil", "data apa yang dicatat",
	"bagaimana data saya dilindungi", "apakah chat saya disimpan",
	"apakah chat saya dikirim", "apakah data saya dikirim",
	"apakah nama saya disimpan", "apakah email saya disimpan",
	"apakah catatan saya disimpan",
	"fitur apa saja", "fitur apa aja", "apa saja fiturnya", "fitur aplikasi",
	"daftar fitur", "apa tujuan aplikasi", "tujuan aplikasi",
	"apa itu aplikasi ini", "aplikasi ini apa", "aplikasi apa ini",
	"apakah mindscape", "jelaskan aplikasi ini", "jelaskan tentang aplikasi ini",
	"ceritakan tentang aplikasi ini", "apa yang bisa aplikasi ini lakukan",
	"apa yang bisa mindscape lakukan",
	"kenapa aplikasi ini", "mengapa aplikasi ini", "untuk apa aplikasi ini",
	"aplikasi ini untuk apa", "apa itu mindscape", "mindscape itu apa",
	"jelaskan mindscape", "tentang mindscape", "mindscape untuk apa",
	"kegunaan mindscape", "tujuan mindscape", "fungsi mindscape", "fitur mindscape",
	"cara kerja mindscape", "cara pakai mindscape", "cara menggunakan mindscape",
	"privasi mindscape",
}

// coachOffTopicPhrases sengaja memuat pertanyaan/permintaan yang jelas di luar
// cakupan wellbeing dan Mindscape. Kalimat pribadi yang sekadar menyebut mata
// pelajaran atau topik (misalnya "sulit fokus belajar matematika") TIDAK
// termasuk agar tidak salah tolak.
var coachOffTopicPhrases = []string{
	"indonesia merdeka", "kemerdekaan indonesia", "sejarah indonesia", "sejarah dunia",
	"perang dunia", "proklamasi kemerdekaan", "indonesia dijajah", "penjajahan belanda",
	"penjajahan jepang", "pahlawan nasional", "presiden indonesia", "wakil presiden",
	"ibu kota", "ibukota", "lagu kebangsaan", "bendera indonesia", "pancasila", "uud 1945",
	"soekarno", "soeharto", "kapan pemilu", "hasil pemilu", "pemenang pemilu",
	"tahun berapa", "tanggal berapa", "berapa tahun",
	"planet", "tata surya", "galaksi", "gunung tertinggi", "sungai terpanjang",
	"laut terdalam", "benua", "negara terbesar", "penduduk dunia",
	"fotosintesis", "teori relativitas", "teori evolusi", "hukum newton",
	"tabel periodik", "integral fungsi", "turunan fungsi", "aljabar linear",
	"kalkulus", "persamaan kuadrat", "trigonometri",
	"kode program", "source code", "contoh program", "buatkan kode", "buatkan program",
	"debug kode", "bahasa pemrograman", "cara coding", "belajar coding",
	"terjemahkan", "translate", "terjemahan",
	"resep masakan", "resep kue", "cara memasak", "cara membuat kue",
	"rekomendasi film", "sinopsis film", "rekomendasi lagu", "lirik lagu",
	"rekomendasi game", "skor bola", "klasemen", "sepak bola", "piala dunia",
	"harga saham", "apa itu saham", "cara beli saham", "kripto", "crypto",
	"bitcoin", "kurs dollar", "nilai tukar rupiah",
	"zodiak", "horoskop", "ramalan bintang", "tarot",
	"ramalan cuaca",
	"buatkan puisi", "buatkan pantun", "buatkan cerpen", "tulis puisi", "tuliskan puisi",
	"lelucon", "lawakan", "cerita lucu", "tebak tebakan",
	"kapan kamu lahir", "siapa yang menciptakan kamu", "dari mana asalmu",
}

var coachOffTopicPrefixes = []string{
	"resep ", "terjemahkan ", "translate ", "jelaskan teori ", "jelaskan sejarah ",
	"ceritakan sejarah ", "buatkan puisi", "buatkan pantun", "buatkan cerpen",
	"buatkan lagu", "tuliskan puisi", "tulis puisi",
}

// classifyCoachMessage menentukan apakah pesan chat sebaiknya dijawab dengan
// fakta Mindscape (app_info), ditolak dengan sopan (off_topic), atau diteruskan
// ke LLM/fallback wellbeing (on_topic). Fungsi ini deterministik dan tidak
// memanggil jaringan.
func classifyCoachMessage(message string) coachIntent {
	normalized := normalizeCrisisText(message)
	if normalized == "" {
		return coachIntentOnTopic
	}
	if isCoachAppInfoQuery(normalized) {
		return coachIntentAppInfo
	}
	if isCoachOffTopicQuery(message, normalized) {
		return coachIntentOffTopic
	}
	return coachIntentOnTopic
}

func isCoachAppInfoQuery(normalized string) bool {
	if containsAnyCoachPhrase(normalized, coachAppMentionTerms) &&
		containsAnyCoachPhrase(normalized, coachAppInfoTerms) {
		return true
	}
	return containsAnyCoachPhrase(normalized, coachStandaloneAppInfoPatterns)
}

func isCoachOffTopicQuery(message, normalized string) bool {
	trimmed := strings.TrimSpace(message)
	if coachSimpleExpressionPattern.MatchString(trimmed) &&
		strings.ContainsAny(trimmed, "+-*/xX×÷=") {
		return true
	}
	if containsAnyCoachPhrase(normalized, []string{"berapa", "hitung", "hasil"}) &&
		coachMathExpressionPattern.MatchString(trimmed) {
		return true
	}
	if containsAnyCoachPhrase(normalized, coachOffTopicPhrases) {
		return true
	}
	for _, prefix := range coachOffTopicPrefixes {
		if strings.HasPrefix(normalized, prefix) {
			return true
		}
	}
	return false
}

func containsAnyCoachPhrase(text string, phrases []string) bool {
	padded := " " + text + " "
	for _, phrase := range phrases {
		if strings.Contains(padded, " "+phrase+" ") {
			return true
		}
	}
	return false
}

// buildCoachScopeResponse mengembalikan balasan deterministik yang akurat
// untuk pertanyaan tentang aplikasi atau pertanyaan di luar cakupan. Dipakai
// sebelum LLM (tanpa panggilan jaringan) dan saat LLM menandai pesan off_topic.
func buildCoachScopeResponse(intent coachIntent) (string, []string) {
	if intent == coachIntentAppInfo {
		return "Mindscape adalah aplikasi pendamping refleksi kesejahteraan untuk pelajar, mahasiswa, dan pekerja muda. Tujuannya membantumu memahami pola stres, fokus, tidur, dan suasana hati dari ringkasan data agregat yang kamu izinkan, seperti check-in harian dan statistik Focus Room, bukan dari data mentah. Aku, Mindscape Coach, membantumu merefleksikan ringkasan itu. Fitur Mindscape meliputi ringkasan harian, Focus DNA, prakiraan risiko burnout 7 hari, quest recharge, laporan refleksi mingguan, dan kanal bantuan safety. Mindscape bukan alat diagnosis, nasihat medis, atau layanan darurat; kamu memegang kendali consent dan dapat menghapus seluruh data kapan saja.",
			[]string{
				"Tanyakan cara membaca ringkasan stres, fokus, atau tidurmu di Mindscape.",
				"Atur consent atau hapus data kapan saja melalui Pusat Privasi.",
			}
	}
	return "Maaf, pertanyaan itu di luar cakupan Mindscape Coach. Aku hanya dapat membantu refleksi kesejahteraan dan menjelaskan pola data Mindscape-mu, seperti stres, fokus, tidur, suasana hati, atau kebiasaan belajar, sehingga tidak akan menjawab pertanyaan umum di luar topik agar tidak memberi informasi yang keliru. Ceritakan saja bagaimana perasaanmu hari ini atau apa yang ingin kamu pahami dari ringkasanmu.",
		[]string{
			"Ceritakan bagaimana perasaan atau fokusmu hari ini.",
			"Tanyakan cara membaca ringkasan stres, tidur, atau fokus di Mindscape.",
		}
}
