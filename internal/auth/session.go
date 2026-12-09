package auth

import (
	"crypto/rand"
	"encoding/hex"
	"time"

	"github.com/jsxcultivator/ferry/internal/store"
)

// SessionManager issues and validates session tokens.
type SessionManager struct {
	db   *store.DB
	ttl  time.Duration
	idle time.Duration
}

func NewSessionManager(db *store.DB, ttl, idle time.Duration) *SessionManager {
	return &SessionManager{db: db, ttl: ttl, idle: idle}
}

// IssuedSession is returned to the caller once; the raw token is only ever
// known here and in the Set-Cookie header. The DB only ever stores its hash.
type IssuedSession struct {
	ID    string
	Token string
	CSRF  string
}

// Create issues a new 256-bit session token for userID.
func (m *SessionManager) Create(userID int64, ip, userAgent string) (*IssuedSession, error) {
	token, err := randomToken(32)
	if err != nil {
		return nil, err
	}
	id, err := randomToken(16)
	if err != nil {
		return nil, err
	}
	csrf, err := randomToken(32)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	s := &store.Session{
		ID:         id,
		UserID:     userID,
		TokenHash:  sha256Hex(token),
		CSRF:       csrf,
		CreatedAt:  now,
		LastSeenAt: now,
		ExpiresAt:  now.Add(m.ttl),
		IP:         ip,
		UserAgent:  userAgent,
	}
	if err := m.db.CreateSession(s); err != nil {
		return nil, err
	}
	return &IssuedSession{ID: id, Token: token, CSRF: csrf}, nil
}

// Validate looks up a raw session token, enforcing absolute and idle expiry.
// It throttles last_seen_at updates to once per minute to avoid a write per
// request.
func (m *SessionManager) Validate(token string) (*store.Session, error) {
	s, err := m.db.GetSessionByTokenHash(sha256Hex(token))
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	if now.After(s.ExpiresAt) {
		_ = m.db.DeleteSession(s.ID)
		return nil, store.ErrNotFound
	}
	if now.Sub(s.LastSeenAt) > m.idle {
		_ = m.db.DeleteSession(s.ID)
		return nil, store.ErrNotFound
	}
	if now.Sub(s.LastSeenAt) > time.Minute {
		_ = m.db.TouchSession(s.ID, now)
		s.LastSeenAt = now
	}
	return s, nil
}

func (m *SessionManager) Revoke(id string) error {
	return m.db.DeleteSession(id)
}

func (m *SessionManager) RevokeOthers(userID int64, keepID string) error {
	return m.db.DeleteOtherSessions(userID, keepID)
}

func (m *SessionManager) List(userID int64) ([]*store.Session, error) {
	return m.db.ListSessionsForUser(userID)
}

// SweepExpired deletes rows past their absolute expiry; run periodically.
func (m *SessionManager) SweepExpired() {
	_ = m.db.DeleteExpiredSessions(time.Now().UTC())
}

func genBytes(n int) ([]byte, error) {
	b := make([]byte, n)
	_, err := rand.Read(b)
	return b, err
}

var _ = hex.EncodeToString
var _ = genBytes
