package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/11DingKing/youth-football-pathway/internal/domain"
)

const userColumns = `id, center_id, email, display_name, role, password_hash, active, created_at, updated_at`

func (s *Store) CreateUser(ctx context.Context, user domain.User) (domain.User, error) {
	result, err := s.db.ExecContext(ctx, `INSERT INTO users(
        center_id, email, display_name, role, password_hash, active, created_at, updated_at
    ) VALUES(?, ?, ?, ?, ?, 1, ?, ?)`, user.CenterID, strings.ToLower(strings.TrimSpace(user.Email)),
		user.DisplayName, user.Role, user.PasswordHash, stamp(user.CreatedAt), stamp(user.UpdatedAt))
	if err != nil {
		return domain.User{}, mapError("create user", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return domain.User{}, fmt.Errorf("user id: %w", err)
	}
	created, err := scanUser(s.db.QueryRowContext(ctx, `SELECT `+userColumns+` FROM users WHERE id = ?`, id))
	if err != nil {
		return domain.User{}, mapError("read created user", err)
	}
	created.PasswordHash = ""
	return created, nil
}

func (s *Store) Bootstrap(ctx context.Context, centerName, district, timezone, email string, role domain.Role, passwordHash string, now time.Time) (domain.User, error) {
	var userID int64
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx, `INSERT INTO centers(name, district, timezone, active, created_at)
            VALUES(?, ?, ?, 1, ?) ON CONFLICT(name, district) DO NOTHING`, centerName, district, timezone, stamp(now))
		if err != nil {
			return mapError("bootstrap center", err)
		}
		_, _ = result.RowsAffected()
		var centerID int64
		if err := tx.QueryRowContext(ctx, `SELECT id FROM centers WHERE name = ? AND district = ?`, centerName, district).Scan(&centerID); err != nil {
			return mapError("find bootstrap center", err)
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO users(center_id, email, display_name, role, password_hash, active, created_at, updated_at)
            VALUES(?, ?, 'System Director', ?, ?, 1, ?, ?) ON CONFLICT(email) DO NOTHING`,
			centerID, strings.ToLower(email), role, passwordHash, stamp(now), stamp(now))
		if err != nil {
			return mapError("bootstrap user", err)
		}
		if err := tx.QueryRowContext(ctx, `SELECT id FROM users WHERE email = ?`, strings.ToLower(email)).Scan(&userID); err != nil {
			return mapError("find bootstrap user", err)
		}
		return nil
	})
	if err != nil {
		return domain.User{}, err
	}
	user, err := scanUser(s.db.QueryRowContext(ctx, `SELECT `+userColumns+` FROM users WHERE id = ?`, userID))
	return user, mapError("read bootstrap user", err)
}

func (s *Store) FindUserByEmail(ctx context.Context, email string) (domain.User, error) {
	user, err := scanUser(s.db.QueryRowContext(ctx, `SELECT `+userColumns+` FROM users WHERE email = ?`, strings.ToLower(strings.TrimSpace(email))))
	return user, mapError("find user by email", err)
}

func (s *Store) CreateSession(ctx context.Context, userID int64, tokenHash string, expiresAt, now time.Time) (domain.Session, error) {
	result, err := s.db.ExecContext(ctx, `INSERT INTO sessions(user_id, token_hash, expires_at, revoked_at, created_at, last_seen_at)
        VALUES(?, ?, ?, NULL, ?, ?)`, userID, tokenHash, stamp(expiresAt), stamp(now), stamp(now))
	if err != nil {
		return domain.Session{}, mapError("create session", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return domain.Session{}, fmt.Errorf("session id: %w", err)
	}
	return domain.Session{ID: id, UserID: userID, TokenHash: tokenHash, ExpiresAt: expiresAt, CreatedAt: now, LastSeenAt: now}, nil
}

func (s *Store) ResolveSession(ctx context.Context, tokenHash string, now time.Time) (domain.Principal, error) {
	row := s.db.QueryRowContext(ctx, `SELECT s.id, s.expires_at, s.revoked_at,
        u.id, u.center_id, u.email, u.display_name, u.role, u.password_hash, u.active, u.created_at, u.updated_at
        FROM sessions s JOIN users u ON u.id = s.user_id
        WHERE s.token_hash = ?`, tokenHash)
	var principal domain.Principal
	var expires string
	var revoked sql.NullString
	var role string
	var active int
	var created, updated string
	err := row.Scan(&principal.SessionID, &expires, &revoked, &principal.ID, &principal.CenterID,
		&principal.Email, &principal.DisplayName, &role, &principal.PasswordHash, &active, &created, &updated)
	if err != nil {
		return domain.Principal{}, mapError("resolve session", err)
	}
	principal.Role = domain.Role(role)
	principal.Active = active == 1
	principal.CreatedAt, err = parseStamp(created)
	if err != nil {
		return domain.Principal{}, err
	}
	principal.UpdatedAt, err = parseStamp(updated)
	if err != nil {
		return domain.Principal{}, err
	}
	expiry, err := parseStamp(expires)
	if err != nil {
		return domain.Principal{}, err
	}
	if !principal.Active || revoked.Valid || !now.Before(expiry) {
		return domain.Principal{}, fmt.Errorf("resolve session: %w", domain.ErrExpired)
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE sessions SET last_seen_at = ? WHERE id = ? AND revoked_at IS NULL`, stamp(now), principal.SessionID); err != nil {
		return domain.Principal{}, mapError("touch session", err)
	}
	principal.PasswordHash = ""
	return principal, nil
}

func (s *Store) RevokeSession(ctx context.Context, sessionID int64, now time.Time) error {
	result, err := s.db.ExecContext(ctx, `UPDATE sessions SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL`, stamp(now), sessionID)
	if err != nil {
		return mapError("revoke session", err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("revoke session affected rows: %w", err)
	}
	if count == 0 {
		return fmt.Errorf("revoke session: %w", domain.ErrNotFound)
	}
	return nil
}

func (s *Store) RevokeExpiredSessions(ctx context.Context, now time.Time) (int64, error) {
	result, err := s.db.ExecContext(ctx, `UPDATE sessions SET revoked_at = ? WHERE revoked_at IS NULL AND expires_at <= ?`, stamp(now), stamp(now))
	if err != nil {
		return 0, mapError("revoke expired sessions", err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("expired session affected rows: %w", err)
	}
	return count, nil
}
