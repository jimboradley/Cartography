package db

import (
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func TestChangeSingleUserPasswordKeepsCurrentSessionAndInvalidatesOtherSessions(t *testing.T) {
	initSingleUserPasswordDatabase(t, "", "false")
	if err := CreateSingleUserPassword("current shared password"); err != nil {
		t.Fatal(err)
	}
	expires := time.Now().Add(time.Hour).Unix()
	for _, id := range []string{"current-session", "other-browser", "other-phone"} {
		if err := CreateSession(id, expires); err != nil {
			t.Fatalf("create %s: %v", id, err)
		}
	}

	if err := ChangeSingleUserPassword("current shared password", "replacement shared password", "current-session"); err != nil {
		t.Fatalf("change password: %v", err)
	}
	if _, err := GetSession("current-session"); err != nil {
		t.Fatalf("the submitting session was invalidated: %v", err)
	}
	for _, id := range []string{"other-browser", "other-phone"} {
		if _, err := GetSession(id); err == nil {
			t.Errorf("other session %q was not invalidated", id)
		}
	}
	if err := AuthenticateSingleUserPassword("current shared password"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("old password error = %v, want invalid credentials", err)
	}
	if err := AuthenticateSingleUserPassword("replacement shared password"); err != nil {
		t.Fatalf("new password does not authenticate: %v", err)
	}
}

func TestSingleUserPasswordAndSessionInvalidationSurviveRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "password-change.db")
	t.Setenv("DB_PATH", path)
	t.Setenv("APP_PASSWORD", "")
	t.Setenv("MULTI_USER", "false")
	Init()
	if err := CreateSingleUserPassword("before change password"); err != nil {
		t.Fatal(err)
	}
	if err := CreateSession("keep-session", time.Now().Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	if err := CreateSession("revoke-session", time.Now().Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	if err := ChangeSingleUserPassword("before change password", "after change password", "keep-session"); err != nil {
		t.Fatal(err)
	}
	Close()

	Init()
	defer Close()
	if err := AuthenticateSingleUserPassword("after change password"); err != nil {
		t.Fatalf("new password did not survive restart: %v", err)
	}
	if err := AuthenticateSingleUserPassword("before change password"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("old password after restart error = %v, want invalid credentials", err)
	}
	if _, err := GetSession("keep-session"); err != nil {
		t.Fatalf("current session did not survive restart: %v", err)
	}
	if _, err := GetSession("revoke-session"); err == nil {
		t.Fatal("revoked session survived restart")
	}
}

func TestSingleUserPasswordChangeRequiresSessionToPreserve(t *testing.T) {
	initSingleUserPasswordDatabase(t, "", "false")
	if err := CreateSingleUserPassword("current shared password"); err != nil {
		t.Fatal(err)
	}
	if err := CreateSession("existing-session", time.Now().Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	if err := ChangeSingleUserPassword("current shared password", "replacement password", ""); err == nil {
		t.Fatal("password change without a current session unexpectedly succeeded")
	}
	if err := AuthenticateSingleUserPassword("current shared password"); err != nil {
		t.Fatalf("rejected password change altered the credential: %v", err)
	}
	if _, err := GetSession("existing-session"); err != nil {
		t.Fatalf("rejected password change invalidated a session: %v", err)
	}
}
