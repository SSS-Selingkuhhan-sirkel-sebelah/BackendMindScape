package users

import (
	"time"

	"github.com/google/uuid"
)

// AuthSession memetakan tabel "auth_sessions": refresh token perangkat.
// Yang disimpan hanya hash token, bukan token asli.
type AuthSession struct {
	ID               uuid.UUID  `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	UserID           uuid.UUID  `gorm:"type:uuid;not null;index:idx_auth_sessions_user" json:"user_id"`
	RefreshTokenHash string     `gorm:"not null;uniqueIndex" json:"-"`
	UserAgent        *string    `json:"user_agent,omitempty"`
	ExpiresAt        time.Time  `gorm:"not null" json:"expires_at"`
	RevokedAt        *time.Time `json:"revoked_at,omitempty"`
	CreatedAt        time.Time  `gorm:"not null;default:now()" json:"created_at"`

	User User `gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE" json:"user,omitempty"`
}

func (AuthSession) TableName() string { return "auth_sessions" }
