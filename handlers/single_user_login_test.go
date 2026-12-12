package handlers

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"shopping-list/db"

	"github.com/gofiber/fiber/v2"
)

func singleUserAuthApp() *fiber.App {
	app := fiber.New()
	app.Get("/login", LoginPage)
	app.Post("/login", Login)
	app.Use(AuthMiddleware)
	app.Get("/protected", func(c *fiber.Ctx) error { return c.SendString("signed in") })
	return app
}

func TestAuthDisabledSkipsSingleUserLoginAndSetupFlow(t *testing.T) {
	t.Setenv("MULTI_USER", "false")
	t.Setenv("DISABLE_AUTH", "true")
	t.Setenv("APP_PASSWORD", "")
	initTestDatabase(t)
	app := singleUserAuthApp()

	page := authDo(t, app, "", http.MethodGet, "/login", nil, nil)
	if page.status != http.StatusFound || page.location != "/" {
		t.Fatalf("auth-disabled login page: status=%d location=%q", page.status, page.location)
	}

	post := authDo(t, app, "", http.MethodPost, "/login", url.Values{"password": {"anything"}}, nil)
	if post.status != http.StatusFound || post.location != "/" || post.header.Get("Set-Cookie") != "" {
		t.Fatalf("auth-disabled login submission: status=%d location=%q cookie=%q", post.status, post.location, post.header.Get("Set-Cookie"))
	}

	if configured, err := db.SingleUserPasswordConfigured(); err != nil || configured {
		t.Fatalf("auth-disabled login unexpectedly changed credentials: configured=%v err=%v", configured, err)
	}
}

func TestFreshSingleUserInstallIsDirectedToFirstRunSetup(t *testing.T) {
	t.Setenv("MULTI_USER", "false")
	t.Setenv("APP_PASSWORD", "")
	initTestDatabase(t)
	app := singleUserAuthApp()

	page := authDo(t, app, "", http.MethodGet, "/login", nil, nil)
	if page.status != http.StatusFound || page.location != "/setup" {
		t.Fatalf("fresh login page: status=%d location=%q", page.status, page.location)
	}

	post := authDo(t, app, "", http.MethodPost, "/login", url.Values{"password": {"anything"}}, nil)
	if post.status != http.StatusFound || post.location != "/setup" || post.header.Get("Set-Cookie") != "" {
		t.Fatalf("fresh login submission: status=%d location=%q cookie=%q", post.status, post.location, post.header.Get("Set-Cookie"))
	}
}

func TestSingleUserLoginUsesMigratedCredentialAndPreservesCookieContract(t *testing.T) {
	t.Setenv("MULTI_USER", "false")
	t.Setenv("APP_PASSWORD", "legacy shared password")
	initTestDatabase(t)
	app := singleUserAuthApp()

	bad := authDo(t, app, "", http.MethodPost, "/login", url.Values{"password": {"wrong password"}}, nil)
	if bad.status != http.StatusFound || bad.location != "/login?error=1" || bad.header.Get("Set-Cookie") != "" {
		t.Fatalf("incorrect password: status=%d location=%q cookie=%q", bad.status, bad.location, bad.header.Get("Set-Cookie"))
	}

	// APP_PASSWORD is now only a migration input. Changing it after startup
	// must not change the credential used for subsequent logins.
	t.Setenv("APP_PASSWORD", "changed environment password")
	ok := authDo(t, app, "", http.MethodPost, "/login", url.Values{"password": {"legacy shared password"}}, map[string]string{"X-Forwarded-Proto": "https"})
	if ok.status != http.StatusFound || ok.location != "/" {
		t.Fatalf("migrated password login: status=%d location=%q", ok.status, ok.location)
	}

	cookie := ok.header.Get("Set-Cookie")
	// net/http serializes cookie attributes using lowercase "secure".
	cookieAttributes := strings.ToLower(cookie)
	for _, expected := range []string{strings.ToLower(SessionCookieName + "="), "httponly", "secure", "samesite=lax", "path=/"} {
		if !strings.Contains(cookieAttributes, expected) {
			t.Fatalf("session cookie %q does not contain %q (case-insensitive)", cookie, expected)
		}
	}
	sessionID := strings.TrimPrefix(strings.SplitN(cookie, ";", 2)[0], SessionCookieName+"=")
	if _, err := db.GetSession(sessionID); err != nil {
		t.Fatalf("successful login did not persist its session: %v", err)
	}

	changed := authDo(t, app, "", http.MethodPost, "/login", url.Values{"password": {"changed environment password"}}, nil)
	if changed.status != http.StatusFound || changed.location != "/login?error=1" || changed.header.Get("Set-Cookie") != "" {
		t.Fatalf("changed environment password unexpectedly authenticated: status=%d location=%q", changed.status, changed.location)
	}
}

func TestExistingSingleUserSessionRemainsValidWhenCredentialIsUnconfigured(t *testing.T) {
	t.Setenv("MULTI_USER", "false")
	t.Setenv("APP_PASSWORD", "")
	initTestDatabase(t)
	app := singleUserAuthApp()

	// This models a session created by an older installation. Login gating
	// must not invalidate a valid session while setup/upgrade is in progress.
	sessionID := generateSessionID()
	if err := db.CreateSession(sessionID, time.Now().Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	result := authDo(t, app, sessionID, http.MethodGet, "/protected", nil, nil)
	if result.status != http.StatusOK || result.body != "signed in" {
		t.Fatalf("existing session: status=%d body=%q location=%q", result.status, result.body, result.location)
	}
	if _, err := db.GetSession(sessionID); err != nil {
		t.Fatalf("existing session was removed: %v", err)
	}
}
