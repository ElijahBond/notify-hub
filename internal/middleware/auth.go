package middleware

import (
	"errors"
	"net/http"
	"notifyhub/internal/user"

	"github.com/labstack/echo/v5"
)

func Auth(service *user.Service) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			cookie, err := c.Cookie("access_token")
			if err != nil || cookie.Value == "" {
				return echo.NewHTTPError(http.StatusUnauthorized, user.ErrInvalidToken.Error())
			}

			userID, err := service.ValidateAccessToken(cookie.Value)
			if err != nil {
				return echo.NewHTTPError(http.StatusUnauthorized, user.ErrInvalidToken.Error())
			}

			userPtr, err := service.GetUser(c.Request().Context(), userID)
			if err != nil {
				if errors.Is(err, user.ErrUserNotFound) {
					return echo.NewHTTPError(http.StatusUnauthorized, user.ErrInvalidToken.Error())
				}

				return echo.NewHTTPError(http.StatusInternalServerError, "internal server error")
			}

			c.Set(user.CurrentUserKey, userPtr)

			return next(c)
		}
	}
}
