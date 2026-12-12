package handlers

import (
	"encoding/json"
	"html/template"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"shopping-list/db"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/template/html/v2"
)

func firstRunSetupApp() *fiber.App {
	engine := html.New("../templates", ".html")
	engine.AddFuncMap(template.FuncMap{
		"asset": func(path string) string { return "/static/" + path },
		"toJSON": func(v interface{}) template.JS {
			b, err := json.Marshal(v)
			if err != nil { return template.JS("{}") }
			return template.JS(b)
		},
	})
	app := fiber.New(fiber.Config{Views: engine})
	app.Get("/login", FirstRunSetupPageOrLogin)
	app.Post("/login", FirstRunSetupLogin)
	app.Get("/setup", FirstRunSetupPage)
	app.Post("/setup", FirstRunSetup)
	return app
}

func TestFirstRunSetupFlow(t *testing.T) {
	t.Setenv("MULTI_USER", "false")
	t.Setenv("DISABLE_AUTH", "false")
	initTestDatabase(t)
	app := firstRunSetupApp()

	if r := authDo(t, app, "", http.MethodGet, "/login", nil, nil); r.status != http.StatusFound || r.location != "/setup" {
		t.Fatalf("fresh install login route = %d %q, want redirect to setup", r.status, r.location)
	}
	page := authDo(t, app, "", http.MethodGet, "/setup", nil, nil)
	if page.status != http.StatusOK || !strings.Contains(page.body, "Create your administrator password") {
		t.Fatalf("setup page = %d: %s", page.status, page.body)
	}
	if r := authDo(t, app, "", http.MethodPost, "/setup", url.Values{"password": {"short"}, "confirm_password": {"short"}}, nil); r.location != "/setup?error=password_too_short" {
		t.Fatalf("short password = %d %q", r.status, r.location)
	}
	if r := authDo(t, app, "", http.MethodPost, "/setup", url.Values{"password": {"a sufficiently long password"}, "confirm_password": {"does not match"}}, nil); r.location != "/setup?error=password_mismatch" {
		t.Fatalf("mismatched password = %d %q", r.status, r.location)
	}
	if r := authDo(t, app, "", http.MethodPost, "/setup", url.Values{"password": {strings.Repeat("x", db.MaxPasswordBytes+1)}, "confirm_password": {strings.Repeat("x", db.MaxPasswordBytes+1)}}, nil); r.location != "/setup?error=password_too_long" {
		t.Fatalf("overlong password = %d %q", r.status, r.location)
	}

	password := "a sufficiently long password"
	created := authDo(t, app, "", http.MethodPost, "/setup", url.Values{"password": {password}, "confirm_password": {password}}, nil)
	if created.status != http.StatusFound || created.location != "/" || created.header.Get("Set-Cookie") == "" {
		t.Fatalf("successful setup = %d %q cookie=%q", created.status, created.location, created.header.Get("Set-Cookie"))
	}
	configured, err := db.SingleUserPasswordConfigured()
	if err != nil || !configured {
		t.Fatalf("credential configured = %v (%v)", configured, err)
	}
	if r := authDo(t, app, "", http.MethodGet, "/setup", nil, nil); r.status != http.StatusFound || r.location != "/login" {
		t.Fatalf("setup remained available after initialization: %d %q", r.status, r.location)
	}
	if r := authDo(t, app, "", http.MethodPost, "/setup", url.Values{"password": {"another valid password"}, "confirm_password": {"another valid password"}}, nil); r.status != http.StatusFound || r.location != "/login" {
		t.Fatalf("repeat setup was not rejected: %d %q", r.status, r.location)
	}
	if err := db.AuthenticateSingleUserPassword(password); err != nil {
		t.Fatalf("created password cannot authenticate: %v", err)
	}
	if err := db.AuthenticateSingleUserPassword("another valid password"); err == nil {
		t.Fatal("a later setup attempt replaced the initial password")
	}
}

func TestFirstRunSetupRejectsCrossOriginPosts(t *testing.T) {
	t.Setenv("MULTI_USER", "false")
	t.Setenv("DISABLE_AUTH", "false")
	initTestDatabase(t)
	app := firstRunSetupApp()
	r := authDo(t, app, "", http.MethodPost, "/setup",
		url.Values{"password": {"a sufficiently long password"}, "confirm_password": {"a sufficiently long password"}},
		map[string]string{"Origin": "https://attacker.example", "Host": "cartography.example"})
	if r.status != http.StatusForbidden {
		t.Fatalf("cross-origin setup status = %d, want 403", r.status)
	}
	if configured, err := db.SingleUserPasswordConfigured(); err != nil || configured {
		t.Fatalf("cross-origin request created a credential: configured=%v err=%v", configured, err)
	}
}
