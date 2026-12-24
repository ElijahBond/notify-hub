package campaign

import (
	"errors"
	"mime"
	"net/http"
	"notifyhub/internal/user"
	"strings"

	"github.com/labstack/echo/v5"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) CreateCampaign(c *echo.Context) error {
	userPtr, err := user.GetCurrentUser(c)
	if err != nil {
		return err
	}

	contentType := c.Request().Header.Get(echo.HeaderContentType)
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil || mediaType != echo.MIMEApplicationJSON {
		return echo.NewHTTPError(http.StatusUnsupportedMediaType, "required only JSON media type")
	}

	var req CreateCampaignRequest
	if err = c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid JSON")
	}

	idempKey := c.Request().Header.Get("Idempotency-Key")
	if strings.TrimSpace(idempKey) == "" {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid idempotency key")
	}

	campaignPtr, isNew, err := h.service.Create(c.Request().Context(), userPtr.ID, req.AudienceID, req.MessageText, idempKey)
	if err != nil {
		switch {
		case errors.Is(err, ErrTextRequired):
			return echo.NewHTTPError(http.StatusBadRequest, ErrTextRequired.Error())
		case errors.Is(err, ErrAudienceID):
			return echo.NewHTTPError(http.StatusBadRequest, ErrAudienceID.Error())
		case errors.Is(err, ErrAudienceNotFound):
			return echo.NewHTTPError(http.StatusNotFound, ErrAudienceNotFound.Error())
		case errors.Is(err, ErrIdempotencyConflict):
			return echo.NewHTTPError(http.StatusConflict, ErrIdempotencyConflict.Error())
		default:
			return echo.NewHTTPError(http.StatusInternalServerError, "internal server error")
		}
	}

	resp := toCampaignResponse(campaignPtr)
	httpStatus := http.StatusOK
	if isNew {
		httpStatus = http.StatusCreated
	}

	return c.JSON(httpStatus, resp)
}
