package middleware

import (
	"net/http"
	"slices"

	"github.com/labstack/echo/v5"
)

func MiddlewareCSRF(origins []string) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			if c.Request().Method == http.MethodGet ||
				c.Request().Method == http.MethodHead ||
				c.Request().Method == http.MethodOptions {
				return next(c)
			}

			head := c.Request().Header.Get(echo.HeaderOrigin)
			if head == "" || head == "null" || !slices.Contains(origins, head) {
				return echo.NewHTTPError(http.StatusForbidden, "invalid origin")
			}

			return next(c)
		}
	}
}
