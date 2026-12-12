package handlers

import (
	"errors"
	"log"
	"shopping-list/db"

	"github.com/gofiber/fiber/v2"
)

// ChangeAccountPassword preserves the existing multi-user account flow while
// exposing the same endpoint for the single-user installation's shared password.
func ChangeAccountPassword(c *fiber.Ctx) error {
	if MultiUser() {
		return ChangeOwnPassword(c)
	}
	return ChangeSingleUserPassword(c)
}

// ChangeSingleUserPassword changes the shared password from an authenticated
// single-user session. The current session survives; all other shared sessions
// are revoked as part of the same database transaction as the password update.
func ChangeSingleUserPassword(c *fiber.Ctx) error {
	if MultiUser() || isAuthDisabled() {
		return notFound(c)
	}
	if crossOriginRequest(c) {
		return sendError(c, fiber.StatusForbidden, "error.forbidden")
	}
	configured, err := db.SingleUserPasswordConfigured()
	if err != nil {
		log.Printf("[AUTH] Single-user credential status lookup failed: %v", err)
		return sendError(c, fiber.StatusServiceUnavailable, "error.database_unavailable")
	}
	if !configured {
		return c.Redirect("/setup", fiber.StatusSeeOther)
	}

	ip := c.IP()
	if loginLimiter != nil {
		if blocked, _ := loginLimiter.IsBlocked(ip); blocked {
			return singleUserPasswordRedirect(c, "rate_limited")
		}
	}

	newPassword := c.FormValue("new_password")
	switch {
	case newPassword != c.FormValue("confirm_password"):
		return singleUserPasswordRedirect(c, "mismatch")
	case len(newPassword) < MinPasswordLength:
		return singleUserPasswordRedirect(c, "too_short")
	case len([]byte(newPassword)) > db.MaxPasswordBytes:
		return singleUserPasswordRedirect(c, "too_long")
	}

	sessionID := c.Cookies(SessionCookieName)
	if sessionID == "" {
		return redirectToLogin(c)
	}
	err := db.ChangeSingleUserPassword(c.FormValue("current_password"), newPassword, sessionID)
	switch {
	case err == nil:
		if loginLimiter != nil {
			loginLimiter.ResetAttempts(ip)
		}
		closeWebSockets(func(client *webSocketClient) bool {
			return client.userID == 0 && client.sessionID != sessionID
		})
		return c.Redirect("/?password_notice=changed", fiber.StatusSeeOther)
	case errors.Is(err, db.ErrInvalidCredentials):
		if loginLimiter != nil && loginLimiter.RecordAttempt(ip) {
			return singleUserPasswordRedirect(c, "rate_limited")
		}
		return singleUserPasswordRedirect(c, "wrong_current")
	case errors.Is(err, db.ErrSingleUserPasswordNotConfigured):
		return c.Redirect("/setup", fiber.StatusSeeOther)
	case errors.Is(err, db.ErrPasswordTooLong):
		return singleUserPasswordRedirect(c, "too_long")
	default:
		log.Printf("[AUTH] Single-user password change failed: %v", err)
		return singleUserPasswordRedirect(c, "failed")
	}
}

func singleUserPasswordRedirect(c *fiber.Ctx, code string) error {
	return c.Redirect("/?password_error="+code, fiber.StatusSeeOther)
}
