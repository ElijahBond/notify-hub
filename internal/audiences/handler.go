package audiences

import (
	"errors"
	"mime"
	"net/http"
	"notifyhub/internal/user"
	"strconv"

	"github.com/labstack/echo/v5"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) RenameAudience(c *echo.Context) error {
	userPtr, err := getCurrentUser(c)
	if err != nil {
		return err
	}

	audienceID, err := getAudienceID(c)
	if err != nil {
		return err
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

	audience, err := h.service.RenameAudience(c.Request().Context(), userPtr.ID, audienceID, req.Name)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidAudienceName):
			return echo.NewHTTPError(http.StatusBadRequest, ErrInvalidAudienceName.Error())
		case errors.Is(err, ErrAudienceNotFound):
			return echo.NewHTTPError(http.StatusNotFound, ErrAudienceNotFound.Error())
		default:
			return echo.NewHTTPError(http.StatusInternalServerError, "internal server error")
		}
	}

	resp := toAudienceResponse(audience)
	return c.JSON(http.StatusOK, resp)
}

func (h *Handler) GetAudience(c *echo.Context) error {
	userPtr, err := getCurrentUser(c)
	if err != nil {
		return err
	}

	audienceID, err := getAudienceID(c)
	if err != nil {
		return err
	}

	audience, err := h.service.GetAudience(c.Request().Context(), userPtr.ID, audienceID)
	if err != nil {
		if errors.Is(err, ErrAudienceNotFound) {
			return echo.NewHTTPError(http.StatusNotFound, ErrAudienceNotFound.Error())
		}
		return echo.NewHTTPError(http.StatusInternalServerError, "internal server error")
	}

	resp := toAudienceResponse(audience)
	return c.JSON(http.StatusOK, resp)
}

func (h *Handler) GetAudiences(c *echo.Context) error {
	userPtr, err := getCurrentUser(c)
	if err != nil {
		return err
	}

	audiences, err := h.service.GetAudiences(c.Request().Context(), userPtr.ID)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "internal server error")
	}

	resp := convertingToResponse(audiences)

	return c.JSON(http.StatusOK, resp)
}

func (h *Handler) CreateAudience(c *echo.Context) error {
	userPtr, err := getCurrentUser(c)
	if err != nil {
		return err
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

func getCurrentUser(c *echo.Context) (*user.CurrentUser, error) {
	userPtr, ok := c.Get(user.CurrentUserKey).(*user.CurrentUser)
	if !ok || userPtr == nil {
		return nil, echo.NewHTTPError(http.StatusInternalServerError, "internal server error")
	}
	return userPtr, nil
}

func getAudienceID(c *echo.Context) (int64, error) {
	idStr := c.Param("id")
	audienceID, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		return 0, echo.NewHTTPError(http.StatusBadRequest, "id must be integer")
	}

	if audienceID <= 0 {
		return 0, echo.NewHTTPError(http.StatusBadRequest, "id must be positive integer")
	}

	return audienceID, nil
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
