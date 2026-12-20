package auth

import (
	"testing"
	"time"

	"dropdock/server/internal/storage"
)

func TestJWTSignVerifyRestartAndRevoke(t *testing.T) {
	dataDir := t.TempDir()
	db, err := storage.Open(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.EnsureDefaults("Test"); err != nil {
		t.Fatal(err)
	}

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
	if err := svc.ValidateAdminClaims(claims); err != nil {
		t.Fatalf("expected valid admin claims, got %v", err)
	}

	// Tampered token must fail
	if _, err := svc.ParseToken(tok + "x"); err == nil {
		t.Fatalf("expected tampered token to be rejected")
	}

	// Simulating server/container restart: new Service instance gets a fresh bootID.
	restartedSvc, _, err := NewService(db, "", "", nil, 10)
	if err != nil {
		t.Fatal(err)
	}
	claimsAfterRestart, err := restartedSvc.ParseToken(tok)
	if err != nil {
		t.Fatalf("signature should still parse: %v", err)
	}
	if err := restartedSvc.ValidateAdminClaims(claimsAfterRestart); err == nil {
		t.Fatalf("expected old admin token to be invalidated after server restart by default")
	}

	// When invalidate_on_restart is disabled, old token remains valid until expiry.
	_, err = db.UpdateRuntimeSettings(func(st *storage.RuntimeSettings) {
		st.InvalidateOnRestart = false
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := restartedSvc.ValidateAdminClaims(claimsAfterRestart); err != nil {
		t.Fatalf("expected token to pass when invalidate_on_restart=false, got %v", err)
	}

	// Revoke all admin tokens (or password change) must immediately invalidate it.
	if err := restartedSvc.RevokeAllAdminTokens(); err != nil {
		t.Fatal(err)
	}
	if err := restartedSvc.ValidateAdminClaims(claimsAfterRestart); err == nil {
		t.Fatalf("expected revoked admin token to be rejected")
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
