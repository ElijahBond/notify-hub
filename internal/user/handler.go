package user

import (
	"errors"
	"mime"
	"net/http"

	"github.com/labstack/echo/v5"
)

type Handler struct {
	service      *Service
	cookieSecure bool
}

func NewHandler(service *Service, cookieSercure bool) *Handler {
	return &Handler{service: service, cookieSecure: cookieSercure}
}

func (h *Handler) GetLink(c *echo.Context) error {
	userPtr, err := GetCurrentUser(c)
	if err != nil {
		return err
	}

	link, err := h.service.CreateLink(c.Request().Context(), userPtr.ID)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "internal server error")
	}

	return c.JSON(http.StatusCreated, link)
}

func (h *Handler) Logout(c *echo.Context) error {
	refreshCookie, err := c.Cookie("refresh_token")
	if err != nil && !errors.Is(err, http.ErrNoCookie) {
		return echo.NewHTTPError(http.StatusInternalServerError, "internal server error")
	}

	if refreshCookie != nil && refreshCookie.Value != "" {
		if err := h.service.Logout(c.Request().Context(), refreshCookie.Value); err != nil {
			return echo.NewHTTPError(http.StatusInternalServerError, "internal server error")
		}
	}

	h.clearAuthCookies(c)
	return c.NoContent(http.StatusNoContent)
}

func (h *Handler) Me(c *echo.Context) error {
	userPtr, err := GetCurrentUser(c)
	if err != nil {
		return err
	}

	return c.JSON(http.StatusOK, userPtr)
}

func (h *Handler) RegisterUser(c *echo.Context) error {
	contentType := c.Request().Header.Get(echo.HeaderContentType)
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil || mediaType != echo.MIMEApplicationJSON {
		return echo.NewHTTPError(http.StatusUnsupportedMediaType, "required only JSON media type")
	}

	var req RegisterRequest
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid JSON")
	}

	err = h.service.Register(c.Request().Context(), req.Name, req.Email, req.Password)
	if err != nil {
		switch {
		case errors.Is(err, ErrIncorrectName):
			return echo.NewHTTPError(http.StatusBadRequest, ErrIncorrectName.Error())
		case errors.Is(err, ErrIncorrectEmail):
			return echo.NewHTTPError(http.StatusBadRequest, ErrIncorrectEmail.Error())
		case errors.Is(err, ErrIncorrectPassword):
			return echo.NewHTTPError(http.StatusBadRequest, ErrIncorrectPassword.Error())
		case errors.Is(err, ErrEmailAlreadyExists):
			return echo.NewHTTPError(http.StatusConflict, ErrEmailAlreadyExists.Error())
		default:
			return echo.NewHTTPError(http.StatusInternalServerError, "internal server error")
		}
	}

	return c.JSON(http.StatusCreated, map[string]string{"message": "user registered successfully"})
}

func (h *Handler) LoginUser(c *echo.Context) error {
	contentType := c.Request().Header.Get(echo.HeaderContentType)
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil || mediaType != echo.MIMEApplicationJSON {
		return echo.NewHTTPError(http.StatusUnsupportedMediaType, "required only JSON media type")
	}

	var req LoginRequest
	if err = c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid JSON")
	}

	authTokens, err := h.service.Login(c.Request().Context(), req.Email, req.Password)
	if err != nil {
		if errors.Is(err, ErrIncorrectEmail) {
			return echo.NewHTTPError(http.StatusBadRequest, ErrIncorrectEmail.Error())
		}
		if errors.Is(err, ErrInvalidCredentials) {
			return echo.NewHTTPError(http.StatusBadRequest, ErrInvalidCredentials.Error())
		}
		return echo.NewHTTPError(http.StatusInternalServerError, "internal server error")
	}

	h.setAuthCookies(c, authTokens)
	return c.NoContent(http.StatusNoContent)
}

func (h *Handler) RefreshToken(c *echo.Context) error {
	refreshToken, err := c.Cookie("refresh_token")
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, ErrInvalidToken.Error())
	}

	if refreshToken.Value == "" {
		return echo.NewHTTPError(http.StatusBadRequest, ErrInvalidToken.Error())
	}

	tokens, err := h.service.Refresh(c.Request().Context(), refreshToken.Value)
	if err != nil {
		if errors.Is(err, ErrInvalidToken) {
			return echo.NewHTTPError(http.StatusBadRequest, ErrInvalidToken.Error())
		}
		return echo.NewHTTPError(http.StatusInternalServerError, "internal server error")
	}
	h.setAuthCookies(c, tokens)
	return c.NoContent(http.StatusNoContent)
}

func (h *Handler) setAuthCookies(c *echo.Context, tokens AuthTokens) {
	accessCookie := http.Cookie{
		Name:     "access_token",
		Value:    tokens.AccessToken,
		Path:     "/",
		HttpOnly: true,
		Secure:   h.cookieSecure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   900,
	}
	refreshCookie := http.Cookie{
		Name:     "refresh_token",
		Value:    tokens.RefreshToken,
		Path:     "/session",
		HttpOnly: true,
		Secure:   h.cookieSecure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   604800,
	}

	c.SetCookie(&accessCookie)
	c.SetCookie(&refreshCookie)
}

func (h *Handler) clearAuthCookies(c *echo.Context) {
	accessCookie := http.Cookie{
		Name:     "access_token",
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   h.cookieSecure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	}
	refreshCookieOld := http.Cookie{
		Name:     "refresh_token",
		Value:    "",
		Path:     "/refresh",
		HttpOnly: true,
		Secure:   h.cookieSecure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	}

	refreshCookie := refreshCookieOld
	refreshCookie.Path = "/session"

	c.SetCookie(&accessCookie)
	c.SetCookie(&refreshCookieOld)
	c.SetCookie(&refreshCookie)
}

func GetCurrentUser(c *echo.Context) (*CurrentUser, error) {
	userPtr, ok := c.Get(CurrentUserKey).(*CurrentUser)
	if !ok || userPtr == nil {
		return nil, echo.NewHTTPError(http.StatusInternalServerError, "internal server error")
	}
	return userPtr, nil
}
