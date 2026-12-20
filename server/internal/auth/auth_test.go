package auth

import (
	"testing"
	"time"

	"dropdock/server/internal/storage"
)

func TestJWTSignAndVerify(t *testing.T) {
	db, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	svc, genPW, err := NewService(db, "", "secret123", nil, 10)
	if err != nil {
		t.Fatal(err)
	}
	if genPW != "" {
		t.Fatalf("expected empty generated password when initial password provided")
	}

	ok, err := svc.VerifyAdminPassword("secret123")
	if err != nil || !ok {
		t.Fatalf("expected password verify true, got ok=%v err=%v", ok, err)
	}

	tok, _, err := svc.IssueAdminToken(time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	claims, err := svc.ParseToken(tok)
	if err != nil {
		t.Fatal(err)
	}
	if claims.Role != RoleAdmin {
		t.Fatalf("expected role=%s, got %s", RoleAdmin, claims.Role)
	}

	// Tampered token must fail
	if _, err := svc.ParseToken(tok + "x"); err == nil {
		t.Fatalf("expected tampered token to be rejected")
	}
}

func TestRateLimiter(t *testing.T) {
	rl := NewRateLimiter(2, time.Minute)
	if !rl.Allow("1.2.3.4") || !rl.Allow("1.2.3.4") {
		t.Fatal("first 2 requests should pass")
	}
	if rl.Allow("1.2.3.4") {
		t.Fatal("3rd request within window should be limited")
	}
}
