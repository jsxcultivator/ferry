package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math/big"
	"strings"
	"sync"
	"time"
)

// GenerateTOTPSecret returns a random base32 (RFC 4648, no padding) secret
// suitable for an authenticator app.
func GenerateTOTPSecret() (string, error) {
	raw := make([]byte, 20) // 160 bits, standard for SHA1 TOTP
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(raw), nil
}

// OTPAuthURL builds the otpauth:// URL for QR display.
func OTPAuthURL(issuer, account, secret string) string {
	return fmt.Sprintf("otpauth://totp/%s:%s?secret=%s&issuer=%s&algorithm=SHA1&digits=6&period=30",
		issuer, account, secret, issuer)
}

// totpStep is the RFC 6238 time step, 30 seconds.
const totpStep = 30

// GenerateTOTP computes the 6-digit code for secret at the given step.
func GenerateTOTP(secret string, step int64) (string, error) {
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.ToUpper(secret))
	if err != nil {
		return "", err
	}
	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], uint64(step))
	mac := hmac.New(sha1.New, key)
	mac.Write(buf[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0F
	code := binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7FFFFFFF
	mod := new(big.Int).Exp(big.NewInt(10), big.NewInt(6), nil)
	code = uint32(new(big.Int).Mod(big.NewInt(int64(code)), mod).Int64())
	return fmt.Sprintf("%06d", code), nil
}

// VerifyTOTP checks code against secret at currentStep, allowing ±1 step of
// clock drift, and returns the matched step so the caller can reject replay
// of the same step. lastUsedStep (0 if none yet) blocks re-use.
func VerifyTOTP(secret, code string, currentStep, lastUsedStep int64) (matchedStep int64, ok bool) {
	code = strings.TrimSpace(code)
	if len(code) != 6 {
		return 0, false
	}
	for _, step := range []int64{currentStep, currentStep - 1, currentStep + 1} {
		if step <= lastUsedStep {
			continue // replay prevention
		}
		expected, err := GenerateTOTP(secret, step)
		if err != nil {
			continue
		}
		if subtle.ConstantTimeCompare([]byte(expected), []byte(code)) == 1 {
			return step, true
		}
	}
	return 0, false
}

// CurrentStep returns the current RFC 6238 time step.
func CurrentStep(now time.Time) int64 {
	return now.Unix() / totpStep
}

// Challenge is an opaque, short-lived token binding a pending TOTP login to
// a user, issued after username/password succeed but before the code is
// verified.
type Challenge struct {
	UserID    int64
	ExpiresAt time.Time
	Attempts  int
}

// MaxChallengeAttempts is how many wrong codes a single challenge tolerates
// before it is destroyed and the user must re-enter their password.
const MaxChallengeAttempts = 5

// ChallengeStore holds pending TOTP challenges in memory (5 minute TTL).
type ChallengeStore struct {
	mu   sync.Mutex
	data map[string]Challenge
}

func NewChallengeStore() *ChallengeStore {
	return &ChallengeStore{data: map[string]Challenge{}}
}

func (s *ChallengeStore) Create(userID int64) (string, error) {
	tok, err := randomToken(32)
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data[tok] = Challenge{UserID: userID, ExpiresAt: time.Now().Add(5 * time.Minute)}
	return tok, nil
}

// Attempt looks up a challenge for one verification attempt without
// consuming it. Each call counts as an attempt; once MaxChallengeAttempts is
// reached the challenge is deleted. Call Delete after a successful code.
func (s *ChallengeStore) Attempt(token string) (int64, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.data[token]
	if !ok || time.Now().After(c.ExpiresAt) {
		delete(s.data, token)
		return 0, false
	}
	c.Attempts++
	if c.Attempts >= MaxChallengeAttempts {
		delete(s.data, token)
	} else {
		s.data[token] = c
	}
	return c.UserID, true
}

// Delete removes a challenge (after successful verification).
func (s *ChallengeStore) Delete(token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.data, token)
}

// Consume validates and removes a challenge token (single use).
func (s *ChallengeStore) Consume(token string) (int64, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.data[token]
	delete(s.data, token)
	if !ok || time.Now().After(c.ExpiresAt) {
		return 0, false
	}
	return c.UserID, true
}

func (s *ChallengeStore) Sweep() {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	for k, v := range s.data {
		if now.After(v.ExpiresAt) {
			delete(s.data, k)
		}
	}
}

func randomToken(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}
