package handlers

import (
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"shopping-list/db"

	"github.com/gofiber/fiber/v2"
)

func TestHealthEndpoint(t *testing.T) {
	t.Setenv("DB_PATH", filepath.Join(t.TempDir(), "health.db"))
	db.Init()
	t.Cleanup(db.Close)

	app := fiber.New()
	app.Get("/health", Health)

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK || string(body) != "ok" {
		t.Fatalf("healthy database: got %d %q, want 200 %q", resp.StatusCode, body, "ok")
	}
	if resp.Header.Get(fiber.HeaderSetCookie) != "" {
		t.Fatal("health check unexpectedly set a cookie")
	}

	if err := db.DB.Close(); err != nil {
		t.Fatal(err)
	}
	resp, err = app.Test(httptest.NewRequest(http.MethodGet, "/health", nil))
	if err != nil {
		t.Fatal(err)
	}
	body, err = io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusServiceUnavailable || string(body) != "unhealthy" {
		t.Fatalf("unavailable database: got %d %q, want 503 %q", resp.StatusCode, body, "unhealthy")
	}
}
