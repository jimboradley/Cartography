package handlers

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"shopping-list/db"
)

func TestSingleUserCanChangeSharedPasswordFromSettings(t *testing.T) {
	t.Setenv("MULTI_USER", "false")
	t.Setenv("APP_PASSWORD", "")
	initTestDatabase(t)
	originalLimiter := loginLimiter
	loginLimiter = nil
	t.Cleanup(func() { loginLimiter = originalLimiter })

	if err := db.CreateSingleUserPassword("current shared password"); err != nil {
		t.Fatal(err)
	}
	expires := time.Now().Add(time.Hour).Unix()
	for _, id := range []string{"current-browser", "other-browser"} {
		if err := db.CreateSession(id, expires); err != nil {
			t.Fatalf("create session %s: %v", id, err)
		}
	}
	app := authApp()
	change := func(current, next, confirmation string, headers map[string]string) authResult {
		return authDo(t, app, "current-browser", http.MethodPost, "/account/password", url.Values{
			"current_password": {current},
			"new_password": {next},
			"confirm_password": {confirmation},
		}, headers)
	}

	if r := change("current shared password", "replacement password", "different password", nil); !strings.Contains(r.location, "password_error=mismatch") {
		t.Fatalf("confirmation mismatch: %d %q", r.status, r.location)
	}
	if r := change("wrong current password", "replacement password", "replacement password", nil); !strings.Contains(r.location, "password_error=wrong_current") {
		t.Fatalf("wrong current password: %d %q", r.status, r.location)
	}
	if r := change("current shared password", "short", "short", nil); !strings.Contains(r.location, "password_error=too_short") {
		t.Fatalf("short new password: %d %q", r.status, r.location)
	}
	longPassword := strings.Repeat("x", db.MaxPasswordBytes+1)
	if r := change("current shared password", longPassword, longPassword, nil); !strings.Contains(r.location, "password_error=too_long") {
		t.Fatalf("overlong new password: %d %q", r.status, r.location)
	}
	if r := change("current shared password", "replacement password", "replacement password", map[string]string{"Sec-Fetch-Site": "cross-site"}); r.status != http.StatusForbidden {
		t.Fatalf("cross-site password change status = %d, want forbidden", r.status)
	}
	if err := db.AuthenticateSingleUserPassword("current shared password"); err != nil {
		t.Fatalf("a rejected change altered the password: %v", err)
	}
	if _, err := db.GetSession("other-browser"); err != nil {
		t.Fatalf("a rejected change invalidated another session: %v", err)
	}

	if r := change("current shared password", "replacement password", "replacement password", nil); r.status != http.StatusSeeOther || r.location != "/?password_notice=changed" {
		t.Fatalf("successful password change: %d %q", r.status, r.location)
	}
	if err := db.AuthenticateSingleUserPassword("current shared password"); !errors.Is(err, db.ErrInvalidCredentials) {
		t.Fatalf("old password error = %v, want invalid credentials", err)
	}
	if err := db.AuthenticateSingleUserPassword("replacement password"); err != nil {
		t.Fatalf("new password does not work: %v", err)
	}
	if _, err := db.GetSession("current-browser"); err != nil {
		t.Fatalf("the current browser session was invalidated: %v", err)
	}
	if _, err := db.GetSession("other-browser"); err == nil {
		t.Fatal("another browser session was not invalidated")
	}
}


// TestSingleUserPasswordChangeReturnsToOriginatingList verifies both successful
// and failed changes return to the list Settings page, while rejecting arbitrary
// redirect destinations supplied by a forged form.
func TestSingleUserPasswordChangeReturnsToOriginatingList(t *testing.T) {
	t.Setenv("MULTI_USER", "false")
	t.Setenv("APP_PASSWORD", "")
	initTestDatabase(t)
	originalLimiter := loginLimiter
	loginLimiter = nil
	t.Cleanup(func() { loginLimiter = originalLimiter })

	if err := db.CreateSingleUserPassword("current shared password"); err != nil {
		t.Fatal(err)
	}
	if err := db.CreateSession("list-browser", time.Now().Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	app := authApp()
	change := func(current, next, confirmation, returnTo string) authResult {
		return authDo(t, app, "list-browser", http.MethodPost, "/account/password", url.Values{
			"current_password": {current},
			"new_password": {next},
			"confirm_password": {confirmation},
			"return_to_list_id": {returnTo},
		}, nil)
	}

	if r := change("wrong current password", "replacement password", "replacement password", "42"); r.status != http.StatusSeeOther || r.location != "/lists/42?password_error=wrong_current" {
		t.Fatalf("failed list password change: %d %q", r.status, r.location)
	}
	if r := change("current shared password", "replacement password", "replacement password", "42"); r.status != http.StatusSeeOther || r.location != "/lists/42?password_notice=changed" {
		t.Fatalf("successful list password change: %d %q", r.status, r.location)
	}
	if r := change("replacement password", "another replacement", "another replacement", "https://evil.example"); r.status != http.StatusSeeOther || r.location != "/?password_notice=changed" {
		t.Fatalf("untrusted return destination was not rejected: %d %q", r.status, r.location)
	}
}
