package domain

import (
	"fmt"
	"strings"
	"time"
)

type Role string

const (
	RoleDirector          Role = "director"
	RoleCoach             Role = "coach"
	RoleDisciplineOfficer Role = "discipline_officer"
)

func (r Role) Valid() bool {
	switch r {
	case RoleDirector, RoleCoach, RoleDisciplineOfficer:
		return true
	default:
		return false
	}
}

type Center struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	District  string    `json:"district"`
	Timezone  string    `json:"timezone"`
	Active    bool      `json:"active"`
	CreatedAt time.Time `json:"created_at"`
}

func (c Center) Validate() error {
	if strings.TrimSpace(c.Name) == "" || strings.TrimSpace(c.District) == "" {
		return fmt.Errorf("%w: center name and district are required", ErrInvalid)
	}
	if c.Timezone == "" {
		return fmt.Errorf("%w: center timezone is required", ErrInvalid)
	}
	if _, err := time.LoadLocation(c.Timezone); err != nil {
		return fmt.Errorf("%w: invalid timezone: %v", ErrInvalid, err)
	}
	return nil
}

type User struct {
	ID           int64     `json:"id"`
	CenterID     int64     `json:"center_id"`
	Email        string    `json:"email"`
	DisplayName  string    `json:"display_name"`
	Role         Role      `json:"role"`
	PasswordHash string    `json:"-"`
	Active       bool      `json:"active"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

func (u User) Validate() error {
	if u.CenterID <= 0 || !strings.Contains(u.Email, "@") || strings.TrimSpace(u.DisplayName) == "" {
		return fmt.Errorf("%w: user identity is incomplete", ErrInvalid)
	}
	if !u.Role.Valid() {
		return fmt.Errorf("%w: unsupported role %q", ErrInvalid, u.Role)
	}
	return nil
}

type Session struct {
	ID         int64      `json:"id"`
	UserID     int64      `json:"user_id"`
	TokenHash  string     `json:"-"`
	ExpiresAt  time.Time  `json:"expires_at"`
	RevokedAt  *time.Time `json:"revoked_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	LastSeenAt time.Time  `json:"last_seen_at"`
}

func (s Session) ActiveAt(now time.Time) bool {
	return s.RevokedAt == nil && now.Before(s.ExpiresAt)
}

type Principal struct {
	SessionID int64 `json:"session_id"`
	User
}

// SessionSnapshot tracks a repeatedly validated bearer token for the
// authentication service's in-process fast path.
type SessionSnapshot struct {
	TokenHash string
	Principal Principal
	Uses      int
}

func (p Principal) HasRole(roles ...Role) bool {
	for _, role := range roles {
		if p.Role == role {
			return true
		}
	}
	return false
}
