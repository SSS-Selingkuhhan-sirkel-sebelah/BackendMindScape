package services

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// Jenis tiket jawaban Coach. Tiket diterbitkan deterministik (tanpa jaringan)
// dan menjadi batas cakupan untuk LLM.
const (
	coachTicketKindAppInfo        = "app_info"
	coachTicketKindGreeting       = "greeting"
	coachTicketKindWellbeing      = "wellbeing"
	coachTicketKindDataQuery      = "data_query"
	coachTicketKindRecommendation = "recommendation"
	coachTicketKindOffTopic       = "off_topic"
	coachTicketKindNonsense       = "nonsense"

	// Template deterministik tambahan selain template app_info/off_topic/nonsense.
	coachTemplateDataUnavailable    = "data_unavailable"
	coachTemplateRecommendationOut  = "recommendation_out_of_ticket"
	coachTicketReasonLLMOutOfTicket = "llm_out_of_ticket"
	coachTicketReasonUngrounded     = "ungrounded"
	coachTicketReasonInScope        = "in_scope"
	coachTicketReasonFallback       = "fallback"
	coachTicketReasonCrisis         = "crisis"
	coachHandledByLLM               = "llm"
	coachHandledByTemplate          = "template"
	coachTicketStatusOK             = "ok"
	coachTicketStatusOutOfTicket    = "out_of_ticket"
)

// Domain data yang boleh dipakai Coach.
const (
	coachDomainApp      = "app"
	coachDomainFocus    = "focus"
	coachDomainCheckin  = "checkin"
	coachDomainActivity = "activity"
	coachDomainFocusDNA = "focus_dna"
	coachDomainForecast = "forecast"
	coachDomainQuest    = "quest"
	coachDomainSafety   = "safety"
)

// coachTicket adalah "tiket" yang diterbitkan untuk satu pesan chat. Isinya
// menentukan domain, field ringkasan yang boleh dikirim ke LLM, dan apakah
// jawaban wajib berbasis data.
type coachTicket struct {
	Kind          string   `json:"kind"`
	Domains       []string `json:"domains"`
	NeedsData     bool     `json:"needs_data"`
	DataAvailable bool     `json:"data_available"`
	MissingData   []string `json:"missing_data,omitempty"`

	// DataKeys menentukan field ringkasan yang boleh dipakai LLM.
	DataKeys []string `json:"-"`
	// TemplateKey terisi bila tiket harus dijawab template deterministik.
	TemplateKey string `json:"-"`
	// RequiredDomains adalah domain metrik yang ditanyakan eksplisit; bila
	// semuanya belum punya data, LLM tidak dipanggil.
	RequiredDomains []string `json:"-"`
}

// templateOnly melaporkan apakah tiket harus dijawab template tanpa LLM.
func (t coachTicket) templateOnly() bool {
	return t.TemplateKey != ""
}

func (t coachTicket) wantsDomain(domain string) bool {
	for _, item := range t.Domains {
		if item == domain {
			return true
		}
	}
	return false
}

// coachGreetingExact memuat sapaan/penutup utuh. Pesan yang hanya sapaan
// dijawab template tanpa memanggil LLM.
var coachGreetingExact = map[string]struct{}{
	"halo": {}, "halo juga": {}, "hai": {}, "hi": {}, "hello": {}, "hey": {},
	"pagi": {}, "selamat pagi": {}, "siang": {}, "selamat siang": {},
	"sore": {}, "selamat sore": {}, "malam": {}, "selamat malam": {},
	"makasih": {}, "makasih ya": {}, "terima kasih": {}, "terima kasih banyak": {},
	"thanks": {}, "thank you": {}, "thanks ya": {}, "oke makasih": {},
	"oke terima kasih": {}, "sip makasih": {}, "sampai jumpa": {},
	"selamat tinggal": {}, "bye": {}, "dadah": {},
}

// coachExplicitDataQueryPhrases menandai pertanyaan data tanpa perlu kata
// tanya (mis. "ringkasan saya", "skor saya").
var coachExplicitDataQueryPhrases = []string{
	"data saya", "dataku", "data ku", "ringkasan", "skor", "statistik",
	"laporan", "prakiraan", "forecast", "prediksi",
}

// coachDataReferencePhrases menandai permintaan yang merujuk data pengguna
// (mis. "rekomendasi berdasarkan data saya").
var coachDataReferencePhrases = []string{
	"berdasarkan data", "menurut data", "dari data", "sesuai data",
	"berdasarkan ringkasan", "dari ringkasan",
}

// coachMetricDomainPhrases memetakan frasa metrik aplikasi ke domainnya.
// Frasa ini hanya memicu tiket data bila pesan berbentuk pertanyaan/permintaan.
var coachMetricDomainPhrases = []struct {
	domain  string
	phrases []string
}{
	{coachDomainActivity, []string{
		"waktu aktif", "waktu aktifku", "waktu fokus", "waktu buka",
		"jam produktif", "jam produktifku", "jam paling produktif", "jam rawan",
		"jam rawanku", "rawan gangguan", "pindah tab", "rekor sesi",
		"sesi aktivitas", "pola aktivitas", "aktivitas hari ini",
		"fokus nyata", "target hari ini", "progres", "progress", "timer",
	}},
	{coachDomainFocusDNA, []string{
		"jam emas", "jam emasku", "jam lesu", "focus dna", "jam terbaik",
		"jadwal optimal", "jam belajar", "jam fokus",
	}},
	{coachDomainFocus, []string{
		"skor stres", "skor fokus", "skor saya", "pola fokus", "baseline",
		"anomali", "ringkasan hari ini", "ringkasan saya",
	}},
	{coachDomainCheckin, []string{
		"mood saya", "moodku", "suasana hati saya", "jam tidur", "tidur saya",
		"tidurku", "kualitas tidur", "check in saya", "checkin saya",
		"berapa jam tidur",
	}},
	{coachDomainForecast, []string{
		"risiko burnout", "risiko burnoutku", "prakiraan burnout",
		"prediksi burnout", "risiko saya",
	}},
	{coachDomainQuest, []string{
		"quest", "daftar quest", "quest hari ini", "misi hari ini",
		"tantangan hari ini",
	}},
}

// coachQueryShapePhrases menandai bentuk pertanyaan/permintaan. Dipakai agar
// pernyataan seperti "aku ingin meningkatkan waktu aktif" tidak dianggap
// pertanyaan data.
var coachQueryShapePhrases = []string{
	"berapa", "apa", "apakah", "bagaimana", "gimana", "kapan", "mana",
	"tolong", "tampilkan", "tunjukkan", "lihat", "cek", "kasih tahu",
	"jelaskan", "info",
}

// coachDomainKeywordTerms mendeteksi domain untuk memilih field ringkasan
// yang boleh dipakai LLM (tidak memicu gerbang data).
var coachDomainKeywordTerms = []struct {
	domain string
	terms  []string
}{
	{coachDomainActivity, []string{
		"waktu aktif", "aktivitas", "jam produktif", "jam paling produktif",
		"jam rawan", "rawan gangguan", "pindah tab", "tab", "waktu fokus",
		"waktu buka", "rekor sesi", "sesi hari ini", "sesi aktivitas",
		"pola aktivitas", "target", "progres", "progress", "timer", "fokus nyata",
	}},
	{coachDomainFocusDNA, []string{
		"jam emas", "jam lesu", "focus dna", "jam terbaik", "jadwal optimal",
		"jam belajar", "jam fokus",
	}},
	{coachDomainFocus, []string{
		"skor stres", "skor fokus", "skor saya", "stres", "stresku", "fokus",
		"fokusku", "baseline", "anomali", "ringkasan", "insight", "dashboard",
		"beban",
	}},
	{coachDomainCheckin, []string{
		"mood", "moodku", "suasana hati", "tidur", "tidurku", "check in",
		"checkin", "energi", "catatan",
	}},
	{coachDomainForecast, []string{
		"burnout", "risiko", "prakiraan", "forecast", "prediksi", "minggu depan",
	}},
	{coachDomainQuest, []string{
		"quest", "misi", "tantangan",
	}},
}

// coachRecommendationTerms menandai permintaan rekomendasi/saran.
var coachRecommendationTerms = []string{
	"rekomendasi", "rekomendasiin", "rekomen", "saran", "sarankan", "saranin",
	"kasih saran", "minta saran", "tips", "apa yang harus",
	"apa yang bisa aku coba", "langkah kecil", "gimana cara", "bagaimana cara",
	"cara agar", "cara supaya", "bantu aku", "bantu saya",
}

// coachOutOfTicketRecommendationObjects adalah objek rekomendasi yang berada
// di luar tiket Coach: tidak ada datanya di Mindscape dan bukan ranah kesehatan
// mental/tubuh.
var coachOutOfTicketRecommendationObjects = []string{
	"film", "lagu", "lirik", "buku", "novel", "game", "anime", "drakor", "serial",
	"puisi", "pantun", "cerpen", "cerita", "lelucon", "tebak tebakan",
	"tempat makan", "restoran", "kafe", "cafe", "wisata", "liburan", "hotel",
	"investasi", "saham", "kripto", "crypto", "bitcoin", "produk", "hp",
	"laptop", "baju", "sepatu", "skincare", "obat", "suplemen", "vitamin",
	"diet", "menu", "resep", "masakan", "jurusan", "kampus", "kuliah",
	"karier", "karir", "lowongan", "pekerjaan", "pacaran", "pacar", "jodoh",
	"partai", "calon", "aplikasi lain",
}

// coachDomainLabels dipakai pada template data_unavailable.
var coachDomainLabels = map[string]string{
	coachDomainActivity: "aktivitas web",
	coachDomainFocusDNA: "Focus DNA (jam emas/lesu)",
	coachDomainFocus:    "ringkasan fokus & stres",
	coachDomainCheckin:  "check-in harian (mood/tidur)",
	coachDomainForecast: "prakiraan risiko burnout",
	coachDomainQuest:    "quest hari ini",
	coachDomainSafety:   "kanal bantuan",
	coachDomainApp:      "aplikasi",
}

// coachDomainHints memberi langkah agar data domain terisi.
var coachDomainHints = map[string]string{
	coachDomainActivity: "Jalankan timer waktu aktif dan biarkan heartbeat terkirim beberapa saat agar datanya terisi.",
	coachDomainFocusDNA: "Kumpulkan data Focus Room beberapa hari agar jam emas dan jam lesu terbaca.",
	coachDomainFocus:    "Isi check-in harian dan aktifkan Focus Room agar ringkasan fokus dan stres terbaca.",
	coachDomainCheckin:  "Isi check-in harian (mood, tidur) agar ringkasannya tersedia.",
	coachDomainForecast: "Isi check-in beberapa hari agar prakiraan risiko burnout tersedia.",
	coachDomainQuest:    "Buka Recharge Quest hari ini untuk melihat misi yang tersedia.",
}

// coachDomainDataKeys memetakan domain ke field ringkasan yang boleh dipakai.
var coachDomainDataKeys = map[string][]string{
	coachDomainFocus: {
		"stress_score", "focus_score", "deviation_sigma", "deviation",
		"top_factors", "conditions",
	},
	coachDomainCheckin: {"mood_avg", "sleep_hours"},
	coachDomainActivity: {
		"active_minutes", "focus_minutes", "target_minutes", "progress_percent",
		"target_reached", "sessions_today", "tab_switch_count",
		"longest_focus_minutes",
	},
	coachDomainFocusDNA: {"golden_hours", "peak_distraction", "optimal_focus_minutes"},
	coachDomainForecast: {
		"forecast_risk", "forecast_peak_risk", "forecast_direction",
		"forecast_risk_level",
	},
	coachDomainQuest: {"quests_done", "quests_total", "quests_today"},
}

// issueCoachTicket menerbitkan tiket deterministik untuk satu pesan. Pesan
// krisis ditangani lebih dulu di Chat dan tidak melewati fungsi ini.
func issueCoachTicket(message string) coachTicket {
	switch classifyCoachMessage(message) {
	case coachIntentAppInfo:
		return coachTicket{
			Kind:        coachTicketKindAppInfo,
			Domains:     []string{coachDomainApp},
			TemplateKey: coachTicketKindAppInfo,
		}
	case coachIntentOffTopic:
		return coachTicket{
			Kind:        coachTicketKindOffTopic,
			Domains:     []string{},
			TemplateKey: coachTicketKindOffTopic,
		}
	case coachIntentNonsense:
		return coachTicket{
			Kind:        coachTicketKindNonsense,
			Domains:     []string{},
			TemplateKey: coachTicketKindNonsense,
		}
	}

	normalized := normalizeCrisisText(message)
	if _, ok := coachGreetingExact[normalized]; ok {
		return coachTicket{
			Kind:        coachTicketKindGreeting,
			Domains:     []string{},
			TemplateKey: coachTicketKindGreeting,
		}
	}

	domains := coachDetectDomains(normalized)
	required := coachDetectMetricDomains(normalized)
	recommendation := containsAnyCoachPhrase(normalized, coachRecommendationTerms)

	if recommendation && containsAnyCoachPhrase(normalized, coachOutOfTicketRecommendationObjects) {
		return coachTicket{
			Kind:            coachTicketKindRecommendation,
			Domains:         domains,
			RequiredDomains: required,
			TemplateKey:     coachTemplateRecommendationOut,
		}
	}

	explicitData := containsAnyCoachPhrase(normalized, coachExplicitDataQueryPhrases)
	referencesData := containsAnyCoachPhrase(normalized, coachDataReferencePhrases)
	queryShape := coachHasQueryShape(normalized, message)
	needsData := explicitData || referencesData || (len(required) > 0 && queryShape)

	kind := coachTicketKindWellbeing
	switch {
	case recommendation:
		kind = coachTicketKindRecommendation
	case needsData:
		kind = coachTicketKindDataQuery
	}

	if domains == nil {
		domains = []string{}
	}
	if required == nil {
		required = []string{}
	}
	return coachTicket{
		Kind:            kind,
		Domains:         domains,
		DataKeys:        coachDataKeysForDomains(domains),
		NeedsData:       needsData,
		RequiredDomains: required,
	}
}

func coachHasQueryShape(normalized, raw string) bool {
	if strings.Contains(raw, "?") {
		return true
	}
	return containsAnyCoachPhrase(normalized, coachQueryShapePhrases)
}

func coachDetectDomains(normalized string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, 3)
	for _, group := range coachDomainKeywordTerms {
		if !containsAnyCoachPhrase(normalized, group.terms) {
			continue
		}
		if seen[group.domain] {
			continue
		}
		seen[group.domain] = true
		out = append(out, group.domain)
	}
	return out
}

func coachDetectMetricDomains(normalized string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, 3)
	for _, group := range coachMetricDomainPhrases {
		if !containsAnyCoachPhrase(normalized, group.phrases) {
			continue
		}
		if seen[group.domain] {
			continue
		}
		seen[group.domain] = true
		out = append(out, group.domain)
	}
	return out
}

func coachDataKeysForDomains(domains []string) []string {
	if len(domains) == 0 {
		domains = []string{coachDomainFocus, coachDomainCheckin}
	}
	seen := map[string]bool{}
	out := make([]string, 0, 8)
	for _, domain := range domains {
		for _, key := range coachDomainDataKeys[domain] {
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, key)
		}
	}
	return out
}

// coachRequiredDomains mengembalikan domain yang wajib punya data agar LLM
// boleh dipanggil. Pertanyaan data umum tanpa domain memakai domain inti.
func coachRequiredDomains(ticket coachTicket) []string {
	if len(ticket.RequiredDomains) > 0 {
		return ticket.RequiredDomains
	}
	if ticket.NeedsData {
		return []string{coachDomainFocus, coachDomainCheckin}
	}
	return nil
}

// coachDomainHasData melaporkan apakah domain punya data yang bisa dirujuk.
func coachDomainHasData(domain string, summary CoachInputSummary) bool {
	switch domain {
	case coachDomainFocus:
		return summary.StressScore != nil || summary.FocusScore != nil
	case coachDomainCheckin:
		return summary.MoodAvg != nil || summary.SleepHours != nil
	case coachDomainActivity:
		return summary.ActiveMinutes != nil && *summary.ActiveMinutes > 0
	case coachDomainFocusDNA:
		return len(summary.GoldenHours) > 0
	case coachDomainForecast:
		return summary.ForecastRisk != nil
	case coachDomainQuest:
		return summary.QuestsTotal != nil && *summary.QuestsTotal > 0
	case coachDomainApp, coachDomainSafety:
		return true
	default:
		return false
	}
}

func coachMissingTicketDomains(ticket coachTicket, summary CoachInputSummary) []string {
	required := coachRequiredDomains(ticket)
	missing := make([]string, 0, len(required))
	for _, domain := range required {
		if !coachDomainHasData(domain, summary) {
			missing = append(missing, domain)
		}
	}
	return missing
}

// evaluateCoachTicket mengisi status ketersediaan data pada tiket. Tiket
// dinyatakan tidak tersedia bila semua domain yang wajib punya data kosong.
func evaluateCoachTicket(ticket coachTicket, summary CoachInputSummary) coachTicket {
	if ticket.Kind == coachTicketKindAppInfo || ticket.Kind == coachTicketKindGreeting ||
		ticket.Kind == coachTicketKindOffTopic || ticket.Kind == coachTicketKindNonsense {
		ticket.DataAvailable = true
		return ticket
	}
	required := coachRequiredDomains(ticket)
	missing := coachMissingTicketDomains(ticket, summary)
	ticket.MissingData = missing
	ticket.DataAvailable = len(required) == 0 || len(missing) < len(required)
	return ticket
}

// filterSummaryForTicket menyalin hanya field ringkasan yang diizinkan tiket.
// Metadata tanggal & status baseline selalu ikut karena bukan data sensitif.
func filterSummaryForTicket(summary CoachInputSummary, ticket coachTicket) CoachInputSummary {
	allowed := make(map[string]bool, len(ticket.DataKeys)+3)
	allowed["date"] = true
	allowed["baseline_ready"] = true
	allowed["data_days"] = true
	for _, key := range ticket.DataKeys {
		allowed[key] = true
	}

	out := CoachInputSummary{
		Date:          summary.Date,
		BaselineReady: summary.BaselineReady,
		DataDays:      summary.DataDays,
		TopFactors:    []string{},
		Conditions:    []string{},
	}
	if allowed["stress_score"] {
		out.StressScore = summary.StressScore
	}
	if allowed["focus_score"] {
		out.FocusScore = summary.FocusScore
	}
	if allowed["mood_avg"] {
		out.MoodAvg = summary.MoodAvg
	}
	if allowed["deviation_sigma"] {
		out.DeviationSigma = summary.DeviationSigma
	}
	if allowed["deviation"] {
		out.Deviation = summary.Deviation
	}
	if allowed["top_factors"] && summary.TopFactors != nil {
		out.TopFactors = summary.TopFactors
	}
	if allowed["conditions"] && summary.Conditions != nil {
		out.Conditions = summary.Conditions
	}
	if allowed["sleep_hours"] {
		out.SleepHours = summary.SleepHours
	}
	if allowed["forecast_risk"] {
		out.ForecastRisk = summary.ForecastRisk
	}
	if allowed["forecast_peak_risk"] {
		out.ForecastPeakRisk = summary.ForecastPeakRisk
	}
	if allowed["forecast_direction"] {
		out.ForecastDirection = summary.ForecastDirection
	}
	if allowed["forecast_risk_level"] {
		out.ForecastRiskLevel = summary.ForecastRiskLevel
	}
	if allowed["golden_hours"] {
		out.GoldenHours = summary.GoldenHours
	}
	if allowed["peak_distraction"] {
		out.PeakDistraction = summary.PeakDistraction
	}
	if allowed["optimal_focus_minutes"] {
		out.OptimalFocusMinutes = summary.OptimalFocusMinutes
	}
	if allowed["active_minutes"] {
		out.ActiveMinutes = summary.ActiveMinutes
	}
	if allowed["focus_minutes"] {
		out.FocusMinutes = summary.FocusMinutes
	}
	if allowed["target_minutes"] {
		out.TargetMinutes = summary.TargetMinutes
	}
	if allowed["progress_percent"] {
		out.ProgressPercent = summary.ProgressPercent
	}
	if allowed["target_reached"] {
		out.TargetReached = summary.TargetReached
	}
	if allowed["sessions_today"] {
		out.SessionsToday = summary.SessionsToday
	}
	if allowed["tab_switch_count"] {
		out.TabSwitchCount = summary.TabSwitchCount
	}
	if allowed["longest_focus_minutes"] {
		out.LongestFocusMinutes = summary.LongestFocusMinutes
	}
	if allowed["quests_done"] {
		out.QuestsDone = summary.QuestsDone
	}
	if allowed["quests_total"] {
		out.QuestsTotal = summary.QuestsTotal
	}
	if allowed["quests_today"] {
		out.QuestsToday = summary.QuestsToday
	}
	return out
}

// buildCoachTicketTemplate menjawab tiket yang memang harus memakai template
// deterministik (tanpa LLM).
func buildCoachTicketTemplate(ticket coachTicket) (string, []string) {
	switch ticket.TemplateKey {
	case coachTicketKindAppInfo:
		return buildCoachScopeResponse(coachIntentAppInfo)
	case coachTicketKindOffTopic:
		return buildCoachScopeResponse(coachIntentOffTopic)
	case coachTicketKindNonsense:
		return buildCoachScopeResponse(coachIntentNonsense)
	case coachTicketKindGreeting:
		return "Halo! Aku Mindscape Coach—siap bantu singkat seputar aplikasi Mindscape, kesehatan mental (stres, fokus, emosi), kesehatan tubuh (tidur, lelah, peregangan), dan ringkasan data Mindscape-mu. Tanyakan apa yang sedang kamu rasakan atau ingin kamu lihat.",
			[]string{
				"Tanyakan ringkasan waktu aktif atau fokusmu hari ini.",
				"Ceritakan keluhan singkat yang sedang kamu rasakan.",
			}
	case coachTemplateRecommendationOut:
		return "Maaf, rekomendasi itu di luar data yang ada di Mindscape. Aku hanya bisa memberi saran seputar kesehatan mental, kesehatan tubuh, dan pola dari ringkasan data Mindscape-mu (stres, fokus, tidur, waktu aktif, quest), bukan topik di luar itu.",
			[]string{
				"Tanyakan saran seputar fokus, tidur, atau pengelolaan stres.",
				"Tanyakan ringkasan data Mindscape-mu yang bisa jadi dasar saran.",
			}
	}
	return buildCoachScopeResponse(coachIntentOffTopic)
}

// buildCoachDataUnavailableResponse menjawab pertanyaan data saat datanya
// belum tersedia, tanpa memanggil LLM dan tanpa mengarang angka.
func buildCoachDataUnavailableResponse(missing []string) (string, []string) {
	labels := make([]string, 0, len(missing))
	hint := ""
	for _, domain := range missing {
		label := coachDomainLabels[domain]
		if label == "" {
			label = domain
		}
		labels = append(labels, label)
		if hint == "" {
			hint = coachDomainHints[domain]
		}
	}
	if len(labels) == 0 {
		labels = []string{"yang cukup"}
	}
	reply := fmt.Sprintf("Aku belum punya data %s yang cukup untuk menjawab itu, jadi aku tidak akan mengarang angka.", strings.Join(labels, ", "))
	if hint != "" {
		reply += " " + hint
	}
	saran := []string{
		"Tanyakan hal lain seputar stres, fokus, atau tidurmu.",
		"Isi data Mindscape-mu dulu agar aku bisa merujuk angkanya.",
	}
	return reply, saran
}

// Grounding check angka: untuk tiket yang wajib berbasis data, angka di
// balasan LLM harus berasal dari ringkasan yang dikirim (atau bilangan saran
// kecil yang wajar seperti "5 menit"). Persentase dan desimal wajib grounded.

var coachNumberPattern = regexp.MustCompile(`\d+(?:[.,]\d+)?`)

var coachAdviceUnits = map[string]bool{
	"menit": true, "jam": true, "detik": true, "hari": true, "minggu": true,
	"kali": true, "blok": true, "kalimat": true, "kata": true, "langkah": true,
	"tarikan": true, "gelas": true, "porsi": true, "putaran": true, "poin": true,
}

func coachAllowedNumbers(summary CoachInputSummary) map[string]bool {
	allowed := map[string]bool{
		"0": true, "7": true, "24": true, "60": true, "100": true,
	}
	raw, err := json.Marshal(summary)
	if err != nil {
		return allowed
	}
	var decoded any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return allowed
	}
	collectCoachNumbers(decoded, allowed)
	return allowed
}

func collectCoachNumbers(value any, out map[string]bool) {
	switch typed := value.(type) {
	case float64:
		addCoachNumberVariants(out, typed)
	case []any:
		for _, item := range typed {
			collectCoachNumbers(item, out)
		}
	case map[string]any:
		for _, item := range typed {
			collectCoachNumbers(item, out)
		}
	}
}

func addCoachNumberVariants(out map[string]bool, value float64) {
	candidates := []float64{value}
	if rounded1 := math.Round(value*10) / 10; rounded1 != value {
		candidates = append(candidates, rounded1)
	}
	candidates = append(candidates, math.Round(value))
	for _, candidate := range candidates {
		text := strconv.FormatFloat(candidate, 'f', -1, 64)
		out[text] = true
		out[strings.ReplaceAll(text, ".", ",")] = true
	}
}

func coachReplyGrounded(reply string, saran []string, summary CoachInputSummary) bool {
	allowed := coachAllowedNumbers(summary)
	if !coachTextGrounded(reply, allowed) {
		return false
	}
	for _, item := range saran {
		if !coachTextGrounded(item, allowed) {
			return false
		}
	}
	return true
}

func coachTextGrounded(text string, allowed map[string]bool) bool {
	matches := coachNumberPattern.FindAllStringIndex(text, -1)
	for _, match := range matches {
		token := text[match[0]:match[1]]
		normalized := strings.ReplaceAll(token, ",", ".")
		if allowed[token] || allowed[normalized] {
			continue
		}
		rest := strings.TrimLeft(text[match[1]:], " ")
		if strings.HasPrefix(rest, "%") {
			return false
		}
		// Pola seperti "4-7-8" adalah urutan/langkah, bukan metrik data.
		if strings.HasPrefix(rest, "-") && len(rest) > 1 && rest[1] >= '0' && rest[1] <= '9' {
			continue
		}
		nextWord := leadingWord(rest)
		if !strings.ContainsAny(token, ".,") {
			if value, err := strconv.Atoi(token); err == nil && value <= 180 && coachAdviceUnits[nextWord] {
				continue
			}
		}
		return false
	}
	return true
}

func leadingWord(text string) string {
	lower := strings.ToLower(text)
	end := 0
	for end < len(lower) {
		ch := lower[end]
		if ch < 'a' || ch > 'z' {
			break
		}
		end++
	}
	return lower[:end]
}
