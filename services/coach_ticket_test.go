package services

import (
	"strings"
	"testing"
)

func ticketHasDomain(ticket coachTicket, domain string) bool {
	for _, item := range ticket.Domains {
		if item == domain {
			return true
		}
	}
	return false
}

func TestIssueCoachTicketCorpus(t *testing.T) {
	cases := []struct {
		message    string
		wantKind   string
		wantTmpl   string
		wantNeed   bool
		wantDomain string
	}{
		{message: "halo", wantKind: coachTicketKindGreeting, wantTmpl: coachTicketKindGreeting},
		{message: "Terima kasih banyak", wantKind: coachTicketKindGreeting, wantTmpl: coachTicketKindGreeting},
		{message: "Apa tujuan aplikasi ini dibuat?", wantKind: coachTicketKindAppInfo, wantTmpl: coachTicketKindAppInfo},
		{message: "Kapan Indonesia merdeka?", wantKind: coachTicketKindOffTopic, wantTmpl: coachTicketKindOffTopic},
		{message: "asdfghjkl", wantKind: coachTicketKindNonsense, wantTmpl: coachTicketKindNonsense},
		{message: "Rekomendasi film dong", wantKind: coachTicketKindOffTopic, wantTmpl: coachTicketKindOffTopic},
		{message: "Rekomendasi jurusan kuliah berdasarkan data saya", wantKind: coachTicketKindRecommendation, wantTmpl: coachTemplateRecommendationOut},
		{message: "Kasih rekomendasi skincare dong", wantKind: coachTicketKindRecommendation, wantTmpl: coachTemplateRecommendationOut},

		// Wellbeing umum: tidak wajib data, tidak dijawab template.
		{message: "Aku merasa fokusku menurun akhir-akhir ini.", wantKind: coachTicketKindWellbeing, wantDomain: coachDomainFocus},
		{message: "Aku sedih dan tidak bisa tidur.", wantKind: coachTicketKindWellbeing, wantDomain: coachDomainCheckin},
		{message: "Aku capek belajar matematika dan sulit fokus.", wantKind: coachTicketKindWellbeing},
		{message: "Aku ingin meningkatkan waktu aktif saya", wantKind: coachTicketKindWellbeing, wantDomain: coachDomainActivity},
		{message: "Rekomendasi cara tidur lebih nyaman", wantKind: coachTicketKindRecommendation, wantDomain: coachDomainCheckin},
		{message: "Tips biar tidur lebih nyenyak dan badan segar?", wantKind: coachTicketKindRecommendation, wantDomain: coachDomainCheckin},
		{message: "Boleh minta saran olahraga ringan?", wantKind: coachTicketKindRecommendation},
		{message: "Langkah kecil apa yang bisa aku coba?", wantKind: coachTicketKindRecommendation},

		// Pertanyaan data: wajib cek ketersediaan data.
		{message: "Berapa waktu aktif saya hari ini?", wantKind: coachTicketKindDataQuery, wantNeed: true, wantDomain: coachDomainActivity},
		{message: "Jam produktif saya jam berapa?", wantKind: coachTicketKindDataQuery, wantNeed: true, wantDomain: coachDomainActivity},
		{message: "Tampilkan jam rawan gangguan saya", wantKind: coachTicketKindDataQuery, wantNeed: true, wantDomain: coachDomainActivity},
		{message: "Bagaimana jam emas saya?", wantKind: coachTicketKindDataQuery, wantNeed: true, wantDomain: coachDomainFocusDNA},
		{message: "Berapa risiko burnout saya minggu ini?", wantKind: coachTicketKindDataQuery, wantNeed: true, wantDomain: coachDomainForecast},
		{message: "Apa quest hari ini?", wantKind: coachTicketKindDataQuery, wantNeed: true, wantDomain: coachDomainQuest},
		{message: "Berapa skor stres saya?", wantKind: coachTicketKindDataQuery, wantNeed: true, wantDomain: coachDomainFocus},
		{message: "Menurut data saya, apa yang harus aku lakukan?", wantKind: coachTicketKindRecommendation, wantNeed: true},
	}

	for _, tc := range cases {
		ticket := issueCoachTicket(tc.message)
		if ticket.Kind != tc.wantKind {
			t.Fatalf("issueCoachTicket(%q).Kind = %q, want %q", tc.message, ticket.Kind, tc.wantKind)
		}
		if ticket.TemplateKey != tc.wantTmpl {
			t.Fatalf("issueCoachTicket(%q).TemplateKey = %q, want %q", tc.message, ticket.TemplateKey, tc.wantTmpl)
		}
		if ticket.NeedsData != tc.wantNeed {
			t.Fatalf("issueCoachTicket(%q).NeedsData = %v, want %v", tc.message, ticket.NeedsData, tc.wantNeed)
		}
		if tc.wantDomain != "" && !ticketHasDomain(ticket, tc.wantDomain) {
			t.Fatalf("issueCoachTicket(%q).Domains = %v, want memuat %q", tc.message, ticket.Domains, tc.wantDomain)
		}
		if ticket.Domains == nil {
			t.Fatalf("issueCoachTicket(%q).Domains harus slice non-nil", tc.message)
		}
	}
}

func TestEvaluateCoachTicketDataAvailability(t *testing.T) {
	active := 45.0
	stress := 55.0
	sleep := 7.0

	noData := CoachInputSummary{TopFactors: []string{}, Conditions: []string{}}
	withActivity := CoachInputSummary{
		ActiveMinutes: &active,
		TopFactors:    []string{},
		Conditions:    []string{},
	}
	withCore := CoachInputSummary{
		StressScore: &stress,
		SleepHours:  &sleep,
		TopFactors:  []string{},
		Conditions:  []string{},
	}

	cases := []struct {
		name        string
		message     string
		summary     CoachInputSummary
		wantAvail   bool
		wantMissing string
	}{
		{"aktivitas tanpa data", "Berapa waktu aktif saya hari ini?", noData, false, coachDomainActivity},
		{"aktivitas dengan data", "Berapa waktu aktif saya hari ini?", withActivity, true, ""},
		{"jam emas tanpa data", "Bagaimana jam emas saya?", withActivity, false, coachDomainFocusDNA},
		{"quest tanpa data", "Apa quest hari ini?", withCore, false, coachDomainQuest},
		{"data umum tanpa data", "Tampilkan ringkasan data saya", noData, false, ""},
		{"data umum dengan data", "Tampilkan ringkasan data saya", withCore, true, ""},
		{"rekomendasi umum tanpa data", "Rekomendasi cara tidur lebih nyaman", noData, true, ""},
		{"rekomendasi berbasis data kosong", "Menurut data saya, apa yang harus aku lakukan?", noData, false, ""},
		{"rekomendasi berbasis data tersedia", "Menurut data saya, apa yang harus aku lakukan?", withCore, true, ""},
		{"app info selalu tersedia", "Apa tujuan aplikasi ini?", noData, true, ""},
	}
	for _, tc := range cases {
		ticket := evaluateCoachTicket(issueCoachTicket(tc.message), tc.summary)
		if ticket.DataAvailable != tc.wantAvail {
			t.Fatalf("%s: DataAvailable = %v, want %v (missing=%v)", tc.name, ticket.DataAvailable, tc.wantAvail, ticket.MissingData)
		}
		if tc.wantMissing != "" && !containsString(ticket.MissingData, tc.wantMissing) {
			t.Fatalf("%s: MissingData = %v, want memuat %q", tc.name, ticket.MissingData, tc.wantMissing)
		}
	}
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func TestFilterSummaryForTicket(t *testing.T) {
	active := 45.0
	stress := 55.0
	mood := 4.0
	summary := CoachInputSummary{
		Date:          "2026-12-16",
		StressScore:   &stress,
		MoodAvg:       &mood,
		ActiveMinutes: &active,
		TopFactors:    []string{"kurang_tidur"},
		Conditions:    []string{"fokus_drop"},
		DataDays:      10,
		BaselineReady: true,
	}

	activity := filterSummaryForTicket(summary, issueCoachTicket("Berapa waktu aktif saya hari ini?"))
	if activity.ActiveMinutes == nil || *activity.ActiveMinutes != 45 {
		t.Fatalf("activity active_minutes = %v, want 45", activity.ActiveMinutes)
	}
	if activity.StressScore != nil || activity.MoodAvg != nil {
		t.Fatalf("tiket activity tidak boleh membawa stres/mood: %+v", activity)
	}
	if len(activity.TopFactors) != 0 || len(activity.Conditions) != 0 {
		t.Fatalf("tiket activity tidak boleh membawa top_factors/conditions: %+v", activity)
	}
	if activity.Date != "2026-12-16" || !activity.BaselineReady || activity.DataDays != 10 {
		t.Fatalf("metadata tanggal/baseline harus tetap ada: %+v", activity)
	}

	appInfo := filterSummaryForTicket(summary, issueCoachTicket("Apa tujuan aplikasi ini?"))
	if appInfo.ActiveMinutes != nil || appInfo.StressScore != nil || appInfo.MoodAvg != nil {
		t.Fatalf("tiket app_info tidak boleh membawa data pribadi: %+v", appInfo)
	}
	if appInfo.Date != "2026-12-16" {
		t.Fatalf("tiket app_info harus tetap membawa tanggal: %+v", appInfo)
	}

	focus := filterSummaryForTicket(summary, issueCoachTicket("Aku merasa fokusku menurun akhir-akhir ini."))
	if focus.StressScore == nil || *focus.StressScore != 55 || focus.ActiveMinutes != nil {
		t.Fatalf("tiket fokus harus membawa stres saja: %+v", focus)
	}
}

func TestCoachReplyGrounded(t *testing.T) {
	active := 65.44
	sleep := 7.5
	stress := 60.0
	summary := CoachInputSummary{
		ActiveMinutes: &active,
		SleepHours:    &sleep,
		StressScore:   &stress,
		TopFactors:    []string{},
		Conditions:    []string{},
	}

	cases := []struct {
		name  string
		reply string
		saran []string
		want  bool
	}{
		{"angka dari ringkasan", "Waktu aktifmu 65,4 menit hari ini.", []string{"Coba jeda 5 menit."}, true},
		{"pembulatan dari ringkasan", "Waktu aktifmu sekitar 65 menit.", nil, true},
		{"persen sesuai", "Skor stresmu 60 dari 100.", nil, true},
		{"persen karangan", "Skor stresmu sekitar 82%.", nil, false},
		{"desimal karangan", "Tidurmu 9,5 jam.", nil, false},
		{"angka besar karangan", "Kamu sudah fokus 300 menit.", nil, false},
		{"saran kecil wajar", "Coba blok fokus 25 menit tanpa notifikasi.", nil, true},
		{"angka dalam saran ikut dicek", "Coba tarik napas.", []string{"Lakukan 4-7-8 selama 2 menit."}, true},
		{"persen dalam saran dicek", "Coba tarik napas.", []string{"Turunkan stres ke 20%."}, false},
	}
	for _, tc := range cases {
		if got := coachReplyGrounded(tc.reply, tc.saran, summary); got != tc.want {
			t.Fatalf("%s: grounded(%q, %v) = %v, want %v", tc.name, tc.reply, tc.saran, got, tc.want)
		}
	}
}

func TestParseCoachChatTicketStatus(t *testing.T) {
	parsed, ok := parseCoachChat(`{"ticket_status":"out_of_ticket","reply":"","saran":[]}`)
	if !ok || parsed.TicketStatus != coachTicketStatusOutOfTicket || parsed.Reply != "" {
		t.Fatalf("out_of_ticket harus diterima tanpa reply: %+v (ok=%v)", parsed, ok)
	}

	parsed, ok = parseCoachChat(`{"ticket_status":"ok","reply":"Coba jeda 5 menit.","saran":["Tarik napas."]}`)
	if !ok || parsed.TicketStatus != coachTicketStatusOK || parsed.Reply != "Coba jeda 5 menit." {
		t.Fatalf("ticket ok valid ditolak: %+v (ok=%v)", parsed, ok)
	}

	// Balasan lama dengan scope off_topic tetap dipetakan ke out_of_ticket.
	parsed, ok = parseCoachChat(`{"scope":"off_topic","reply":"","saran":[]}`)
	if !ok || parsed.TicketStatus != coachTicketStatusOutOfTicket {
		t.Fatalf("scope off_topic harus jadi out_of_ticket: %+v (ok=%v)", parsed, ok)
	}

	if _, ok := parseCoachChat(`{"ticket_status":"rahasia","reply":"Halo.","saran":[]}`); ok {
		t.Fatal("ticket_status tidak dikenal harus ditolak")
	}
}

func TestBuildCoachTicketTemplateExtra(t *testing.T) {
	greeting := issueCoachTicket("halo")
	reply, saran := buildCoachTicketTemplate(greeting)
	if !strings.Contains(reply, "Mindscape Coach") || len(saran) == 0 {
		t.Fatalf("template sapaan tidak valid: %q %v", reply, saran)
	}

	outOfTicket := issueCoachTicket("Rekomendasi jurusan kuliah berdasarkan data saya")
	reply, saran = buildCoachTicketTemplate(outOfTicket)
	if !strings.Contains(reply, "di luar data") || len(saran) == 0 {
		t.Fatalf("template rekomendasi luar tiket tidak valid: %q %v", reply, saran)
	}
	if strings.Contains(reply, "jurusan") {
		t.Fatalf("template tidak boleh mengarang rekomendasi: %q", reply)
	}
}

func TestBuildCoachDataUnavailableResponse(t *testing.T) {
	reply, saran := buildCoachDataUnavailableResponse([]string{coachDomainActivity})
	if !strings.Contains(reply, "aktivitas web") {
		t.Fatalf("template data_unavailable harus menyebut domain: %q", reply)
	}
	if !strings.Contains(reply, "tidak akan mengarang angka") {
		t.Fatalf("template data_unavailable harus jujur soal data: %q", reply)
	}
	if len(saran) == 0 || len(saran) > 2 {
		t.Fatalf("saran data_unavailable = %v", saran)
	}

	raw := strings.ToLower(reply + " " + strings.Join(saran, " "))
	if strings.ContainsAny(raw, "0123456789") {
		t.Fatalf("template data_unavailable tidak boleh memuat angka karangan: %q", raw)
	}
}
