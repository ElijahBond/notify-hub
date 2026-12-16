package user

import (
	"errors"
	"mime"
	"net/http"

	"github.com/labstack/echo/v5"
)

type Handler struct {
	service *Service
}

type RegisterRequest struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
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
