package focus

import (
	"time"

	"github.com/ehanz12/BackendMindScape/models/users"
	"github.com/google/uuid"
)

// FocusNote memetakan tabel "focus_notes". Isi catatan disimpan dalam bentuk
// ciphertext AES-256-GCM (kolom note_cipher), tidak pernah dikirim ke AI Coach,
// memiliki masa retensi (expires_at), dan terikat consent `focus_notes`.
type FocusNote struct {
	ID         uuid.UUID  `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	UserID     uuid.UUID  `gorm:"type:uuid;not null;uniqueIndex:focus_notes_user_id_for_date_key,priority:1" json:"user_id"`
	ForDate    time.Time  `gorm:"type:date;not null;uniqueIndex:focus_notes_user_id_for_date_key,priority:2" json:"for_date"`
	SessionID  *uuid.UUID `gorm:"type:uuid" json:"session_id,omitempty"`
	NoteCipher string     `gorm:"column:note_cipher;type:text;not null" json:"-"`
	ExpiresAt  time.Time  `gorm:"not null;index:idx_focus_notes_expires" json:"expires_at"`
	CreatedAt  time.Time  `gorm:"not null;default:now()" json:"created_at"`
	UpdatedAt  time.Time  `gorm:"not null;default:now()" json:"updated_at"`

	User *users.User `gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE" json:"user,omitempty"`
}

func (FocusNote) TableName() string { return "focus_notes" }
