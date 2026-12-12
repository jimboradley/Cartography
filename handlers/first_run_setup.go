package handlers

import (
	"errors"
	"log"
	"net/http"
	"shopping-list/db"
	"time"

	"github.com/gofiber/fiber/v2"
)

// FirstRunSetupPageOrLogin sends single-user installations without a credential
// to the one-time setup screen. Multi-user and auth-disabled deployments retain
// their existing entry points.
func FirstRunSetupPageOrLogin(c *fiber.Ctx) error {
	if MultiUser() || isAuthDisabled() {
		return LoginPage(c)
	}
	configured, err := db.SingleUserPasswordConfigured()
	if err != nil {
		return sendError(c, fiber.StatusServiceUnavailable, "error.database_unavailable")
	}
	if !configured {
		return c.Redirect("/setup")
	}
	return LoginPage(c)
}

// FirstRunSetupLogin also protects direct POSTs to the ordinary login endpoint
// while a fresh single-user installation is awaiting its initial credential.
func FirstRunSetupLogin(c *fiber.Ctx) error {
	if !MultiUser() && !isAuthDisabled() {
		configured, err := db.SingleUserPasswordConfigured()
		if err != nil {
			return sendError(c, fiber.StatusServiceUnavailable, "error.database_unavailable")
		}
		if !configured {
			return c.Redirect("/setup")
		}
	}
	return Login(c)
}

// FirstRunSetupPage only exposes setup while the single-user credential is
// absent. A configured installation can never use this page to replace it.
func FirstRunSetupPage(c *fiber.Ctx) error {
	if MultiUser() || isAuthDisabled() {
		return c.Redirect("/login")
	}
	configured, err := db.SingleUserPasswordConfigured()
	if err != nil {
		return sendError(c, fiber.StatusServiceUnavailable, "error.database_unavailable")
	}
	if configured {
		return c.Redirect("/login")
	}
	return c.Render("setup", fiber.Map{"Error": c.Query("error")}, "")
}

// FirstRunSetup creates the single-user credential exactly once. The database
// operation is atomic, so concurrent requests cannot overwrite the winner.
func FirstRunSetup(c *fiber.Ctx) error {
	if MultiUser() || isAuthDisabled() {
		return c.Redirect("/login")
	}
	if crossOriginRequest(c) {
		return sendError(c, fiber.StatusForbidden, "error.forbidden")
	}
	configured, err := db.SingleUserPasswordConfigured()
	if err != nil {
		return sendError(c, fiber.StatusServiceUnavailable, "error.database_unavailable")
	}
	if configured {
		return c.Redirect("/login")
	}

	password := c.FormValue("password")
	confirmation := c.FormValue("confirm_password")
	switch {
	case password != confirmation:
		return c.Redirect("/setup?error=password_mismatch")
	case len(password) < MinPasswordLength:
		return c.Redirect("/setup?error=password_too_short")
	case len([]byte(password)) > db.MaxPasswordBytes:
		return c.Redirect("/setup?error=password_too_long")
	}

	if err := db.CreateSingleUserPassword(password); err != nil {
		switch {
		case errors.Is(err, db.ErrSingleUserPasswordAlreadyConfigured):
			return c.Redirect("/login")
		case errors.Is(err, db.ErrPasswordTooLong):
			return c.Redirect("/setup?error=password_too_long")
		default:
			log.Printf("[AUTH] First-run password setup failed: %v", err)
			return sendError(c, http.StatusInternalServerError, "error.session_failed")
		}
	}

	// Sign the user in immediately after successful first-run setup.
	sessionID := generateSessionID()
	expiresAt := time.Now().Add(SessionDuration)
	if err := db.CreateSession(sessionID, expiresAt.Unix()); err != nil {
		return sendError(c, http.StatusInternalServerError, "error.session_failed")
	}
	c.Cookie(&fiber.Cookie{
		Name: SessionCookieName, Value: sessionID, Expires: expiresAt,
		HTTPOnly: true, Secure: isSecureConnection(c), SameSite: "Lax", Path: "/",
	})
	log.Printf("[AUTH] Single-user administrator completed first-run setup")
	return c.Redirect("/")
}
