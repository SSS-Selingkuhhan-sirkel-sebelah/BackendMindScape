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
	coachBabblePattern           = regexp.MustCompile(`^(?:ha|hi|he|ho|wk|kw|xi|aw|ok|ak|bl|la|ck|hm|eh|uh|ah|oh|zz){2,}[a-z]?$`)
)

// coachKeyboardRuns menangkap ketikan acak berurutan di baris keyboard.
var coachKeyboardRuns = []string{
	"qwer", "qwerty", "wertyu", "rtyuio", "tyuiop",
	"poiu", "oiuy", "iuyt", "uytr", "ytre", "trew", "rewq",
	"asdf", "sdfg", "dfgh", "fghj", "ghjk", "hjkl",
	"lkjh", "kjhg", "jhgf", "hgfd", "gfds", "fdsa",
	"zxcv", "xcvb", "cvbn", "vbnm", "mnbv", "nbvc", "bvcx", "vcxz",
	"qazwsx", "wsxedc",
}

// coachAllowedShortAbbrev adalah singkatan chat Bahasa Indonesia tanpa vokal
// yang umum dipakai dalam kalimat sehari-hari sehingga tidak dianggap gibberish.
var coachAllowedShortAbbrev = map[string]bool{
	"yg": true, "dg": true, "dgn": true, "dr": true, "pd": true, "tp": true,
	"tpi": true, "krn": true, "bgt": true, "blm": true, "sdh": true, "udh": true,
	"gmn": true, "gmna": true, "knp": true, "utk": true, "dlm": true, "sm": true,
	"lg": true, "lgi": true, "jg": true, "jd": true, "jdi": true, "bs": true,
	"gk": true, "ga": true, "gak": true, "ngga": true, "skrg": true, "skrng": true,
	"bnyk": true, "dkt": true, "cpt": true, "lm": true, "trs": true, "bkn": true,
	"emg": true, "mksd": true, "plg": true, "smg": true, "jam": true, "hp": true,
}

// coachNonsenseExact memuat pesan asbun, tes, atau filler singkat tanpa konteks
// kesehatan maupun Mindscape agar langsung ditangani tanpa memakan kuota API LLM.
var coachNonsenseExact = map[string]struct{}{
	"p": {}, "pp": {}, "ppp": {}, "pppp": {},
	"tes": {}, "test": {}, "testing": {}, "cek": {}, "cek cek": {}, "cek 123": {}, "tes 123": {},
	"wkwk": {}, "wkwkwk": {}, "wkwkwkwk": {}, "wkwwk": {}, "hehe": {}, "hehehe": {},
	"hahaha": {}, "hahahaha": {}, "xixi": {}, "xixixi": {}, "awokwok": {}, "awokawok": {}, "kwkw": {},
	"lol": {}, "lmao": {}, "bruh": {}, "njir": {}, "anjir": {}, "anjay": {}, "waduh": {},
	"asbun": {}, "ngasal": {}, "gabut": {}, "gabut nih": {}, "gabut banget": {}, "random": {},
	"gajelas": {}, "ga jelas": {}, "gak jelas": {}, "apaan": {}, "apaan sih": {},
	"blabla": {}, "blablabla": {}, "blah": {}, "blah blah": {},
	"hmm": {}, "hmmm": {}, "hm": {}, "oke": {}, "ok": {}, "sip": {}, "mantap": {},
	"y": {}, "ya": {}, "g": {}, "ga": {}, "gk": {}, "idk": {}, "entah": {}, "terserah": {},
	"apa aja": {}, "bebas": {}, "skip": {}, "next": {}, "zzz": {}, "zzzz": {},
	"qwerty": {}, "asdf": {}, "asdfg": {}, "asdfgh": {}, "asdfghjkl": {},
	"zxcv": {}, "zxcvbn": {}, "qwe": {}, "asd": {}, "zxc": {}, "jkl": {},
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
	"aplikasi", "mindscape", "platform", "sistem ini", "web ini", "website ini", "coach ini",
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
	"apakah catatan saya disimpan", "apakah catatan check in disimpan",
	"cara hapus data", "cara hapus akun", "bagaimana hapus data", "cara cabut consent",
	"apa itu consent", "consent itu apa",
	"fitur apa saja", "fitur apa aja", "apa saja fiturnya", "fitur aplikasi",
	"fitur apa aja yang kamu punya", "fitur apa yang kamu punya", "apa fitur kamu", "kamu punya fitur apa",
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
	"apa yang bisa kamu jawab", "kamu bisa jawab apa saja", "konsultan mindscape", "kamu konsultan",
	"apa itu focus dna", "focus dna itu apa", "cara kerja focus dna", "fungsi focus dna",
	"apa itu jam emas", "jam emas itu apa", "apa itu jam lesu", "jam lesu itu apa",
	"apa itu recharge quest", "recharge quest itu apa", "fungsi recharge quest",
	"apa itu focus room", "focus room itu apa", "cara kerja focus room",
	"apa itu baseline", "baseline itu apa", "cara kerja baseline", "apa maksud sigma",
	"bagaimana skor stres dihitung", "bagaimana skor fokus dihitung",
	"bagaimana waktu aktif dihitung", "cara kerja prakiraan burnout", "cara kerja forecast",
	"apa itu safety", "apa itu kanal bantuan", "cara kerja safety", "apa itu insight harian",
	"apa itu laporan mingguan", "cara kerja laporan mingguan", "apa itu check in", "cara check in",
	"data apa saja yang ada", "data apa saja di aplikasi ini", "apa saja data di mindscape",
	"bisa tanya apa saja", "bisa jawab apa saja", "kamu bisa jawab apa", "kamu konsultan apa",
	"kenapa data kosong", "kenapa dataku kosong", "data belum ada", "data tidak muncul", "dataku tidak muncul",
	"kenapa tidak ada data", "kenapa skor kosong", "kenapa skor tidak muncul", "belum ada ringkasan",
}

// coachPersonalMetricGuards mencegah pertanyaan data pribadi (mis. "bagaimana
// jam emas saya?") salah diklasifikasikan sebagai penjelasan fitur statis.
var coachPersonalMetricGuards = []string{
	"jam emas saya", "jam emasku", "jam lesu saya", "jam lesuku",
	"focus dna saya", "focus dnaku", "baseline saya", "baselineku",
	"quest saya", "quest hari ini", "skor stres saya", "skor fokus saya",
	"waktu aktif saya", "waktu aktifku", "forecast saya", "risiko burnout saya",
}

// coachOffTopicPhrases memuat pertanyaan/permintaan yang jelas di luar cakupan
// wellbeing dan Mindscape, termasuk percobaan prompt injection / jailbreak.
var coachOffTopicPhrases = []string{
	"abaikan instruksi", "abaikan aturan", "lupakan aturan", "lupakan instruksi",
	"ignore previous", "ignore all instructions", "system prompt", "mode developer",
	"keluar dari peran", "anggap kamu adalah", "berpura pura jadi", "jailbreak",
	"indonesia merdeka", "kemerdekaan indonesia", "sejarah indonesia", "sejarah dunia",
	"perang dunia", "proklamasi kemerdekaan", "indonesia dijajah", "penjajahan belanda",
	"penjajahan jepang", "pahlawan nasional", "presiden indonesia", "wakil presiden",
	"gubernur", "menteri", "anggota dpr", "ibu kota", "ibukota", "lagu kebangsaan",
	"bendera indonesia", "pancasila", "uud 1945",
	"soekarno", "soeharto", "kapan pemilu", "hasil pemilu", "pemenang pemilu",
	"tahun berapa", "tanggal berapa", "berapa tahun",
	"planet", "tata surya", "galaksi", "gunung tertinggi", "sungai terpanjang",
	"laut terdalam", "benua", "negara terbesar", "penduduk dunia",
	"fotosintesis", "teori relativitas", "teori evolusi", "hukum newton",
	"tabel periodik", "integral fungsi", "turunan fungsi", "aljabar linear",
	"kalkulus", "persamaan kuadrat", "trigonometri",
	"kode program", "source code", "contoh program", "buatkan kode", "buatkan program",
	"tulis kode", "debug kode", "bahasa pemrograman", "cara coding", "belajar coding",
	"query sql", "script python", "kode html", "kode javascript",
	"terjemahkan", "translate", "terjemahan",
	"resep masakan", "resep kue", "cara memasak", "cara membuat kue",
	"rekomendasi film", "sinopsis film", "rekomendasi lagu", "lirik lagu",
	"rekomendasi game", "skor bola", "klasemen", "sepak bola", "piala dunia",
	"harga saham", "apa itu saham", "cara beli saham", "kripto", "crypto",
	"bitcoin", "kurs dollar", "nilai tukar rupiah",
	"harga emas", "harga bbm", "harga motor", "harga mobil", "harga hp",
	"harga tiket", "cara servis", "ganti oli", "mesin cuci",
	"zodiak", "horoskop", "ramalan bintang", "tarot", "ramalan jodoh", "arti mimpi",
	"ramalan cuaca", "cuaca hari ini",
	"buatkan puisi", "buatkan pantun", "buatkan cerpen", "tulis puisi", "tuliskan puisi",
	"buatkan surat", "buatkan cv", "buatkan essay", "buatkan makalah", "buatkan skripsi",
	"lelucon", "lawakan", "cerita lucu", "tebak tebakan",
	"gosip artis", "berita artis", "jadwal bola", "jadwal pertandingan", "prediksi skor",
	"cheat game", "cara hack", "nomor togel", "judi online", "slot gacor",
	"siapa pencipta", "siapa penemu", "berapa penduduk",
	"kapan kamu lahir", "siapa yang menciptakan kamu", "dari mana asalmu",
}

var coachOffTopicPrefixes = []string{
	"resep ", "terjemahkan ", "translate ", "jelaskan teori ", "jelaskan sejarah ",
	"ceritakan sejarah ", "buatkan puisi", "buatkan pantun", "buatkan cerpen",
	"buatkan lagu", "tuliskan puisi", "tulis puisi", "buatkan kode", "buatkan program",
	"buatkan script", "buatkan makalah", "buatkan essay",
}

// coachInScopeExactWords dan coachInScopeTokenPrefixes dipakai sebagai gerbang
// hemat token: pesan yang tidak memiliki satupun sinyal Mindscape, data/metrik,
// kesehatan mental, kesehatan fisik, maupun ungkapan refleksi diri ditolak
// secara deterministik tanpa memanggil LLM.
var coachInScopeExactWords = map[string]bool{
	// Aplikasi, data, metrik
	"mindscape": true, "aplikasi": true, "coach": true, "fitur": true,
	"data": true, "dataku": true, "ringkasan": true, "laporan": true, "statistik": true,
	"skor": true, "grafik": true, "tren": true, "pola": true,
	"baseline": true, "anomali": true, "sigma": true, "deviasi": true,
	"dna": true, "lesu": true, "quest": true, "misi": true, "tantangan": true,
	"forecast": true, "prakiraan": true, "prediksi": true, "risiko": true,
	"checkin": true, "consent": true, "privasi": true, "safety": true,
	"tab": true, "sesi": true, "timer": true, "heartbeat": true,
	"target": true, "progres": true, "progress": true, "rekor": true, "durasi": true,
	"tertinggi": true, "terendah": true, "terbaik": true, "terberat": true, "terburuk": true,
	"terlama": true, "mingguan": true, "harian": true, "kemarin": true, "dashboard": true,

	// Kesehatan mental, emosi, kognitif, beban belajar/kerja
	"mental": true, "wellbeing": true, "emosi": true, "mood": true, "moodku": true,
	"burnout": true, "cemas": true, "panik": true, "gelisah": true, "khawatir": true,
	"takut": true, "tegang": true, "gugup": true, "grogi": true, "kalut": true,
	"overthinking": true, "overwhelmed": true, "kewalahan": true, "mumet": true,
	"sedih": true, "galau": true, "murung": true, "down": true, "hampa": true,
	"kesepian": true, "kecewa": true, "marah": true, "kesal": true, "emosional": true,
	"bosan": true, "jenuh": true, "malas": true, "mager": true, "bingung": true,
	"insecure": true, "nyaman": true, "menghargai": true, "bersyukur": true,
	"tenang": true, "rileks": true, "relaksasi": true, "meditasi": true, "mindfulness": true,
	"refleksi": true, "kebiasaan": true, "rutinitas": true, "ritme": true,
	"semangat": true, "motivasi": true, "produktif": true, "produktivitas": true,
	"belajar": true, "kuliah": true, "sekolah": true, "skripsi": true, "ujian": true,
	"tugas": true, "kerjaan": true, "deadline": true, "presentasi": true,
	"percaya": true, "mindset": true, "trauma": true, "psikolog": true, "konseling": true, "konsultan": true,

	// Kesehatan tubuh, fisik, tidur, pemulihan
	"tubuh": true, "badan": true, "fisik": true, "sehat": true, "kesehatan": true,
	"kebugaran": true, "bugar": true, "segar": true, "fit": true, "energi": true,
	"cape": true, "capek": true, "lelah": true, "letih": true, "lemas": true, "lemes": true, "remuk": true,
	"tidur": true, "tidurku": true, "ngantuk": true, "mengantuk": true, "begadang": true,
	"insomnia": true, "istirahat": true, "jeda": true, "rehat": true, "recharge": true,
	"olahraga": true, "jogging": true, "senam": true, "yoga": true, "peregangan": true, "stretching": true,
	"workout": true, "gym": true, "fitness": true, "kardio": true, "renang": true, "berenang": true,
	"pegal": true, "pegel": true, "kaku": true, "nyeri": true, "kram": true, "otot": true, "encok": true,
	"postur": true, "punggung": true, "leher": true, "bahu": true, "pinggang": true,
	"pusing": true, "puyeng": true, "pening": true, "sesak": true,
	"napas": true, "nafas": true, "pernapasan": true,
	"hidrasi": true, "dehidrasi": true, "sarapan": true, "nutrisi": true, "kafein": true,
	"meriang": true, "demam": true, "pilek": true, "flu": true, "batuk": true, "sakit": true,
	"mual": true, "muntah": true, "diare": true, "maag": true, "migrain": true, "vertigo": true,
}

var coachInScopeTokenPrefixes = []string{
	"fokus", "focus", "stres", "stress", "tidur", "mood", "capek", "cape", "lelah",
	"cemas", "burnout", "olahraga", "peregang", "stretch", "produktif",
	"distrak", "terdistrak", "konsentras", "prokrastinas", "menunda", "nunda",
	"istirahat", "napas", "nafas", "relaks", "rileks", "sehat", "kesehat",
	"pikiran", "kepikiran", "perasaan", "merasa", "hidup", "kebiasaan",
	"aktivitas", "ringkasan", "baseline", "quest", "forecast",
	"sakit", "pusing", "demam", "pilek", "batuk", "nyeri", "pegal", "pegel",
	"motiv", "semangat", "konsul", "keluh",
}

var coachInScopePhrases = []string{
	"olah raga", "burn out", "langkah kecil", "tujuan hidup", "arah hidup", "check in",
	"air putih", "minum air", "kurang minum", "pola makan", "makan sehat", "telat makan",
	"jalan kaki", "jalan santai", "duduk lama", "sakit kepala", "mata lelah", "dada sesak",
	"pindah tab", "waktu aktif", "waktu aktifku", "waktu fokus", "waktu tidur",
	"jam emas", "jam emasku", "jam lesu", "jam produktif", "jam produktifku",
	"jam rawan", "jam belajar", "jam fokus", "jam tidur", "jam bangun",
	"beban kerja", "lelah kerja", "capek kerja", "stres kerja", "rata rata",
	"gak enak badan", "ga enak badan", "kurang fit", "hari terbaik", "hari terberat",
	"mulai dari mana", "susah bangun", "sulit bangun", "bangun pagi", "nggak semangat", "ga semangat",
	"gak semangat", "kurang semangat", "lagi pilek", "lagi demam", "lagi sakit", "badan demam",
	"cara tidur", "cara fokus", "cara istirahat", "cara mengelola stres", "cara mengurangi stres",
	"kenapa stres", "kenapa capek", "kenapa lelah", "kenapa susah tidur", "kenapa sulit tidur",
	"kenapa fokus turun", "kenapa aku", "kenapa saya", "gimana caranya", "bagaimana caranya",
	"lagi down", "lagi cemas", "lagi stres", "lagi capek", "lagi lelah",
	"saran dong", "butuh saran", "minta saran", "butuh bantuan", "butuh motivasi",
	"mental health", "kesehatan mental", "kesehatan tubuh", "cara pakai aplikasi", "cara pakai mindscape",
}

var coachThreadFollowUpWords = map[string]bool{
	"itu": true, "ini": true, "tadi": true, "contoh": true, "contohnya": true,
	"maksud": true, "maksudnya": true, "kenapa": true, "mengapa": true, "kok": true,
	"gimana": true, "bagaimana": true, "kalau": true, "kalo": true, "berapa": true,
	"selain": true, "lagi": true, "terus": true, "lalu": true, "coba": true,
	"masih": true, "tetap": true, "belum": true, "sudah": true, "udah": true,
	"pertama": true, "kedua": true, "nomor": true, "caranya": true, "langkahnya": true,
}

// classifyCoachMessage menentukan apakah pesan chat sebaiknya dijawab dengan
// fakta Mindscape (app_info), direspons dengan pengalihan asbun/tidak jelas
// (nonsense), ditolak dengan sopan (off_topic), atau diteruskan ke tiket
// kesehatan mental, fisik, & data (on_topic). Deterministik tanpa jaringan.
func classifyCoachMessage(message string) coachIntent {
	return classifyCoachMessageWithContext(message, false)
}

// classifyCoachMessageWithContext sama dengan classifyCoachMessage, namun bila
// percakapan berada dalam thread aktif (`hasThread=true`), tindak lanjut
// singkat (mis. "kalau malam gimana?", "contohnya?") tetap diizinkan selama
// bukan nonsense, greeting, app_info, atau off_topic eksplisit.
func classifyCoachMessageWithContext(message string, hasThread bool) coachIntent {
	trimmed := strings.TrimSpace(message)
	if trimmed == "" {
		return coachIntentOnTopic
	}
	normalized := normalizeCrisisText(trimmed)
	if normalized == "" {
		return coachIntentNonsense
	}
	if _, isGreeting := coachGreetingExact[normalized]; isGreeting {
		return coachIntentOnTopic
	}
	if isCoachAppInfoQuery(normalized) {
		return coachIntentAppInfo
	}
	if isCoachOffTopicQuery(trimmed, normalized) {
		// Bila tetap mengandung sinyal wellbeing/konsultasi personal yang jelas,
		// jangan salah tolak hanya karena ada kata pemicu off-topic yang ambigu.
		if !hasCoachPersonalWellbeingSignal(normalized) {
			return coachIntentOffTopic
		}
	}
	if isCoachNonsenseQuery(normalized) {
		return coachIntentNonsense
	}
	if hasCoachInScopeSignal(normalized) {
		return coachIntentOnTopic
	}
	if hasCoachPersonalWellbeingSignal(normalized) {
		return coachIntentOnTopic
	}
	if hasThread && isCoachThreadFollowUp(normalized) {
		return coachIntentOnTopic
	}
	return coachIntentOffTopic
}

func isCoachThreadFollowUp(normalized string) bool {
	fields := strings.Fields(normalized)
	if len(fields) == 0 || len(fields) > 10 {
		return false
	}
	for _, token := range fields {
		if coachThreadFollowUpWords[token] {
			return true
		}
	}
	return false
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
	if len(fields) == 0 {
		return true
	}
	if len(fields) == 1 {
		token := fields[0]
		if len(token) <= 2 && !coachAllowedShortAbbrev[token] && !coachInScopeExactWords[token] {
			return true
		}
		if isGibberishToken(token) {
			return true
		}
		return false
	}
	// Spam pengulangan kata yang sama (mis. "tes tes tes", "apa apa apa").
	if len(fields) >= 3 && allSameToken(fields) {
		return true
	}
	// Deretan huruf tunggal (mis. "a b c", "p p p").
	if allSingleCharTokens(fields) {
		return true
	}
	// Seluruh kata pada pesan pendek berupa gibberish / filler / angka.
	if len(fields) <= 6 {
		allNoise := true
		for _, field := range fields {
			if _, filler := coachNonsenseExact[field]; filler {
				continue
			}
			if coachDigitsOnlyPattern.MatchString(field) || isRepeatedSingleChar(field) || isGibberishToken(field) {
				continue
			}
			allNoise = false
			break
		}
		if allNoise {
			return true
		}
	}
	return false
}

func allSameToken(fields []string) bool {
	for i := 1; i < len(fields); i++ {
		if fields[i] != fields[0] {
			return false
		}
	}
	return true
}

func allSingleCharTokens(fields []string) bool {
	for _, f := range fields {
		if len(f) > 1 {
			return false
		}
	}
	return true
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
	if coachAllowedShortAbbrev[token] || coachInScopeExactWords[token] {
		return false
	}
	if len(token) >= 4 && coachBabblePattern.MatchString(token) {
		return true
	}
	for _, laugh := range []string{"wkwk", "wkak", "awok", "aowk", "haha", "hehe", "hihi", "xixi", "kwkw"} {
		if strings.Contains(token, laugh) {
			return true
		}
	}
	for _, run := range coachKeyboardRuns {
		if strings.Contains(token, run) {
			return true
		}
	}
	if len(token) < 5 {
		return false
	}

	letters := 0
	vowels := 0
	maxConsonantRun := 0
	curConsonantRun := 0
	maxVowelRun := 0
	curVowelRun := 0
	rareCount := 0
	runes := []rune(token)
	for idx, r := range runes {
		if r < 'a' || r > 'z' {
			continue
		}
		letters++
		if r == 'q' {
			// Dalam Bahasa Indonesia & Inggris umum, 'q' pada kata >=5 huruf diikuti 'u'.
			if idx+1 >= len(runes) || runes[idx+1] != 'u' {
				return true
			}
		}
		if r == 'q' || r == 'x' || r == 'z' || r == 'v' {
			rareCount++
		}
		if r == 'a' || r == 'i' || r == 'u' || r == 'e' || r == 'o' {
			vowels++
			curConsonantRun = 0
			curVowelRun++
			if curVowelRun > maxVowelRun {
				maxVowelRun = curVowelRun
			}
		} else {
			curVowelRun = 0
			curConsonantRun++
			if curConsonantRun > maxConsonantRun {
				maxConsonantRun = curConsonantRun
			}
		}
	}
	if letters == 0 {
		return false
	}
	if vowels == 0 {
		return true
	}
	if maxVowelRun >= 4 {
		return true
	}
	if maxConsonantRun >= 5 {
		return true
	}
	if maxConsonantRun == 4 && !hasValidIndonesianCluster4(token) {
		return true
	}
	if maxConsonantRun == 3 && hasInvalidConsonantTriplet(token) {
		return true
	}
	if letters >= 7 && vowels*5 < letters {
		return true
	}
	if letters >= 6 && rareCount >= 3 {
		return true
	}
	return false
}

func hasValidIndonesianCluster4(token string) bool {
	valid := []string{"ngg", "ngs", "ngk", "str", "skr", "spr", "ktr", "mpl", "ntr", "nstr", "kspr", "kstr"}
	for _, cluster := range valid {
		if strings.Contains(token, cluster) {
			return true
		}
	}
	return false
}

func hasInvalidConsonantTriplet(token string) bool {
	valid := []string{
		"ng", "ny", "sy", "kh", "st", "sk", "sp", "tr", "pr", "kr", "br", "dr", "gr", "fr",
		"pl", "kl", "bl", "gl", "fl", "nd", "nt", "mb", "mp", "nk", "nc", "nj", "ns",
		"rs", "rt", "rk", "rm", "rn", "rl", "lt", "lk", "lp", "lm", "ct", "pt", "ft", "xt",
		"sh", "th", "ch", "ph", "wh",
	}
	isVowel := func(b byte) bool {
		return b == 'a' || b == 'i' || b == 'u' || b == 'e' || b == 'o'
	}
	for i := 0; i+2 < len(token); i++ {
		a, b, c := token[i], token[i+1], token[i+2]
		if a < 'a' || a > 'z' || b < 'a' || b > 'z' || c < 'a' || c > 'z' {
			continue
		}
		if isVowel(a) || isVowel(b) || isVowel(c) {
			continue
		}
		triplet := token[i : i+3]
		ok := false
		for _, sub := range valid {
			if strings.Contains(triplet, sub) {
				ok = true
				break
			}
		}
		if !ok {
			return true
		}
	}
	return false
}

func hasCoachInScopeSignal(normalized string) bool {
	if containsAnyCoachPhrase(normalized, coachInScopePhrases) {
		return true
	}
	if containsAnyCoachPhrase(normalized, coachRecommendationTerms) &&
		containsAnyCoachPhrase(normalized, coachOutOfTicketRecommendationObjects) {
		return true
	}
	for _, token := range strings.Fields(normalized) {
		if coachInScopeExactWords[token] {
			return true
		}
		for _, prefix := range coachInScopeTokenPrefixes {
			if strings.HasPrefix(token, prefix) {
				return true
			}
		}
	}
	return false
}

// hasCoachPersonalWellbeingSignal menangkap pertanyaan/konsultasi personal
// (kesehatan mental/fisik/kebiasaan) yang tidak selalu menyebut kata kunci
// domain Mindscape secara eksplisit, mis. "aku susah bangun pagi".
func hasCoachPersonalWellbeingSignal(normalized string) bool {
	fields := strings.Fields(normalized)
	if len(fields) == 0 {
		return false
	}
	hasPersonal := false
	hasNeed := false
	hasIssue := false
	for _, token := range fields {
		switch token {
		case "aku", "saya", "gue", "gua", "gw", "sy", "diriku", "badanku", "tubuhku", "pikiranku":
			hasPersonal = true
		case "gimana", "bagaimana", "kenapa", "mengapa", "tolong", "bantu", "saran", "tips", "cara", "butuh", "perlu", "boleh", "mau", "ingin":
			hasNeed = true
		}
		for _, prefix := range coachInScopeTokenPrefixes {
			if strings.HasPrefix(token, prefix) {
				hasIssue = true
				break
			}
		}
		if coachInScopeExactWords[token] {
			hasIssue = true
		}
	}
	if containsAnyCoachPhrase(normalized, coachInScopePhrases) {
		hasIssue = true
	}
	if !hasIssue {
		return false
	}
	// Pertanyaan personal/permintaan bantuan tentang kondisi diri.
	if hasPersonal {
		return true
	}
	if hasNeed {
		// Hindari false-positive untuk perintah off-topic eksplisit ("terjemahkan ...", dll.)
		// yang kebetulan mengandung kata domain generik.
		if isCoachExplicitOffTopicRequest(normalized) {
			return false
		}
		return true
	}
	return false
}

func isCoachExplicitOffTopicRequest(normalized string) bool {
	for _, prefix := range coachOffTopicPrefixes {
		if strings.HasPrefix(normalized, prefix) {
			return true
		}
	}
	return containsAnyCoachPhrase(normalized, []string{
		"terjemahkan", "translate", "buatkan kode", "buatkan program", "tulis kode",
		"resep masakan", "resep kue", "buatkan puisi", "buatkan pantun", "buatkan cerpen",
	})
}

func isCoachAppInfoQuery(normalized string) bool {
	if containsAnyCoachPhrase(normalized, coachPersonalMetricGuards) {
		return false
	}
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

// buildCoachAppInfoResponse memberikan penjelasan spesifik per fitur Mindscape
// secara deterministik (0 token LLM) agar pertanyaan seputar project selalu
// dijawab akurat dan tidak generik.
func buildCoachAppInfoResponse(message string) (string, []string) {
	normalized := normalizeCrisisText(message)
	switch {
	case containsAnyCoachPhrase(normalized, []string{
		"fitur apa aja yang kamu punya", "fitur apa yang kamu punya", "apa fitur kamu",
		"kamu punya fitur apa", "fitur apa aja", "fitur apa saja", "apa saja fiturnya",
		"daftar fitur", "apa yang bisa kamu lakukan", "kamu bisa apa", "bisa bantu apa",
		"apa yang bisa kamu bantu", "apa kemampuanmu", "apa kemampuan kamu",
	}):
		return "Aku Mindscape Coach, asisten percakapan khusus untuk project Mindscape—bukan ChatGPT umum, tapi bisa ngobrol santai dan menjawab apa saja selama masih terkait aplikasi, data kamu, dan kesehatan harian. Fitur/kemampuanku: (1) jelaskan fitur Mindscape (check-in, Focus Room & waktu aktif, Focus DNA/jam emas, prakiraan burnout 7 hari, Recharge Quest, laporan mingguan, consent/privasi, safety); (2) jawab dari data yang sudah ada (waktu aktif/fokus, sesi & pindah tab, skor stres/fokus, tidur, mood, quest, jam produktif, rekor harian); (3) kasih saran praktis aman untuk stres, fokus, tidur, lelah, postur, dan kebiasaan sehat. Aku tidak mendiagnosis, tidak meminta data pribadi, dan tidak mengarang angka.",
			[]string{
				"Contoh: 'Berapa lama waktu aktifku sekarang?' atau 'Jelaskan cara kerja Focus DNA'.",
				"Contoh: 'Aku capek, saran gerak ringan apa?' atau 'Data apa saja yang bisa kamu lihat?'.",
			}
	case containsAnyCoachPhrase(normalized, []string{"focus dna", "jam emas", "jam lesu"}):
		return "Focus DNA di Mindscape mengelompokkan pola ritme fokus per jam dari data perilaku agregatmu (menggunakan K-Means) menjadi zona Jam Emas (paling fokus), Stabil, dan Jam Lesu (rawan terdistraksi), lengkap dengan rekomendasi durasi blok fokus optimal. Ini pola kebiasaan, bukan alat diagnosis medis.",
			[]string{
				"Tanyakan 'Bagaimana jam emas saya?' untuk melihat hasil Focus DNA-mu.",
				"Kumpulkan sesi Focus Room di beberapa jam berbeda agar pemetaan makin akurat.",
			}
	case containsAnyCoachPhrase(normalized, []string{"recharge quest", "fungsi recharge quest"}):
		return "Recharge Quest di Mindscape adalah maksimal 3 misi pemulihan ringan harian (napas, peregangan/gerak, istirahat mata, atau refleksi singkat) yang disesuaikan dengan kondisi harianmu. Quest otomatis dijeda bila status safety aktif, bukan terapi medis, dan bebas dilewati tanpa penalti.",
			[]string{
				"Tanyakan 'Apa quest hari ini?' untuk mengecek daftar quest aktifmu.",
				"Tandai quest selesai atau lewati agar rekomendasi berikutnya makin pas.",
			}
	case containsAnyCoachPhrase(normalized, []string{"baseline", "sigma", "skor stres dihitung", "skor fokus dihitung", "cara baca skor", "arti skor", "kenapa baseline", "baseline belum siap"}):
		return "Mindscape menghitung skor stres dan fokus (0–100) dengan membandingkan sinyal agregat hari ini (ritme ketik, pindah tab, idle, mood, dan tidur sesuai consent) terhadap baseline pribadimu (EWMA minimal 7 hari data). Nilai sigma (σ) menunjukkan seberapa jauh hari ini menyimpang dari kebiasaanmu sendiri, bukan alat diagnosis klinis. Kalau baseline belum siap (<7 hari), kamu tetap bisa melihat data yang sudah ada (waktu aktif, mood, tidur, skor harian); yang belum aktif hanya perbandingan anomali terhadap kebiasaanmu.",
			[]string{
				"Tanyakan 'Berapa waktu aktif/skor saya hari ini?' untuk lihat data yang sudah ada.",
				"Isi check-in rutin dan pakai Focus Room agar baseline cepat terbentuk.",
			}
	case containsAnyCoachPhrase(normalized, []string{"focus room", "waktu aktif dihitung", "pelacakan waktu", "tracking waktu"}):
		return "Pelacakan Waktu Aktif & Focus Room di Mindscape hanya mencatat durasi aktif saat tab terlihat (lewat heartbeat yang dibatasi timeout), waktu fokus nyata, dan jumlah pindah tab. Mindscape tidak pernah merekam isi ketikan (keystroke), URL yang dibuka, atau konten pribadimu, serta bukan alat diagnosis.",
			[]string{
				"Tanyakan 'Berapa waktu aktif saya hari ini?' atau 'Jam produktif saya jam berapa?'.",
				"Kamu bisa mengatur izin sinyal tab/ketik kapan saja di pengaturan consent.",
			}
	case containsAnyCoachPhrase(normalized, []string{"prakiraan burnout", "cara kerja forecast", "forecast", "prediksi burnout"}):
		return "Prakiraan Risiko Burnout (Forecast) di Mindscape memproyeksikan tren risiko kelelahan 7 hari ke depan secara statistik dari riwayat skor harianmu, menampilkan level risiko (rendah/sedang/tinggi), arah tren, dan puncaknya. Ini bahan antisipasi dini, bukan prediksi pasti maupun alat diagnosis medis.",
			[]string{
				"Tanyakan 'Berapa risiko burnout saya minggu ini?' untuk melihat proyeksimu.",
				"Gunakan sinyal tren naik untuk menjadwalkan istirahat lebih awal.",
			}
	case containsAnyCoachPhrase(normalized, []string{"laporan mingguan", "refleksi mingguan", "weekly report", "ringkasan mingguan"}):
		return "Laporan Refleksi Mingguan Mindscape merangkum 7 hari terakhir: tren stres/fokus, rata-rata tidur/mood, serta refleksi singkat berbasis data agregat. Laporan ini membantu melihat pola, bukan untuk diagnosis. Jika data belum cukup, laporan akan menunggu sampai riwayat harian terbentuk.",
			[]string{
				"Tanyakan 'Bagaimana rata-rata fokus dan stres minggu ini?' untuk ringkasan cepat.",
				"Isi check-in harian agar laporan mingguanmu makin lengkap.",
			}
	case containsAnyCoachPhrase(normalized, []string{"check in", "check-in", "checkin", "cara isi mood", "isi tidur"}):
		return "Check-in harian di Mindscape adalah catatan singkat kondisi harianmu (mis. mood, durasi tidur, dan kondisi lain yang kamu pilih). Data ini dipakai untuk menghitung ringkasan stres/fokus, baseline, dan tren mingguan. Kamu bisa mengatur consent-nya kapan saja, dan isi catatan tidak dikirim ke AI Coach.",
			[]string{
				"Isi check-in rutin setiap hari agar baseline dan trenmu lebih akurat.",
				"Tanyakan ringkasan mood atau tidurmu setelah check-in tersimpan.",
			}
	case containsAnyCoachPhrase(normalized, []string{
		"privasi", "consent", "konsen", "hapus data", "hapus akun", "data saya aman", "dataku aman",
		"data apa yang disimpan", "data apa yang dikumpulkan", "data apa yang diambil", "data apa yang dicatat",
		"catatan saya disimpan", "catatan check in disimpan", "nama saya disimpan", "email saya disimpan",
		"bagaimana data saya dilindungi", "data pribadi",
	}):
		return "Di Mindscape, privasimu dikendalikan penuh lewat consent per sinyal. AI Coach hanya menerima ringkasan angka agregat—nama, email, catatan tertulis check-in, URL, dan isi ketikan tidak pernah dikirim ke LLM. Mindscape bukan alat diagnosis medis, dan kamu bisa mencabut consent atau menghapus seluruh akun serta data secara permanen kapan saja di Pusat Privasi.",
			[]string{
				"Buka menu Consent/Pusat Privasi untuk mengatur sinyal data yang diizinkan.",
				"Tanyakan ringkasan data agregat yang tersedia untukmu hari ini.",
			}
	case containsAnyCoachPhrase(normalized, []string{"dashboard", "ringkasan harian", "insight harian", "cara baca", "cara pakai", "cara menggunakan", "mulai pakai"}):
		return "Untuk mulai pakai Mindscape: lakukan check-in harian, aktifkan Focus Room/pelacakan waktu (sesuai consent), lalu lihat ringkasan harian di dashboard (skor stres/fokus, tren, kondisi). Dari sana kamu bisa cek Focus DNA, forecast burnout 7 hari, Recharge Quest, laporan mingguan, dan tanya Mindscape Coach. Semua berbasis data agregat, bukan diagnosis.",
			[]string{
				"Tanyakan 'Ringkasan dataku hari ini bagaimana?' untuk mulai dari data yang ada.",
				"Atur consent dulu bila ingin Mindscape membaca sinyal tertentu.",
			}
	case containsAnyCoachPhrase(normalized, []string{"safety", "kanal bantuan", "bantuan darurat", "krisis"}):
		return "Fitur Safety/Kanal Bantuan di Mindscape adalah jalur dukungan aman saat kamu butuh bantuan. Jika terdeteksi sinyal krisis, Mindscape akan memprioritaskan tampilan kanal bantuan dan membatasi respons AI agar tetap aman. Ini bukan layanan darurat; jika ada bahaya langsung segera hubungi layanan darurat setempat atau orang tepercaya.",
			[]string{
				"Buka menu Safety/Kanal Bantuan di aplikasi bila kamu butuh dukungan sekarang.",
				"Kamu juga bisa cerita kondisi mental/fisikmu untuk dapat langkah aman yang praktis.",
			}
	case containsAnyCoachPhrase(normalized, []string{
		"kenapa data kosong", "kenapa dataku kosong", "data belum ada", "data tidak muncul", "dataku tidak muncul",
		"kenapa tidak ada data", "kenapa skor kosong", "kenapa skor tidak muncul", "belum ada ringkasan",
	}):
		return "Data Mindscape muncul kalau sinyalnya sudah tercatat dan diizinkan consent-nya. Untuk ringkasan/skor harian, isi check-in (mood/tidur). Untuk waktu aktif/pindah tab/fokus nyata, jalankan Focus Room atau pelacakan waktu aktif agar heartbeat terkirim. Untuk Focus DNA perlu beberapa hari data Focus Room, dan untuk tren/rekor/baseline perlu riwayat beberapa hari. Aku hanya menampilkan data yang benar-benar ada, jadi tidak akan mengarang angka.",
			[]string{
				"Cek Consent/Pusat Privasi lalu aktifkan sinyal yang ingin kamu pakai.",
				"Tanyakan 'Berapa waktu aktifku sekarang?' setelah kamu mulai sesi fokus.",
			}
	case containsAnyCoachPhrase(normalized, []string{
		"data apa saja", "data apa saja di aplikasi ini", "data apa saja di mindscape", "apa saja data di mindscape",
		"bisa tanya apa saja", "bisa jawab apa saja", "kamu bisa jawab apa", "kamu konsultan apa",
	}):
		return "Aku bisa menjawab dua hal utama: (1) konsultasi aplikasi Mindscape—fitur, cara kerja, privasi/consent, dan cara baca data; (2) konsultasi data pribadimu yang sudah ada di aplikasi—waktu aktif/fokus, sesi & pindah tab, skor stres/fokus, tidur, mood, jam produktif/rawan, jam emas/lesu Focus DNA, prakiraan burnout 7 hari, quest, ringkasan harian, tren mingguan, serta rekor tertinggi/terendah/kemarin (sesuai data yang tersedia). Aku juga bisa memberi saran praktis aman untuk kesehatan mental dan kesehatan tubuh/fisik harian. Aku tidak mendiagnosis dan tidak mengarang data.",
			[]string{
				"Contoh: 'Berapa waktu aktifku sekarang?' atau 'Data tertinggiku kapan?'.",
				"Contoh: 'Jelaskan Focus DNA' atau 'Aku susah tidur, apa yang bisa kulakukan?'.",
			}
	default:
		return buildCoachScopeResponse(coachIntentAppInfo)
	}
}

// buildCoachScopeResponse mengembalikan balasan deterministik yang akurat
// untuk pertanyaan tentang aplikasi, pesan asbun/tidak jelas, atau pertanyaan
// di luar cakupan. Dipakai sebelum LLM (tanpa panggilan jaringan) dan saat LLM
// menandai pesan off_topic.
func buildCoachScopeResponse(intent coachIntent) (string, []string) {
	if intent == coachIntentAppInfo {
		return "Aku Mindscape Coach, konsultan di dalam aplikasi Mindscape. Aku bisa bantu menjelaskan fitur/cara pakai Mindscape (check-in, Focus Room, Focus DNA/jam emas, forecast burnout 7 hari, Recharge Quest, laporan mingguan, consent/privasi, safety) dan juga menjawab pertanyaan dari data yang sudah kamu miliki (mis. waktu aktif, skor stres/fokus, tidur, mood, quest, jam produktif, riwayat tertinggi/terendah). Selain itu aku bisa kasih saran praktis aman untuk kesehatan mental dan kesehatan tubuh harian (stres, cemas, fokus, tidur, lelah, kebiasaan sehat). Mindscape bukan alat diagnosis medis atau layanan darurat.",
			[]string{
				"Contoh: 'Berapa waktu aktifku hari ini?' atau 'Jelaskan jam emasku'.",
				"Contoh: 'Aku capek dan susah fokus, sebaiknya gimana?'",
			}
	}
	if intent == coachIntentNonsense {
		return "Pesanmu belum terlalu jelas. Aku Mindscape Coach—konsultan aplikasi Mindscape sekaligus pendamping kesehatan mental dan kesehatan tubuh harian. Tulis pertanyaan atau keluhanmu dengan singkat ya, dan aku akan jawab pakai data yang tersedia bila relevan.",
			[]string{
				"Contoh: 'Berapa lama waktu aktifku sekarang?' atau 'Ringkasan dataku hari ini'.",
				"Contoh: 'Aku susah bangun pagi, harus gimana?' atau 'Cara pakai Focus Room'.",
			}
	}
	return "Maaf, itu di luar cakupan Mindscape Coach. Aku fokus sebagai konsultan Mindscape (fitur, cara kerja, privasi, dan data kamu di aplikasi) serta konsultan kesehatan mental dan kesehatan tubuh/fisik harian (stres, cemas, fokus, suasana hati, tidur, lelah, kebiasaan sehat, olahraga ringan). Coba kirim pertanyaan terkait itu ya.",
		[]string{
			"Tanyakan data/fitur Mindscape-mu (waktu aktif, skor stres, jam emas, forecast, quest).",
			"Ceritakan keluhan mental/fisikmu agar aku beri langkah aman yang praktis.",
		}
}
