package services

import (
	"context"
	"time"

	"github.com/ehanz12/BackendMindScape/models/activity"
	"github.com/ehanz12/BackendMindScape/repositories"
	"github.com/ehanz12/BackendMindScape/utils"
	"github.com/google/uuid"
)

// Default kebijakan pelacakan aktivitas. Semua dapat diubah lewat environment
// (ACTIVITY_*), nilai di sini hanya titik awal yang aman.
const (
	DefaultActivityDailyTargetMinutes = 120
	DefaultActivityHeartbeatTimeout   = 3 * time.Minute
	DefaultActivityResumeWindow       = 10 * time.Minute

	activityRangeDaysDefault  = 7
	activityRangeDaysMax      = 30
	activityTabSwitchDeltaMax = 100
)

// ActivityInput adalah input endpoint yang hanya butuh identitas user.
type ActivityInput struct {
	UserID   uuid.UUID
	Timezone string
	IsDemo   bool
}

// ActivityStartInput adalah input POST /v1/activity/sessions/start.
type ActivityStartInput struct {
	ActivityInput
}

// ActivityHeartbeatInput adalah input POST /v1/activity/sessions/heartbeat.
type ActivityHeartbeatInput struct {
	ActivityInput
	SessionID      uuid.UUID
	TabSwitchDelta int32
}

// ActivityStopInput adalah input POST /v1/activity/sessions/stop.
type ActivityStopInput struct {
	ActivityInput
	SessionID      uuid.UUID
	TabSwitchDelta int32
}

// ActivityRhythmParams adalah parameter GET /v1/activity/rhythm.
type ActivityRhythmParams struct {
	ActivityInput
	Days int
}

// ActivityTodayResult adalah ringkasan "Waktu Aktif Hari Ini".
type ActivityTodayResult struct {
	Status                     string
	ForDate                    time.Time
	Timezone                   string
	DataLabel                  string
	ActiveSeconds              int32
	ActiveMinutes              float64
	Sessions                   int
	TargetMinutes              int
	ProgressPercent            float64
	TargetReached              bool
	OpenSeconds                int32
	FocusSeconds               int32
	FocusRatio                 *float64
	TabSwitchCount             int32
	DistractionRate            float64
	LongestUndistractedSession *ActivityLongestSession
	RunningSessionID           *uuid.UUID
	RunningSince               *time.Time
	LastSeenAt                 *time.Time
	Provisional                bool
	Note                       string
}

// ActivitySessionResult adalah payload start/heartbeat/stop: info sesi plus
// ringkasan hari ini agar kartu timer dapat diperbarui dalam satu panggilan.
type ActivitySessionResult struct {
	SessionID   uuid.UUID
	SessionDate time.Time
	StartedAt   time.Time
	LastSeenAt  time.Time
	Running     bool
	Resumed     bool
	Rotated     bool
	Today       ActivityTodayResult
}

// ActivityService mengatur siklus hidup sesi aktivitas dan menyajikan ritme.
type ActivityService struct {
	repo             *repositories.ActivityRepository
	dailyTargetMin   int
	heartbeatTimeout time.Duration
	resumeWindow     time.Duration
	now              func() time.Time
}

// NewActivityService membuat ActivityService dengan kebijakan yang diberikan.
// Nilai <= 0 berarti memakai default.
func NewActivityService(
	repo *repositories.ActivityRepository,
	dailyTargetMinutes int,
	heartbeatTimeout time.Duration,
	resumeWindow time.Duration,
) *ActivityService {
	if dailyTargetMinutes <= 0 {
		dailyTargetMinutes = DefaultActivityDailyTargetMinutes
	}
	if heartbeatTimeout <= 0 {
		heartbeatTimeout = DefaultActivityHeartbeatTimeout
	}
	if resumeWindow <= 0 {
		resumeWindow = DefaultActivityResumeWindow
	}
	return &ActivityService{
		repo:             repo,
		dailyTargetMin:   dailyTargetMinutes,
		heartbeatTimeout: heartbeatTimeout,
		resumeWindow:     resumeWindow,
	}
}

// Start membuka sesi aktivitas. Bila sudah ada sesi terbuka pada hari lokal
// yang sama dan jaraknya masih dalam resume window, sesi yang sama dilanjutkan
// (mis. user me-refresh halaman). Selain itu sesi lama ditutup di heartbeat
// terakhir dan sesi baru dibuat.
func (s *ActivityService) Start(ctx context.Context, in ActivityStartInput) (*ActivitySessionResult, error) {
	loc := locationOrDefault(in.Timezone)
	now := s.nowUTC()
	today := localDate(now, loc)

	result := &ActivitySessionResult{}
	err := s.startWithRetry(ctx, in, now, today, loc, result)
	if err != nil {
		return nil, utils.AsAppError(err)
	}

	todayResult, err := s.Today(ctx, in.ActivityInput)
	if err != nil {
		return nil, err
	}
	result.Today = *todayResult
	return result, nil
}

// startWithRetry menjalankan Start dalam transaksi. Bila dua tab memanggil
// start hampir bersamaan, unique index satu-sesi-terbuka membuat salah satunya
// gagal; request itu mengulang sekali sehingga memakai sesi pemenang, bukan
// mengembalikan error ke pengguna.
func (s *ActivityService) startWithRetry(
	ctx context.Context,
	in ActivityStartInput,
	now, today time.Time,
	loc *time.Location,
	result *ActivitySessionResult,
) error {
	var err error
	for attempt := 0; attempt < 2; attempt++ {
		err = s.repo.WithinTx(ctx, func(tx *repositories.ActivityRepository) error {
			return s.startOnce(ctx, tx, in, now, today, loc, result)
		})
		if err == nil || !repositories.IsOpenSessionConflict(err) {
			return err
		}
	}
	return err
}

// startOnce menjalankan logika Start untuk satu percobaan transaksi.
func (s *ActivityService) startOnce(
	ctx context.Context,
	tx *repositories.ActivityRepository,
	in ActivityStartInput,
	now, today time.Time,
	loc *time.Location,
	result *ActivitySessionResult,
) error {
	// Percobaan ulang harus mulai dari state bersih: flag dari percobaan
	// sebelumnya tidak boleh terbawa.
	result.Resumed = false
	result.Rotated = false

	open, err := tx.LockOpenSession(ctx, in.UserID)
	if err != nil {
		return err
	}

	var session *activity.Session
	if open != nil && isResumable(*open, now, today, loc, s.resumeWindow) {
		// Lanjutkan sesi yang sama. Jeda antar-tab tidak dihitung aktif
		// karena kita tidak tahu apakah halaman benar-benar terlihat.
		if err := tx.UpdateSession(ctx, open.ID, map[string]any{
			"last_seen_at": now,
		}); err != nil {
			return err
		}
		open.LastSeenAt = now
		session = open
		result.Resumed = true
	} else {
		if open != nil {
			if err := s.closeAbandoned(ctx, tx, open, now, loc); err != nil {
				return err
			}
		}
		created, err := s.openSession(ctx, tx, in.UserID, now, loc)
		if err != nil {
			return err
		}
		session = created
	}

	result.SessionID = session.ID
	result.SessionDate = session.SessionDate
	result.StartedAt = session.StartedAt
	result.LastSeenAt = session.LastSeenAt
	result.Running = true
	return nil
}

// Heartbeat mencatat aktivitas sejak heartbeat terakhir.
//   - delta di-cap ke heartbeat timeout agar waktu tab tertutup/laptop sleep
//     tidak ikut dihitung sebagai waktu aktif;
//   - sesi yang melewati tengah malam dipecah: sesi lama ditutup tepat di
//     00:00 lokal, sesi baru dimulai dari 00:00;
//   - bila jeda melebihi timeout, sesi lama ditutup dan sesi baru dibuat.
func (s *ActivityService) Heartbeat(ctx context.Context, in ActivityHeartbeatInput) (*ActivitySessionResult, error) {
	loc := locationOrDefault(in.Timezone)
	now := s.nowUTC()

	result := &ActivitySessionResult{}
	err := s.repo.WithinTx(ctx, func(tx *repositories.ActivityRepository) error {
		session, err := tx.LockSession(ctx, in.UserID, in.SessionID)
		if err != nil {
			return err
		}
		if session == nil {
			return utils.NotFound("Sesi aktivitas tidak ditemukan")
		}
		if session.EndedAt != nil {
			return utils.Conflict(utils.CodeConflict,
				"Sesi aktivitas sudah berakhir. Panggil /activity/sessions/start untuk sesi baru")
		}

		if now.Before(session.LastSeenAt) {
			// Jam klien/server mundur: jangan pernah mengurangi agregat.
			result.SessionID = session.ID
			result.SessionDate = session.SessionDate
			result.StartedAt = session.StartedAt
			result.LastSeenAt = session.LastSeenAt
			result.Running = true
			return nil
		}

		gap := now.Sub(session.LastSeenAt)
		if gap > s.heartbeatTimeout {
			// Catat hanya sampai batas timeout, lalu rotasi sesi.
			flushedTo := session.LastSeenAt.Add(s.heartbeatTimeout)
			if err := s.flush(ctx, tx, session, flushedTo, in.TabSwitchDelta, loc); err != nil {
				return err
			}
			if err := s.closeSession(ctx, tx, session, flushedTo, activity.EndReasonHeartbeatTimeout); err != nil {
				return err
			}
			created, err := s.openSession(ctx, tx, in.UserID, now, loc)
			if err != nil {
				return err
			}
			result.SessionID = created.ID
			result.SessionDate = created.SessionDate
			result.StartedAt = created.StartedAt
			result.LastSeenAt = created.LastSeenAt
			result.Running = true
			result.Rotated = true
			return nil
		}

		// Pemecahan tengah malam: interval berhenti tepat di 00:00 lokal.
		if midnight, crossed := nextLocalMidnight(session.LastSeenAt, now, loc); crossed {
			if err := s.flush(ctx, tx, session, midnight, in.TabSwitchDelta, loc); err != nil {
				return err
			}
			if err := s.closeSession(ctx, tx, session, midnight, activity.EndReasonDayChanged); err != nil {
				return err
			}
			created, err := s.openSession(ctx, tx, in.UserID, midnight, loc)
			if err != nil {
				return err
			}
			// Sisa interval setelah tengah malam masuk ke sesi baru.
			if err := s.flush(ctx, tx, created, now, 0, loc); err != nil {
				return err
			}
			result.SessionID = created.ID
			result.SessionDate = created.SessionDate
			result.StartedAt = created.StartedAt
			result.LastSeenAt = now
			result.Running = true
			result.Rotated = true
			return nil
		}

		if err := s.flush(ctx, tx, session, now, in.TabSwitchDelta, loc); err != nil {
			return err
		}
		result.SessionID = session.ID
		result.SessionDate = session.SessionDate
		result.StartedAt = session.StartedAt
		result.LastSeenAt = now
		result.Running = true
		return nil
	})
	if err != nil {
		return nil, utils.AsAppError(err)
	}

	todayResult, err := s.Today(ctx, in.ActivityInput)
	if err != nil {
		return nil, err
	}
	result.Today = *todayResult
	return result, nil
}

// Stop menutup sesi (tab ditutup). Delta terakhir tetap dicatat.
func (s *ActivityService) Stop(ctx context.Context, in ActivityStopInput) (*ActivitySessionResult, error) {
	loc := locationOrDefault(in.Timezone)
	now := s.nowUTC()

	result := &ActivitySessionResult{}
	err := s.repo.WithinTx(ctx, func(tx *repositories.ActivityRepository) error {
		session, err := tx.LockSession(ctx, in.UserID, in.SessionID)
		if err != nil {
			return err
		}
		if session == nil {
			return utils.NotFound("Sesi aktivitas tidak ditemukan")
		}

		if session.EndedAt == nil {
			// Sama seperti heartbeat: interval terakhir di-cap ke timeout agar
			// tab yang lama ditinggal lalu ditutup tidak menambah waktu aktif
			// berlebihan.
			flushedTo := now
			if cap := session.LastSeenAt.Add(s.heartbeatTimeout); cap.Before(flushedTo) {
				flushedTo = cap
			}
			if session.LastSeenAt.After(flushedTo) {
				flushedTo = session.LastSeenAt
			}
			if err := s.flush(ctx, tx, session, flushedTo, in.TabSwitchDelta, loc); err != nil {
				return err
			}
			if err := s.closeSession(ctx, tx, session, flushedTo, activity.EndReasonTabClosed); err != nil {
				return err
			}
			result.LastSeenAt = flushedTo
		} else {
			result.LastSeenAt = *session.EndedAt
		}

		result.SessionID = session.ID
		result.SessionDate = session.SessionDate
		result.StartedAt = session.StartedAt
		result.Running = false
		return nil
	})
	if err != nil {
		return nil, utils.AsAppError(err)
	}

	todayResult, err := s.Today(ctx, in.ActivityInput)
	if err != nil {
		return nil, err
	}
	result.Today = *todayResult
	return result, nil
}

// Today mengembalikan ringkasan waktu aktif hari ini (tanggal lokal user).
func (s *ActivityService) Today(ctx context.Context, in ActivityInput) (*ActivityTodayResult, error) {
	loc := locationOrDefault(in.Timezone)
	now := s.nowUTC()
	today := localDate(now, loc)

	hourly, err := s.repo.ListHourly(ctx, in.UserID, today, today)
	if err != nil {
		return nil, utils.Internal(err)
	}

	// Rekor sesi terpanjang tanpa gangguan dihitung dari 30 hari terakhir
	// agar kartu menampilkan rekor, bukan hanya sesi hari ini.
	recordFrom := today.AddDate(0, 0, -(FocusDNADays - 1))
	sessions, err := s.repo.ListSessionsByDate(ctx, in.UserID, recordFrom, today)
	if err != nil {
		return nil, utils.Internal(err)
	}

	from := localMidnightUTC(today, loc)
	to := localMidnightUTC(today.AddDate(0, 0, 1), loc)
	focusSessions, err := s.repo.ListFocusSessions(ctx, in.UserID, from, to)
	if err != nil {
		return nil, utils.Internal(err)
	}

	result := &ActivityTodayResult{
		ForDate:       today,
		Timezone:      loc.String(),
		DataLabel:     dataLabel(in.IsDemo),
		TargetMinutes: s.dailyTargetMin,
	}

	for _, row := range hourly {
		if row.ActiveSeconds > 0 {
			result.ActiveSeconds += row.ActiveSeconds
		}
		result.TabSwitchCount += row.TabSwitchCount
	}
	result.ActiveMinutes = roundActivity(float64(result.ActiveSeconds)/60.0, 1)
	if s.dailyTargetMin > 0 {
		result.ProgressPercent = roundActivity(
			float64(result.ActiveSeconds)/float64(s.dailyTargetMin*60)*100, 1)
	}
	if result.ProgressPercent > 100 {
		result.ProgressPercent = 100
	}
	result.TargetReached = result.ActiveSeconds >= int32(s.dailyTargetMin*60)
	if result.ActiveSeconds > 0 {
		result.DistractionRate = roundActivity(
			float64(result.TabSwitchCount)/(float64(result.ActiveSeconds)/3600.0), 1)
	}

	// Waktu fokus nyata = perkiraan irisan waktu aktif web dengan sesi Focus
	// Room. Dihitung per jam: min(detik aktif, detik fokus) agar tidak
	// melebihi waktu buka web.
	focusPerHour := focusOverlapByHour(focusSessions, from, to, now, loc)
	activePerHour := make(map[activityHourKey]int32, len(hourly))
	for _, row := range hourly {
		key := activityHourKey{Date: dateOnlyUTC(row.ActivityDate), Hour: int(row.Hour)}
		activePerHour[key] += row.ActiveSeconds
	}
	for key, focusSeconds := range focusPerHour {
		activeSeconds := activePerHour[key]
		if activeSeconds <= 0 || focusSeconds <= 0 {
			continue
		}
		if focusSeconds > activeSeconds {
			focusSeconds = activeSeconds
		}
		result.FocusSeconds += focusSeconds
	}
	// Jaga-jaga: waktu buka tidak boleh lebih kecil dari waktu aktif.
	if result.OpenSeconds < result.ActiveSeconds {
		result.OpenSeconds = result.ActiveSeconds
	}
	if result.OpenSeconds > 0 {
		ratio := roundActivity(float64(result.FocusSeconds)/float64(result.OpenSeconds)*100, 1)
		result.FocusRatio = &ratio
	}

	for _, session := range sessions {
		if !dateOnlyUTC(session.SessionDate).Equal(today) {
			continue
		}
		result.Sessions++

		// Waktu buka web = rentang kalender sesi hari ini, termasuk jeda pendek
		// yang tidak terhitung sebagai waktu aktif. Dipakai sebagai pembanding
		// "waktu fokus vs waktu buka", bukan sebagai durasi aktif.
		openStart := session.StartedAt
		if openStart.Before(from) {
			openStart = from
		}
		openEnd := now
		if session.EndedAt != nil {
			openEnd = *session.EndedAt
		}
		if openEnd.After(to) {
			openEnd = to
		}
		if openEnd.After(openStart) {
			result.OpenSeconds += int32(openEnd.Sub(openStart) / time.Second)
		}

		if session.EndedAt == nil {
			id := session.ID
			started := session.StartedAt
			seen := session.LastSeenAt
			result.RunningSessionID = &id
			result.RunningSince = &started
			result.LastSeenAt = &seen
		}
	}
	// Sesi tanpa pindah tab (termasuk yang masih berjalan) dihitung dari
	// rentang rekor agar kartu menampilkan rekor nyata.
	result.LongestUndistractedSession = selectLongestUndistractedSession(sessions)

	result.Provisional = result.ActiveSeconds == 0
	switch {
	case result.ActiveSeconds == 0:
		result.Status = ActivityStatusNoData
		result.Note = "Belum ada aktivitas hari ini. Timer mulai berjalan saat halaman dibuka."
	case result.TargetReached:
		result.Status = ActivityStatusReady
		result.Note = "Target waktu aktif hari ini tercapai."
	default:
		result.Status = ActivityStatusReady
		result.Note = "Waktu aktif dihitung selama tab terlihat dan heartbeat terkirim."
	}
	return result, nil
}

// Rhythm mengembalikan peta ritme per jam beserta window produktif/rawan.
func (s *ActivityService) Rhythm(ctx context.Context, in ActivityRhythmParams) (*ActivityRhythmResult, error) {
	loc := locationOrDefault(in.Timezone)
	now := s.nowUTC()
	today := localDate(now, loc)

	days := in.Days
	if days <= 0 {
		days = activityRangeDaysDefault
	}
	if days > activityRangeDaysMax {
		days = activityRangeDaysMax
	}

	fromDate := today.AddDate(0, 0, -(days - 1))
	from := localMidnightUTC(fromDate, loc)
	to := localMidnightUTC(today.AddDate(0, 0, 1), loc)

	hourly, err := s.repo.ListHourly(ctx, in.UserID, fromDate, today)
	if err != nil {
		return nil, utils.Internal(err)
	}
	sessions, err := s.repo.ListSessionsByDate(ctx, in.UserID, fromDate, today)
	if err != nil {
		return nil, utils.Internal(err)
	}
	focusSessions, err := s.repo.ListFocusSessions(ctx, in.UserID, from, to)
	if err != nil {
		return nil, utils.Internal(err)
	}
	completedTasks, err := s.repo.ListCompletedTasks(ctx, in.UserID, from, to)
	if err != nil {
		return nil, utils.Internal(err)
	}

	result := buildActivityRhythm(ActivityRhythmInput{
		FromDate:       fromDate,
		ToDate:         today,
		Days:           days,
		Today:          today,
		Now:            now,
		Timezone:       loc.String(),
		IsDemo:         in.IsDemo,
		Hourly:         hourly,
		FocusSessions:  focusSessions,
		CompletedTasks: completedTasks,
		Sessions:       sessions,
	}, loc)
	return &result, nil
}

// closeAbandoned menutup sesi terbuka yang tidak bisa dilanjutkan (mis. tab
// ditutup tanpa memanggil stop, atau sesi tertinggal dari hari sebelumnya).
// Sisa interval di-cap ke heartbeat timeout agar perilakunya sama dengan
// heartbeat biasa: waktu setelah heartbeat terakhir tidak dihitung tanpa batas.
func (s *ActivityService) closeAbandoned(
	ctx context.Context,
	tx *repositories.ActivityRepository,
	session *activity.Session,
	now time.Time,
	loc *time.Location,
) error {
	flushedTo := session.LastSeenAt
	if cap := session.LastSeenAt.Add(s.heartbeatTimeout); cap.Before(now) {
		flushedTo = cap
	} else if now.After(flushedTo) {
		flushedTo = now
	}
	if flushedTo.After(session.LastSeenAt) {
		if err := s.flush(ctx, tx, session, flushedTo, 0, loc); err != nil {
			return err
		}
	}

	reason := activity.EndReasonHeartbeatTimeout
	if !dateOnlyUTC(session.SessionDate).Equal(localDate(now, loc)) {
		reason = activity.EndReasonDayChanged
	}
	return s.closeSession(ctx, tx, session, flushedTo, reason)
}

// nowUTC mengembalikan waktu sekarang dalam UTC. Dipisah agar test dapat
// memakai jam tetap tanpa mengubah perilaku produksi.
func (s *ActivityService) nowUTC() time.Time {
	if s.now != nil {
		return s.now().UTC()
	}
	return time.Now().UTC()
}

// openSession membuat sesi aktivitas baru pada waktu start.
func (s *ActivityService) openSession(
	ctx context.Context,
	tx *repositories.ActivityRepository,
	userID uuid.UUID,
	start time.Time,
	loc *time.Location,
) (*activity.Session, error) {
	session := &activity.Session{
		UserID:      userID,
		SessionDate: localDate(start, loc),
		StartedAt:   start,
		LastSeenAt:  start,
		CreatedAt:   start,
		UpdatedAt:   start,
	}
	if err := tx.CreateSession(ctx, session); err != nil {
		return nil, err
	}
	return session, nil
}

// closeSession menutup sesi pada waktu tertentu beserta alasannya.
func (s *ActivityService) closeSession(
	ctx context.Context,
	tx *repositories.ActivityRepository,
	session *activity.Session,
	at time.Time,
	reason activity.EndReason,
) error {
	if session.EndedAt != nil {
		return nil
	}
	if at.Before(session.StartedAt) {
		at = session.StartedAt
	}
	ended := at.UTC()
	return tx.UpdateSession(ctx, session.ID, map[string]any{
		"ended_at":     ended,
		"last_seen_at": ended,
		"end_reason":   string(reason),
	})
}

// flush mencatat interval [last_seen_at, to) ke agregat per jam dan
// memperbarui heartbeat sesi. Delta pindah tab diatribusikan ke jam `to`.
func (s *ActivityService) flush(
	ctx context.Context,
	tx *repositories.ActivityRepository,
	session *activity.Session,
	to time.Time,
	tabSwitchDelta int32,
	loc *time.Location,
) error {
	if tabSwitchDelta < 0 {
		tabSwitchDelta = 0
	}
	if tabSwitchDelta > activityTabSwitchDeltaMax {
		tabSwitchDelta = activityTabSwitchDeltaMax
	}

	extra := tabSwitchRow(session.UserID, to, loc, tabSwitchDelta)
	rows := activityHourlyRows(session.UserID, session.LastSeenAt, to, loc, extra)
	if err := tx.UpsertHourly(ctx, rows); err != nil {
		return err
	}

	// Detik aktif sesi = jumlah detik yang benar-benar tercatat di agregat
	// (bukan durasi kalender), sehingga jeda tidak ikut terhitung.
	activeSeconds := int32(0)
	for _, row := range rows {
		activeSeconds += row.ActiveSeconds
	}
	if err := tx.TouchSession(ctx, session.ID, to, activeSeconds, tabSwitchDelta); err != nil {
		return err
	}
	session.LastSeenAt = to.UTC()
	session.TabSwitchCount += tabSwitchDelta
	session.ActiveSeconds += activeSeconds
	return nil
}

// isResumable menentukan apakah sesi terbuka masih layak dilanjutkan.
func isResumable(session activity.Session, now, today time.Time, loc *time.Location, window time.Duration) bool {
	if session.EndedAt != nil {
		return false
	}
	if now.Before(session.LastSeenAt) {
		return false
	}
	if !dateOnlyUTC(session.SessionDate).Equal(today) {
		return false
	}
	return now.Sub(session.LastSeenAt) <= window
}

// nextLocalMidnight mengembalikan 00:00 lokal berikutnya bila interval
// [from, to] melewati batas hari lokal.
func nextLocalMidnight(from, to time.Time, loc *time.Location) (time.Time, bool) {
	if !to.After(from) {
		return time.Time{}, false
	}
	localFrom := from.In(loc)
	midnight := time.Date(localFrom.Year(), localFrom.Month(), localFrom.Day(), 0, 0, 0, 0, loc).AddDate(0, 0, 1)
	if to.Before(midnight) {
		return time.Time{}, false
	}
	return midnight.UTC(), true
}
