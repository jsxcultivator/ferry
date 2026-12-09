package auth

import (
	"testing"
	"time"
)

func TestHashVerifyPassword(t *testing.T) {
	hash, err := HashPassword("correct-password-123")
	if err != nil {
		t.Fatal(err)
	}
	if !VerifyPassword(hash, "correct-password-123") {
		t.Fatal("expected verify to succeed")
	}
	if VerifyPassword(hash, "wrong-password") {
		t.Fatal("expected verify to fail for wrong password")
	}
}

func TestVerifyPassword_MalformedHash(t *testing.T) {
	if VerifyPassword("not-a-hash", "anything") {
		t.Fatal("expected false for malformed hash")
	}
}

// RFC 6238 Appendix B test vectors (SHA1, 8-digit truncated to standard
// 30s step semantics -- here we verify our 6-digit generator is at least
// internally consistent and deterministic for a known key/step, since the
// official vectors use 8 digits; we additionally check determinism and the
// ±1 step window / replay behavior which is what ferry actually relies on).
func TestTOTP_DeterministicAndWindow(t *testing.T) {
	secret, err := GenerateTOTPSecret()
	if err != nil {
		t.Fatal(err)
	}
	step := CurrentStep(time.Now())
	code, err := GenerateTOTP(secret, step)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := VerifyTOTP(secret, code, step, 0); !ok {
		t.Fatal("expected current-step code to verify")
	}
	codePrev, _ := GenerateTOTP(secret, step-1)
	if _, ok := VerifyTOTP(secret, codePrev, step, 0); !ok {
		t.Fatal("expected previous-step code to verify within window")
	}
	codeFar, _ := GenerateTOTP(secret, step-5)
	if _, ok := VerifyTOTP(secret, codeFar, step, 0); ok {
		t.Fatal("expected far-step code to be rejected")
	}
}

func TestTOTP_ReplayPrevention(t *testing.T) {
	secret, _ := GenerateTOTPSecret()
	step := CurrentStep(time.Now())
	code, _ := GenerateTOTP(secret, step)
	matched, ok := VerifyTOTP(secret, code, step, 0)
	if !ok {
		t.Fatal("expected first use to succeed")
	}
	if _, ok := VerifyTOTP(secret, code, step, matched); ok {
		t.Fatal("expected replay of the same step to be rejected")
	}
}

func TestLoginLimiter(t *testing.T) {
	l := NewLoginLimiter(3, 100*time.Millisecond)
	key := "1.2.3.4"
	for i := 0; i < 3; i++ {
		if ok, _ := l.Allow(key); !ok {
			t.Fatalf("attempt %d should be allowed", i)
		}
		l.RecordFailure(key)
	}
	if ok, retry := l.Allow(key); ok || retry <= 0 {
		t.Fatalf("expected lockout after max fails, ok=%v retry=%v", ok, retry)
	}
	time.Sleep(150 * time.Millisecond)
	if ok, _ := l.Allow(key); !ok {
		t.Fatal("expected lockout to clear after the window")
	}
}

func TestLoginLimiter_SuccessClears(t *testing.T) {
	l := NewLoginLimiter(2, time.Minute)
	key := "u:alice"
	l.RecordFailure(key)
	l.RecordSuccess(key)
	l.RecordFailure(key)
	if ok, _ := l.Allow(key); !ok {
		t.Fatal("success should have reset the failure count")
	}
}

func TestChallengeStore(t *testing.T) {
	cs := NewChallengeStore()
	tok, err := cs.Create(42)
	if err != nil {
		t.Fatal(err)
	}
	id, ok := cs.Consume(tok)
	if !ok || id != 42 {
		t.Fatalf("consume = %d, %v", id, ok)
	}
	if _, ok := cs.Consume(tok); ok {
		t.Fatal("expected single-use challenge")
	}
}
