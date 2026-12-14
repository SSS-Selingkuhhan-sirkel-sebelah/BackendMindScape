package services

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/ehanz12/BackendMindScape/models/checkins"
	"github.com/ehanz12/BackendMindScape/repositories"
	"github.com/ehanz12/BackendMindScape/utils"
	"github.com/google/uuid"
)

const (
	checkinDefaultRangeDays = 30
	checkinMaxRangeDays     = 366
)

// UpsertCheckinInput adalah input service untuk POST /v1/checkins.
type UpsertCheckinInput struct {
	UserID      uuid.UUID
	Timezone    string
	CheckinDate string
	Mood        int16
	Energy      *int16
	StressSelf  *int16
	SleepHours  *float64
	Note        *string
	Tags        []string
}

// CheckinListResult berisi baris check-in beserta rentang yang dipakai.
type CheckinListResult struct {
	From time.Time
	To   time.Time
	Rows []checkins.Checkin
}

// UpsertCheckinResult membawa check-in tersimpan dan status safety opsional
// yang perlu ditampilkan segera (mis. catatan memicu kata kunci krisis).
type UpsertCheckinResult struct {
	Checkin *checkins.Checkin
	Created bool
	Safety  *SafetyStatus
}

// CheckinService menangani logika check-in harian.
type CheckinService struct {
	repo   *repositories.CheckinRepository
	safety *SafetyService
}

func NewCheckinService(repo *repositories.CheckinRepository, safety *SafetyService) *CheckinService {
	return &CheckinService{repo: repo, safety: safety}
}

// Upsert membuat atau memperbarui check-in pada satu tanggal.
// Tanggal default adalah "hari ini" menurut timezone user. Catatan dipindai
// kata kunci krisis secara deterministik; hanya nama aturan yang disimpan.
func (s *CheckinService) Upsert(ctx context.Context, in UpsertCheckinInput) (*UpsertCheckinResult, error) {
	loc := locationOrDefault(in.Timezone)
	today := localDate(time.Now(), loc)

	date, err := resolveCheckinDate(in.CheckinDate, today)
	if err != nil {
		return nil, err
	}
	if date.After(today) {
		return nil, utils.BadRequest(utils.CodeValidation,
			"Tanggal check-in tidak boleh di masa depan")
	}

	tags, err := s.resolveTags(ctx, in.Tags)
	if err != nil {
		return nil, err
	}

	row := &checkins.Checkin{
		UserID:      in.UserID,
		CheckinDate: date,
		Mood:        in.Mood,
		Energy:      in.Energy,
		StressSelf:  in.StressSelf,
		SleepHours:  in.SleepHours,
		Note:        in.Note,
	}

	created, err := s.repo.Upsert(ctx, row, tags)
	if err != nil {
		return nil, utils.Internal(err)
	}

	result := &UpsertCheckinResult{Checkin: row, Created: created}
	if s.safety != nil {
		if in.Note != nil {
			if rule, matched := DetectCrisisKeywords(*in.Note); matched {
				// Best-effort: kegagalan audit tidak boleh membatalkan
				// check-in yang sudah tersimpan.
				_, _ = s.safety.RecordKeyword(ctx, in.UserID, rule)
			}
		}
		// Evaluasi mood streak setelah check-in tersimpan. Kegagalan di sini
		// tidak mengubah hasil check-in; status hanya dilampirkan bila aktif.
		if status, err := s.safety.Status(ctx, SafetyInput{
			UserID:   in.UserID,
			Timezone: in.Timezone,
		}); err == nil && status != nil && status.Active {
			result.Safety = status
		}
	}
	return result, nil
}

// List mengembalikan check-in pada rentang tanggal. Bila parameter kosong,
// dipakai 30 hari terakhir (termasuk hari ini) menurut timezone user.
func (s *CheckinService) List(ctx context.Context, userID uuid.UUID, timezone, fromRaw, toRaw string) (*CheckinListResult, error) {
	loc := locationOrDefault(timezone)
	today := localDate(time.Now(), loc)

	fromRaw = strings.TrimSpace(fromRaw)
	toRaw = strings.TrimSpace(toRaw)

	var from, to time.Time
	var err error

	switch {
	case fromRaw == "" && toRaw == "":
		to = today
		from = today.AddDate(0, 0, -(checkinDefaultRangeDays - 1))
	case fromRaw != "" && toRaw == "":
		if from, err = parseDateParam("from", fromRaw); err != nil {
			return nil, err
		}
		to = today
	case fromRaw == "" && toRaw != "":
		if to, err = parseDateParam("to", toRaw); err != nil {
			return nil, err
		}
		from = to.AddDate(0, 0, -(checkinDefaultRangeDays - 1))
	default:
		if from, err = parseDateParam("from", fromRaw); err != nil {
			return nil, err
		}
		if to, err = parseDateParam("to", toRaw); err != nil {
			return nil, err
		}
	}

	if from.After(to) {
		return nil, utils.BadRequest(utils.CodeValidation, "Parameter from tidak boleh setelah to")
	}
	if int(to.Sub(from).Hours()/24) > checkinMaxRangeDays {
		return nil, utils.BadRequest(utils.CodeValidation,
			fmt.Sprintf("Rentang maksimal %d hari", checkinMaxRangeDays))
	}

	rows, err := s.repo.ListByRange(ctx, userID, from, to)
	if err != nil {
		return nil, utils.Internal(err)
	}
	return &CheckinListResult{From: from, To: to, Rows: rows}, nil
}

// ListTags mengembalikan katalog tag aktivitas.
func (s *CheckinService) ListTags(ctx context.Context) ([]checkins.ActivityTag, error) {
	rows, err := s.repo.ListTags(ctx)
	if err != nil {
		return nil, utils.Internal(err)
	}
	return rows, nil
}

// resolveTags memetakan kode tag ke katalog dan menolak kode tak dikenal.
func (s *CheckinService) resolveTags(ctx context.Context, codes []string) ([]checkins.ActivityTag, error) {
	if len(codes) == 0 {
		return []checkins.ActivityTag{}, nil
	}

	rows, err := s.repo.FindTagsByCodes(ctx, codes)
	if err != nil {
		return nil, utils.Internal(err)
	}

	byCode := make(map[string]checkins.ActivityTag, len(rows))
	for _, row := range rows {
		byCode[row.Code] = row
	}

	ordered := make([]checkins.ActivityTag, 0, len(codes))
	unknown := make([]string, 0)
	for _, code := range codes {
		row, ok := byCode[code]
		if !ok {
			unknown = append(unknown, code)
			continue
		}
		ordered = append(ordered, row)
	}
	if len(unknown) > 0 {
		return nil, utils.BadRequest(utils.CodeValidation,
			"Terdapat tag aktivitas yang tidak dikenali").
			WithDetails(map[string]string{"tags": strings.Join(unknown, ", ")})
	}
	return ordered, nil
}

// locationOrDefault memuat timezone user; fallback ke Asia/Jakarta.
func locationOrDefault(timezone string) *time.Location {
	timezone = strings.TrimSpace(timezone)
	if timezone != "" {
		if loc, err := time.LoadLocation(timezone); err == nil {
			return loc
		}
	}
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		return time.UTC
	}
	return loc
}

// localDate mengembalikan tanggal kalender lokal sebagai time.Time UTC midnight,
// sehingga konsisten saat dibandingkan dengan DATE di PostgreSQL.
func localDate(now time.Time, loc *time.Location) time.Time {
	local := now.In(loc)
	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC)
}

func resolveCheckinDate(raw string, today time.Time) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return today, nil
	}
	parsed, err := time.Parse("2006-01-02", raw)
	if err != nil || parsed.Format("2006-01-02") != raw {
		return time.Time{}, utils.BadRequest(utils.CodeValidation,
			"Format tanggal harus YYYY-MM-DD")
	}
	return parsed, nil
}

func parseDateParam(field, raw string) (time.Time, error) {
	parsed, err := time.Parse("2006-01-02", raw)
	if err != nil || parsed.Format("2006-01-02") != raw {
		return time.Time{}, utils.BadRequest(utils.CodeValidation,
			"Parameter "+field+" harus berformat YYYY-MM-DD")
	}
	return parsed, nil
}
