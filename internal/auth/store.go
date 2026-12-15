package auth

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"time"
)

const SessionTTL = 12 * time.Hour

var ErrNotFound = errors.New("not found")

type User struct {
	ID       int64
	Username string
}

type Session struct {
	User User
	CSRF string
}

type Store struct{ DB *sql.DB }

// dummyHash equalizes login timing when the username does not exist.
var dummyHash, _ = HashPassword("t11n-dummy-password")

// Authenticate checks a username/password pair.
func (s *Store) Authenticate(ctx context.Context, username, password string) (User, error) {
	var u User
	var hash string
	err := s.DB.QueryRowContext(ctx,
		`SELECT id, username, password_hash FROM users WHERE username = ?`, username).Scan(&u.ID, &u.Username, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		VerifyPassword(password, dummyHash)
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, err
	}
	ok, err := VerifyPassword(password, hash)
	if err != nil {
		return User{}, err
	}
	if !ok {
		return User{}, ErrNotFound
	}
	return u, nil
}

// SetPassword creates the user or replaces its password, and ends its sessions.
func (s *Store) SetPassword(ctx context.Context, username, password string) error {
	hash, err := HashPassword(password)
	if err != nil {
		return err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT INTO users (username, password_hash, created_at) VALUES (?, ?, ?)
		ON CONFLICT(username) DO UPDATE SET password_hash = excluded.password_hash`,
		username, hash, time.Now().Unix()); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM sessions WHERE user_id = (SELECT id FROM users WHERE username = ?)`, username); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) UserCount(ctx context.Context) (int, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&n)
	return n, err
}

func hashToken(t string) string {
	h := sha256.Sum256([]byte(t))
	return hex.EncodeToString(h[:])
}

// CreateSession stores only the token's hash, so a leaked DB cannot be replayed.
func (s *Store) CreateSession(ctx context.Context, userID int64) (token, csrf string, err error) {
	token, csrf = RandomToken(32), RandomToken(32)
	now := time.Now()
	_, err = s.DB.ExecContext(ctx,
		`INSERT INTO sessions (token_hash, user_id, csrf, expires_at, created_at) VALUES (?, ?, ?, ?, ?)`,
		hashToken(token), userID, csrf, now.Add(SessionTTL).Unix(), now.Unix())
	return token, csrf, err
}

func (s *Store) LookupSession(ctx context.Context, token string) (Session, error) {
	var sess Session
	err := s.DB.QueryRowContext(ctx, `SELECT u.id, u.username, s.csrf FROM sessions s
		JOIN users u ON u.id = s.user_id WHERE s.token_hash = ? AND s.expires_at > ?`,
		hashToken(token), time.Now().Unix()).Scan(&sess.User.ID, &sess.User.Username, &sess.CSRF)
	if errors.Is(err, sql.ErrNoRows) {
		return sess, ErrNotFound
	}
	return sess, err
}

func (s *Store) DeleteSession(ctx context.Context, token string) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, hashToken(token))
	return err
}

func (s *Store) PurgeExpired(ctx context.Context) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= ?`, time.Now().Unix())
	return err
}

// Audit records a state-changing action.
func (s *Store) Audit(ctx context.Context, userID int64, action, target, ip string) error {
	_, err := s.DB.ExecContext(ctx,
		`INSERT INTO audit_log (user_id, action, target, ip, created_at) VALUES (?, ?, ?, ?, ?)`,
		userID, action, target, ip, time.Now().Unix())
	return err
}

// --- 2FA & account ------------------------------------------------------

func (s *Store) TOTPSecret(ctx context.Context, userID int64) (string, error) {
	var sec string
	err := s.DB.QueryRowContext(ctx, `SELECT totp_secret FROM users WHERE id = ?`, userID).Scan(&sec)
	return sec, err
}

func (s *Store) SetTOTPSecret(ctx context.Context, userID int64, secret string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE users SET totp_secret = ? WHERE id = ?`, secret, userID)
	return err
}

// CheckPassword verifies a user's current password.
func (s *Store) CheckPassword(ctx context.Context, userID int64, pw string) (bool, error) {
	var hash string
	if err := s.DB.QueryRowContext(ctx, `SELECT password_hash FROM users WHERE id = ?`, userID).Scan(&hash); err != nil {
		return false, err
	}
	return VerifyPassword(pw, hash)
}

// ChangePassword sets a new password and ends every other session.
func (s *Store) ChangePassword(ctx context.Context, userID int64, pw, keepToken string) error {
	hash, err := HashPassword(pw)
	if err != nil {
		return err
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE users SET password_hash = ? WHERE id = ?`, hash, userID); err != nil {
		return err
	}
	return s.RevokeOtherSessions(ctx, userID, keepToken)
}

func (s *Store) RevokeOtherSessions(ctx context.Context, userID int64, keepToken string) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ? AND token_hash <> ?`, userID, hashToken(keepToken))
	return err
}

func (s *Store) SessionCount(ctx context.Context, userID int64) int {
	var n int
	s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM sessions WHERE user_id = ? AND expires_at > ?`, userID, time.Now().Unix()).Scan(&n)
	return n
}
