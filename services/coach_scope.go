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
	coachIntentNonsense coachIntent = "nonsense"
)

var (
	coachMathExpressionPattern   = regexp.MustCompile(`\d+\s*[+\*/x×÷=]\s*\d+`)
	coachSimpleExpressionPattern = regexp.MustCompile(`^[\d\s+\-*/x×÷=().]+$`)
	coachDigitsOnlyPattern       = regexp.MustCompile(`^[\d\s]+$`)
)

// coachNonsenseExact memuat pesan asbun, tes, atau filler singkat tanpa konteks
// kesehatan maupun Mindscape agar langsung ditangani tanpa memakan kuota API LLM.
var coachNonsenseExact = map[string]struct{}{
	"p": {}, "pp": {}, "ppp": {},
	"tes": {}, "test": {}, "testing": {}, "cek": {}, "cek cek": {}, "cek 123": {}, "tes 123": {},
	"wkwk": {}, "wkwkwk": {}, "wkwkwkwk": {}, "wkwwk": {}, "hehe": {}, "hehehe": {},
	"hahaha": {}, "hahahaha": {}, "xixi": {}, "awokwok": {}, "awokawok": {}, "kwkw": {},
	"lol": {}, "lmao": {}, "bruh": {}, "njir": {}, "anjir": {},
	"asbun": {}, "ngasal": {}, "gabut": {}, "gabut nih": {}, "gabut banget": {}, "random": {},
	"blabla": {}, "blablabla": {}, "blah": {}, "blah blah": {},
	"hmm": {}, "hmmm": {}, "hm": {}, "oke": {}, "ok": {}, "sip": {},
	"y": {}, "ya": {}, "g": {}, "ga": {}, "gk": {}, "idk": {}, "entah": {}, "terserah": {},
	"apa aja": {}, "bebas": {},
	"qwerty": {}, "asdf": {}, "asdfg": {}, "asdfgh": {}, "asdfghjkl": {},
	"zxcv": {}, "zxcvbn": {}, "qwe": {}, "asd": {}, "zxc": {},
}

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
	"harga emas", "harga bbm", "harga motor", "harga mobil", "harga hp",
	"zodiak", "horoskop", "ramalan bintang", "tarot", "ramalan jodoh", "arti mimpi",
	"ramalan cuaca",
	"buatkan puisi", "buatkan pantun", "buatkan cerpen", "tulis puisi", "tuliskan puisi",
	"lelucon", "lawakan", "cerita lucu", "tebak tebakan",
	"gosip artis", "berita artis", "jadwal bola", "jadwal pertandingan", "prediksi skor",
	"cheat game", "cara hack", "nomor togel",
	"siapa pencipta", "siapa penemu", "berapa penduduk",
	"kapan kamu lahir", "siapa yang menciptakan kamu", "dari mana asalmu",
}

var coachOffTopicPrefixes = []string{
	"resep ", "terjemahkan ", "translate ", "jelaskan teori ", "jelaskan sejarah ",
	"ceritakan sejarah ", "buatkan puisi", "buatkan pantun", "buatkan cerpen",
	"buatkan lagu", "tuliskan puisi", "tulis puisi",
}

// classifyCoachMessage menentukan apakah pesan chat sebaiknya dijawab dengan
// fakta Mindscape (app_info), direspons dengan pengalihan asbun/tidak jelas
// (nonsense), ditolak dengan sopan (off_topic), atau diteruskan ke LLM/fallback
// kesehatan mental & fisik (on_topic). Fungsi ini deterministik dan tidak
// memanggil jaringan.
func classifyCoachMessage(message string) coachIntent {
	trimmed := strings.TrimSpace(message)
	if trimmed == "" {
		return coachIntentOnTopic
	}
	normalized := normalizeCrisisText(trimmed)
	if normalized == "" {
		return coachIntentNonsense
	}
	if isCoachAppInfoQuery(normalized) {
		return coachIntentAppInfo
	}
	if isCoachOffTopicQuery(trimmed, normalized) {
		return coachIntentOffTopic
	}
	if isCoachNonsenseQuery(normalized) {
		return coachIntentNonsense
	}
	return coachIntentOnTopic
}

func isCoachNonsenseQuery(normalized string) bool {
	if _, ok := coachNonsenseExact[normalized]; ok {
		return true
	}
	if coachDigitsOnlyPattern.MatchString(normalized) {
		return true
	}
	if isRepeatedSingleChar(normalized) {
		return true
	}
	fields := strings.Fields(normalized)
	if len(fields) == 1 && isGibberishToken(fields[0]) {
		return true
	}
	return false
}

func isRepeatedSingleChar(s string) bool {
	compact := strings.ReplaceAll(s, " ", "")
	if len(compact) < 3 {
		return false
	}
	first := compact[0]
	for i := 1; i < len(compact); i++ {
		if compact[i] != first {
			return false
		}
	}
	return true
}

func isGibberishToken(token string) bool {
	if len(token) < 5 {
		return false
	}
	hasLetter := false
	for _, r := range token {
		if r >= 'a' && r <= 'z' {
			hasLetter = true
			if r == 'a' || r == 'i' || r == 'u' || r == 'e' || r == 'o' {
				return false
			}
		}
	}
	return hasLetter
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
// untuk pertanyaan tentang aplikasi, pesan asbun/tidak jelas, atau pertanyaan
// di luar cakupan. Dipakai sebelum LLM (tanpa panggilan jaringan) dan saat LLM
// menandai pesan off_topic.
func buildCoachScopeResponse(intent coachIntent) (string, []string) {
	if intent == coachIntentAppInfo {
		return "Mindscape adalah aplikasi pendamping refleksi kesejahteraan untuk pelajar, mahasiswa, dan pekerja muda. Tujuannya membantumu memahami pola stres, fokus, tidur, dan suasana hati dari ringkasan data agregat yang kamu izinkan, seperti check-in harian dan statistik Focus Room, bukan dari data mentah. Aku, Mindscape Coach, membantumu merefleksikan ringkasan itu serta menjawab pertanyaan singkat seputar kesehatan mental dan fisik. Fitur Mindscape meliputi ringkasan harian, Focus DNA, prakiraan risiko burnout 7 hari, quest recharge, laporan refleksi mingguan, dan kanal bantuan safety. Mindscape bukan alat diagnosis, nasihat medis, atau layanan darurat; kamu memegang kendali consent dan dapat menghapus seluruh data kapan saja.",
			[]string{
				"Tanyakan cara membaca ringkasan stres, fokus, atau tidurmu di Mindscape.",
				"Atur consent atau hapus data kapan saja melalui Pusat Privasi.",
			}
	}
	if intent == coachIntentNonsense {
		return "Pesanmu belum terlalu jelas atau di luar konteks. Aku Mindscape Coach—siap bantu singkat dan langsung ke inti seputar aplikasi Mindscape, kesehatan mental (stres, fokus, emosi), serta kesehatan tubuh (tidur, lelah, peregangan, pola hidup). Coba tulis pertanyaan atau keluhanmu singkat saja.",
			[]string{
				"Tanyakan tips singkat untuk stres, fokus, tidur, atau kebugaran tubuh.",
				"Ceritakan keluhanmu hari ini atau tanyakan ringkasan data Mindscape-mu.",
			}
	}
	return "Maaf, pertanyaan itu di luar cakupan Mindscape Coach. Aku hanya bisa membantu seputar aplikasi Mindscape, kesehatan mental (stres, fokus, suasana hati, burnout), dan kesehatan tubuh (tidur, kelelahan fisik, peregangan, kebiasaan sehat) agar jawabanku tetap relevan dan efisien. Tanyakan saja hal seputar kesehatanmu atau ringkasan Mindscape-mu.",
		[]string{
			"Tanyakan hal seputar kesehatan mental atau kesehatan tubuhmu hari ini.",
			"Tanyakan cara membaca ringkasan stres, tidur, atau fokus di Mindscape.",
		}
}
