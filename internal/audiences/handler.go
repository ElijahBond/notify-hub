package audiences

import (
	"errors"
	"mime"
	"net/http"
	"notifyhub/internal/user"

	"github.com/labstack/echo/v5"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) GetAudiences(c *echo.Context) error {
	userPtr, ok := c.Get(user.CurrentUserKey).(*user.CurrentUser)
	if !ok || userPtr == nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "internal server error")
	}

	audiences, err := h.service.GetAudiences(c.Request().Context(), userPtr.ID)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "internal server error")
	}

	resp := convertingToResponse(audiences)

	return c.JSON(http.StatusOK, resp)
}

func (h *Handler) CreateAudience(c *echo.Context) error {
	userPtr, ok := c.Get(user.CurrentUserKey).(*user.CurrentUser)
	if !ok || userPtr == nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "internal server error")
	}

	contentType := c.Request().Header.Get(echo.HeaderContentType)
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil || mediaType != echo.MIMEApplicationJSON {
		return echo.NewHTTPError(http.StatusUnsupportedMediaType, "required only JSON media type")
	}

	var req CreateAudienceRequest
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid JSON")
	}

	audience, err := h.service.Create(c.Request().Context(), userPtr.ID, req.Name)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidAudienceName):
			return echo.NewHTTPError(http.StatusBadRequest, ErrInvalidAudienceName.Error())
		case errors.Is(err, ErrExceededAudienceAmount):
			return echo.NewHTTPError(http.StatusConflict, ErrExceededAudienceAmount.Error())
		case errors.Is(err, user.ErrUserNotFound):
			return echo.NewHTTPError(http.StatusUnauthorized, user.ErrUserNotFound.Error())
		default:
			return echo.NewHTTPError(http.StatusInternalServerError, "internal server error")
		}
	}

	resp := toAudienceResponse(*audience)

	return c.JSON(http.StatusCreated, resp)
}

func toAudienceResponse(audience Audience) AudienceResponse {
	return AudienceResponse{
		ID:          audience.id,
		Name:        audience.name,
		InviteToken: audience.inviteToken,
		CreatedAt:   audience.createdAt,
	}
}

func convertingToResponse(audiences []Audience) []AudienceResponse {
	resp := make([]AudienceResponse, 0, len(audiences))

	for _, audience := range audiences {
		resp = append(resp, toAudienceResponse(audience))
	}

	return resp
}
