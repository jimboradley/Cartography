package handlers

import (
	"context"
	"net/http"
	"shopping-list/db"
	"time"

	"github.com/gofiber/fiber/v2"
)

// Health reports whether the application can reach its database. It is
// intentionally public and side-effect free so infrastructure health checks
// do not exercise authentication or create sessions.
func Health(c *fiber.Ctx) error {
	if db.DB == nil {
		return c.Status(http.StatusServiceUnavailable).Type("text").SendString("unhealthy")
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := db.DB.PingContext(ctx); err != nil {
		return c.Status(http.StatusServiceUnavailable).Type("text").SendString("unhealthy")
	}

	return c.Status(http.StatusOK).Type("text").SendString("ok")
}
