package middleware

import (
	"net/http"
	"notifyhub/internal/user"
	"slices"

	"github.com/labstack/echo/v5"
)

func RequireRole(allowedRoles ...user.Role) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			userPtr, ok := c.Get(user.CurrentUserKey).(*user.CurrentUser)
			if !ok || userPtr == nil {
				return echo.NewHTTPError(http.StatusInternalServerError, "internal server error")
			}

			if !slices.Contains(allowedRoles, userPtr.Role) {
				return echo.NewHTTPError(http.StatusForbidden, "forbidden")
			}

			return next(c)
		}
	}
}
