package services

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	config "github.com/ehanz12/BackendMindScape/configs"
	"github.com/ehanz12/BackendMindScape/models/focus"
	"github.com/ehanz12/BackendMindScape/models/tasks"
	"github.com/ehanz12/BackendMindScape/models/users"
	"github.com/ehanz12/BackendMindScape/repositories"
	"github.com/ehanz12/BackendMindScape/utils"
	"github.com/google/uuid"
)

const (
	FocusNoteRetentionDays = 90
	focusNoteCipherPrefix  = "v1:"
)

// FocusTaskItem adalah representasi domain satu tugas harian Focus Room.
type FocusTaskItem struct {
	ID       string
	Title    string
	Category string
	Done     bool
	Position int
}

// FocusTasksGetInput adalah input GET /v1/focus/tasks.
type FocusTasksGetInput struct {
	UserID   uuid.UUID
	Timezone string
	Date     string
}

// FocusTasksPutInput adalah input PUT /v1/focus/tasks.
type FocusTasksPutInput struct {
	UserID   uuid.UUID
	Timezone string
	Date     string
	Tasks    []FocusTaskItem
}

// FocusTasksResult adalah hasil GET/PUT /v1/focus/tasks.
type FocusTasksResult struct {
	Date      time.Time
	Tasks     []FocusTaskItem
	UpdatedAt time.Time
}

// FocusNoteGetInput adalah input GET /v1/focus/notes.
type FocusNoteGetInput struct {
	UserID   uuid.UUID
	Timezone string
	Date     string
}

// FocusNotePutInput adalah input PUT /v1/focus/notes.
type FocusNotePutInput struct {
	UserID    uuid.UUID
	Timezone  string
	Date      string
	Note      string
	SessionID *uuid.UUID
}

// FocusNoteResult adalah hasil GET/PUT /v1/focus/notes.
type FocusNoteResult struct {
	Date      time.Time
	Note      string
	SessionID *uuid.UUID
	ExpiresAt *time.Time
	UpdatedAt *time.Time
}

// FocusSyncService menangani sinkronisasi Focus Tasks lintas perangkat serta
// Focus Notes terenkripsi AES-256-GCM at rest dengan consent `focus_notes`.
type FocusSyncService struct {
	repo     *repositories.FocusSyncRepository
	consents *repositories.ConsentRepository
	aeadKey  [32]byte
}

func NewFocusSyncService(
	cfg *config.Config,
	repo *repositories.FocusSyncRepository,
	consents *repositories.ConsentRepository,
) *FocusSyncService {
	rawKey := strings.TrimSpace(os.Getenv("NOTES_ENCRYPTION_KEY"))
	if rawKey == "" && cfg != nil {
		rawKey = cfg.JWTAccessSecret
	}
	derived := sha256.Sum256([]byte("mindscape-focus-notes-aes256gcm-v1:" + rawKey))
	return &FocusSyncService{
		repo:     repo,
		consents: consents,
		aeadKey:  derived,
	}
}

func (s *FocusSyncService) resolveDate(rawDate, timezone string) (time.Time, error) {
	trimmed := strings.TrimSpace(rawDate)
	if trimmed == "" {
		loc := locationOrDefault(timezone)
		return localDate(time.Now().UTC(), loc), nil
	}
	parsed, err := time.Parse("2006-01-02", trimmed)
	if err != nil {
		return time.Time{}, utils.BadRequest(utils.CodeValidation, "Parameter date harus berformat YYYY-MM-DD")
	}
	return dateOnlyUTC(parsed), nil
}

// GetTasks membaca daftar tugas Focus Room pada satu tanggal.
func (s *FocusSyncService) GetTasks(ctx context.Context, in FocusTasksGetInput) (*FocusTasksResult, error) {
	forDate, err := s.resolveDate(in.Date, in.Timezone)
	if err != nil {
		return nil, err
	}

	rows, err := s.repo.ListTasksByDate(ctx, in.UserID, forDate)
	if err != nil {
		return nil, utils.Internal(err)
	}

	now := time.Now().UTC().Truncate(time.Microsecond)
	updatedAt := now
	items := make([]FocusTaskItem, 0, len(rows))
	for i, row := range rows {
		if i == 0 || row.UpdatedAt.After(updatedAt) {
			updatedAt = row.UpdatedAt.UTC()
		}
		clientID := row.ID.String()
		if row.ClientID != nil && strings.TrimSpace(*row.ClientID) != "" {
			clientID = *row.ClientID
		}
		category := string(row.Difficulty)
		if category == "" {
			category = string(tasks.TaskDifficultyRingan)
		}
		items = append(items, FocusTaskItem{
			ID:       clientID,
			Title:    row.Title,
			Category: category,
			Done:     row.Status == tasks.TaskStatusDone,
			Position: row.Position,
		})
	}
	if len(rows) == 0 {
		updatedAt = now
	}
	return &FocusTasksResult{
		Date:      forDate,
		Tasks:     items,
		UpdatedAt: updatedAt,
	}, nil
}

// PutTasks melakukan full replace daftar tugas pada satu tanggal.
// Bila item yang sudah selesai sebelumnya tetap done=true, completed_at lama
// dipertahankan agar skor ritme aktivitas per jam tetap akurat.
func (s *FocusSyncService) PutTasks(ctx context.Context, in FocusTasksPutInput) (*FocusTasksResult, error) {
	forDate, err := s.resolveDate(in.Date, in.Timezone)
	if err != nil {
		return nil, err
	}

	existing, err := s.repo.ListTasksByDate(ctx, in.UserID, forDate)
	if err != nil {
		return nil, utils.Internal(err)
	}
	prevByClientID := make(map[string]tasks.Task, len(existing))
	for _, row := range existing {
		if row.ClientID != nil && *row.ClientID != "" {
			prevByClientID[*row.ClientID] = row
		}
	}

	now := time.Now().UTC().Truncate(time.Microsecond)
	rows := make([]tasks.Task, 0, len(in.Tasks))
	outItems := make([]FocusTaskItem, 0, len(in.Tasks))

	for _, item := range in.Tasks {
		clientID := strings.TrimSpace(item.ID)
		if clientID == "" {
			clientID = uuid.NewString()
		}
		diff := tasks.TaskDifficulty(strings.ToLower(strings.TrimSpace(item.Category)))
		switch diff {
		case tasks.TaskDifficultyBerat, tasks.TaskDifficultySedang, tasks.TaskDifficultyRingan:
		default:
			diff = tasks.TaskDifficultyRingan
		}

		taskType := tasks.TaskTypeGeneral
		switch diff {
		case tasks.TaskDifficultyBerat:
			taskType = tasks.TaskTypeDeepWork
		case tasks.TaskDifficultySedang:
			taskType = tasks.TaskTypeStudy
		}

		status := tasks.TaskStatusTodo
		var completedAt *time.Time
		createdAt := now
		rowID := uuid.New()
		if prev, ok := prevByClientID[clientID]; ok {
			rowID = prev.ID
			createdAt = prev.CreatedAt
			if item.Done {
				status = tasks.TaskStatusDone
				if prev.CompletedAt != nil {
					ts := prev.CompletedAt.UTC()
					completedAt = &ts
				} else {
					ts := now
					completedAt = &ts
				}
			}
		} else if item.Done {
			status = tasks.TaskStatusDone
			ts := now
			completedAt = &ts
		}

		dateCopy := forDate
		clientCopy := clientID
		rows = append(rows, tasks.Task{
			ID:          rowID,
			UserID:      in.UserID,
			ForDate:     &dateCopy,
			ClientID:    &clientCopy,
			Title:       item.Title,
			TaskType:    taskType,
			Difficulty:  diff,
			Position:    item.Position,
			DueDate:     &dateCopy,
			Status:      status,
			CompletedAt: completedAt,
			CreatedAt:   createdAt,
			UpdatedAt:   now,
		})
		outItems = append(outItems, FocusTaskItem{
			ID:       clientID,
			Title:    item.Title,
			Category: string(diff),
			Done:     item.Done,
			Position: item.Position,
		})
	}

	if err := s.repo.ReplaceTasksByDate(ctx, in.UserID, forDate, rows); err != nil {
		return nil, utils.Internal(err)
	}
	return &FocusTasksResult{
		Date:      forDate,
		Tasks:     outItems,
		UpdatedAt: now,
	}, nil
}

func (s *FocusSyncService) ensureNotesConsent(ctx context.Context, userID uuid.UUID) error {
	if s.consents == nil {
		return nil
	}
	granted, err := s.consents.IsGranted(ctx, userID, users.ConsentSignalFocusNotes)
	if err != nil {
		return utils.Internal(err)
	}
	if !granted {
		return utils.ConsentRequired(string(users.ConsentSignalFocusNotes))
	}
	return nil
}

// GetNote membaca dan mendekripsi catatan fokus user pada tanggal tertentu.
func (s *FocusSyncService) GetNote(ctx context.Context, in FocusNoteGetInput) (*FocusNoteResult, error) {
	if err := s.ensureNotesConsent(ctx, in.UserID); err != nil {
		return nil, err
	}
	forDate, err := s.resolveDate(in.Date, in.Timezone)
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC().Truncate(time.Microsecond)
	_ = s.repo.PurgeExpiredNotes(ctx, in.UserID, now)

	row, err := s.repo.GetNoteByDate(ctx, in.UserID, forDate, now)
	if err != nil {
		return nil, utils.Internal(err)
	}
	if row == nil {
		return &FocusNoteResult{
			Date: forDate,
			Note: "",
		}, nil
	}

	plaintext, err := s.decryptNote(in.UserID, forDate, row.NoteCipher)
	if err != nil {
		return nil, utils.Internal(err)
	}
	expiresAt := row.ExpiresAt.UTC()
	updatedAt := row.UpdatedAt.UTC()
	return &FocusNoteResult{
		Date:      forDate,
		Note:      plaintext,
		SessionID: row.SessionID,
		ExpiresAt: &expiresAt,
		UpdatedAt: &updatedAt,
	}, nil
}

// PutNote mengenkripsi catatan fokus dengan AES-256-GCM dan menyimpannya dengan
// batas retensi 90 hari. Bila catatan dikosongkan (""), baris tanggal tersebut
// dihapus agar tidak meninggalkan ciphertext tak terpakai.
func (s *FocusSyncService) PutNote(ctx context.Context, in FocusNotePutInput) (*FocusNoteResult, error) {
	if err := s.ensureNotesConsent(ctx, in.UserID); err != nil {
		return nil, err
	}
	forDate, err := s.resolveDate(in.Date, in.Timezone)
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC().Truncate(time.Microsecond)
	_ = s.repo.PurgeExpiredNotes(ctx, in.UserID, now)

	if strings.TrimSpace(in.Note) == "" {
		if err := s.repo.DeleteNoteByDate(ctx, in.UserID, forDate); err != nil {
			return nil, utils.Internal(err)
		}
		return &FocusNoteResult{
			Date:      forDate,
			Note:      "",
			SessionID: in.SessionID,
			UpdatedAt: &now,
		}, nil
	}

	ciphertext, err := s.encryptNote(in.UserID, forDate, in.Note)
	if err != nil {
		return nil, utils.Internal(err)
	}
	expiresAt := now.AddDate(0, 0, FocusNoteRetentionDays)
	row := &focus.FocusNote{
		ID:         uuid.New(),
		UserID:     in.UserID,
		ForDate:    forDate,
		SessionID:  in.SessionID,
		NoteCipher: ciphertext,
		ExpiresAt:  expiresAt,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	if err := s.repo.UpsertNoteByDate(ctx, row); err != nil {
		return nil, utils.Internal(err)
	}
	return &FocusNoteResult{
		Date:      forDate,
		Note:      in.Note,
		SessionID: in.SessionID,
		ExpiresAt: &expiresAt,
		UpdatedAt: &now,
	}, nil
}

func (s *FocusSyncService) noteAAD(userID uuid.UUID, forDate time.Time) []byte {
	return []byte(userID.String() + ":" + forDate.Format("2006-01-02"))
}

func (s *FocusSyncService) encryptNote(userID uuid.UUID, forDate time.Time, plaintext string) (string, error) {
	block, err := aes.NewCipher(s.aeadKey[:])
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nonce, nonce, []byte(plaintext), s.noteAAD(userID, forDate))
	return focusNoteCipherPrefix + base64.StdEncoding.EncodeToString(sealed), nil
}

func (s *FocusSyncService) decryptNote(userID uuid.UUID, forDate time.Time, stored string) (string, error) {
	if !strings.HasPrefix(stored, focusNoteCipherPrefix) {
		return "", fmt.Errorf("format enkripsi catatan tidak dikenali")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(stored, focusNoteCipherPrefix))
	if err != nil {
		return "", fmt.Errorf("decode catatan terenkripsi gagal: %w", err)
	}
	block, err := aes.NewCipher(s.aeadKey[:])
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", fmt.Errorf("ciphertext catatan terlalu pendek")
	}
	nonce, ciphertext := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	opened, err := gcm.Open(nil, nonce, ciphertext, s.noteAAD(userID, forDate))
	if err != nil {
		return "", fmt.Errorf("autentikasi catatan terenkripsi gagal: %w", err)
	}
	return string(opened), nil
}
