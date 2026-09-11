package routes

import (
	"strings"

	"github.com/gofiber/fiber/v2"
)

// RegisterDeprecatedListingQueryRoutes omits token-wide OrdLock listing queries
// while OrdLock is deprecated in favor of a more advanced locking contract.
// Register it before the shared routes. Address-scoped and historical queries
// continue through their existing handlers.
func RegisterDeprecatedListingQueryRoutes(group fiber.Router, topicEnabled func(string) bool) {
	group.Get("/events/:topic/:event/unspent", func(c *fiber.Ctx) error {
		if !topicEnabled(c.Params("topic")) || !isTokenListingEvent(c.Params("event")) {
			return c.Next()
		}
		return c.JSON([]string{})
	})

	group.Post("/events/:topic/unspent", func(c *fiber.Ctx) error {
		if !topicEnabled(c.Params("topic")) {
			return c.Next()
		}
		var events []string
		if err := c.BodyParser(&events); err != nil || len(events) == 0 || len(events) > 100 {
			// Leave request validation to the shared handler.
			return c.Next()
		}
		for _, event := range events {
			if isTokenListingEvent(event) {
				// Omit the whole mixed query: its union could otherwise still
				// return token-wide listings. Owner-only queries remain available.
				return c.JSON([]string{})
			}
		}
		return c.Next()
	})
}

func isTokenListingEvent(event string) bool {
	tokenID, ok := strings.CutPrefix(event, "list:")
	return ok && tokenID != "" && !strings.Contains(tokenID, ":")
}
