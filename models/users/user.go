package users

import (
	"time"

	"github.com/google/uuid"
)

// User memetakan tabel "users": identitas, sesi, dan consent.
// Aturan CHECK (users_real_account_chk, users_demo_expiry_chk) ditegakkan di schema.sql.
type User struct {
	ID            uuid.UUID  `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	Email         *string    `gorm:"type:citext;uniqueIndex" json:"email,omitempty"`
	PasswordHash  *string    `gorm:"column:password_hash" json:"-"` // argon2/bcrypt, NULL untuk akun demo
	DisplayName   string     `gorm:"not null" json:"display_name"`
	Timezone      string     `gorm:"not null;default:Asia/Jakarta" json:"timezone"`
	IsDemo        bool       `gorm:"not null;default:false" json:"is_demo"`
	DemoExpiresAt *time.Time `json:"demo_expires_at,omitempty"`
	OnboardedAt   *time.Time `json:"onboarded_at,omitempty"`
	CreatedAt     time.Time  `gorm:"not null;default:now()" json:"created_at"`
	UpdatedAt     time.Time  `gorm:"not null;default:now()" json:"updated_at"`
}

// TableName memastikan nama tabel sesuai schema.sql.
func (User) TableName() string { return "users" }
