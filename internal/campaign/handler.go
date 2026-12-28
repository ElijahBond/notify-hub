package campaign

import (
	"context"
	"errors"
	"mime"
	"net/http"
	"notifyhub/internal/user"
	"strconv"
	"strings"
	"time"

	"github.com/labstack/echo/v5"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) StartCampaign(c *echo.Context) error {
	userPtr, err := user.GetCurrentUser(c)
	if err != nil {
		return err
	}

	campID, err := getCampaignID(c)
	if err != nil {
		return err
	}

	camp, err := h.service.StartCampaign(
		c.Request().Context(),
		userPtr.ID,
		campID,
	)
	return createScheduleResponse(c, err, camp)
}

func (h *Handler) CancelCampaign(c *echo.Context) error {
	userPtr, err := user.GetCurrentUser(c)
	if err != nil {
		return err
	}

	campID, err := getCampaignID(c)
	if err != nil {
		return err
	}

	camp, err := h.service.CancelCampaign(
		c.Request().Context(),
		userPtr.ID,
		campID,
	)
	return createScheduleResponse(c, err, camp)
}

func (h *Handler) UnscheduleCampaign(c *echo.Context) error {
	userPtr, err := user.GetCurrentUser(c)
	if err != nil {
		return err
	}

	campID, err := getCampaignID(c)
	if err != nil {
		return err
	}

	camp, err := h.service.UnscheduleCampaign(
		c.Request().Context(),
		userPtr.ID,
		campID,
	)

	return createScheduleResponse(c, err, camp)
}

func (h *Handler) RescheduleCampaign(c *echo.Context) error {
	return handleSchedule(c, h.service.RescheduleCampaign)
}

func (h *Handler) ScheduleCampaign(c *echo.Context) error {
	return handleSchedule(c, h.service.ScheduleCampaign)
}

func handleSchedule(c *echo.Context, command func(context.Context, int64, int64, time.Time) (Campaign, error)) error {
	userPtr, err := user.GetCurrentUser(c)
	if err != nil {
		return err
	}

	campID, err := getCampaignID(c)
	if err != nil {
		return err
	}

	contentType := c.Request().Header.Get(echo.HeaderContentType)
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil || mediaType != echo.MIMEApplicationJSON {
		return echo.NewHTTPError(http.StatusUnsupportedMediaType, "required only JSON media type")
	}

	var scheduledCampReq ScheduleCampaignRequest
	if err = c.Bind(&scheduledCampReq); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid JSON")
	}

	camp, err := command(
		c.Request().Context(),
		userPtr.ID,
		campID,
		scheduledCampReq.ScheduledAt,
	)
	return createScheduleResponse(c, err, camp)
}

func createScheduleResponse(c *echo.Context, err error, camp Campaign) error {
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidCampaignStatus):
			return echo.NewHTTPError(http.StatusConflict, ErrInvalidCampaignStatus.Error())
		case errors.Is(err, ErrCampaignNotFound):
			return echo.NewHTTPError(http.StatusNotFound, ErrCampaignNotFound.Error())
		case errors.Is(err, ErrInvalidTime):
			return echo.NewHTTPError(http.StatusBadRequest, ErrInvalidTime.Error())
		case errors.Is(err, ErrAudienceIsEmpty):
			return echo.NewHTTPError(http.StatusConflict, ErrAudienceIsEmpty.Error())
		case errors.Is(err, ErrActiveQuotaExceeded):
			return echo.NewHTTPError(http.StatusConflict, ErrActiveQuotaExceeded.Error())
		case errors.Is(err, ErrDailyQuotaExceeded):
			return echo.NewHTTPError(http.StatusConflict, ErrDailyQuotaExceeded.Error())
		default:
			return echo.NewHTTPError(http.StatusInternalServerError, "internal server error")
		}
	}

	res := toCampaignResponse(&camp)
	return c.JSON(http.StatusOK, res)
}

func (h *Handler) UpdateCampaign(c *echo.Context) error {
	userPtr, err := user.GetCurrentUser(c)
	if err != nil {
		return err
	}

	campID, err := getCampaignID(c)
	if err != nil {
		return err
	}

	contentType := c.Request().Header.Get(echo.HeaderContentType)
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil || mediaType != echo.MIMEApplicationJSON {
		return echo.NewHTTPError(http.StatusUnsupportedMediaType, "required only JSON media type")
	}

	var updMessageReq UpdateCampaignRequest
	if err = c.Bind(&updMessageReq); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid JSON")
	}

	if err = h.service.UpdateCampaign(c.Request().Context(), userPtr.ID, campID, updMessageReq.MessageText); err != nil {
		switch {
		case errors.Is(err, ErrTextRequired):
			return echo.NewHTTPError(http.StatusBadRequest, ErrTextRequired.Error())
		case errors.Is(err, ErrTextForbidden):
			return echo.NewHTTPError(http.StatusBadRequest, ErrTextForbidden.Error())
		case errors.Is(err, ErrCampaignNotFound):
			return echo.NewHTTPError(http.StatusNotFound, ErrCampaignNotFound.Error())
		case errors.Is(err, ErrInvalidCampaignStatus):
			return echo.NewHTTPError(http.StatusConflict, ErrInvalidCampaignStatus.Error())
		default:
			return echo.NewHTTPError(http.StatusInternalServerError, "internal server error")
		}
	}

	return c.NoContent(http.StatusNoContent)
}

func (h *Handler) GetCampaign(c *echo.Context) error {
	userPtr, err := user.GetCurrentUser(c)
	if err != nil {
		return err
	}

	campID, err := getCampaignID(c)
	if err != nil {
		return err
	}

	camp, err := h.service.GetCampaign(c.Request().Context(), userPtr.ID, campID)
	if err != nil {
		if errors.Is(err, ErrCampaignNotFound) {
			return echo.NewHTTPError(http.StatusNotFound, ErrCampaignNotFound.Error())
		}
		return echo.NewHTTPError(http.StatusInternalServerError, "internal server error")
	}

	res := toCampaignResponse(&camp)
	return c.JSON(http.StatusOK, res)
}

func (h *Handler) GetCampaigns(c *echo.Context) error {
	userPtr, err := user.GetCurrentUser(c)
	if err != nil {
		return err
	}

	camps, err := h.service.GetCampaigns(c.Request().Context(), userPtr.ID)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "internal server error")
	}

	res := []CampaignResponse{}
	for _, camp := range camps {
		r := toCampaignResponse(&camp)
		res = append(res, r)
	}

	return c.JSON(http.StatusOK, res)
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
	if strings.TrimSpace(idempKey) == "" || strings.HasPrefix(idempKey, "tg:") {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid idempotency key")
	}
	msg, err := NewMessage(TextType, req.MessageText, "", "")
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, err.Error())
	}
	campaignPtr, isNew, err := h.service.Create(c.Request().Context(), userPtr.ID, req.AudienceID, msg, idempKey)
	if err != nil {
		switch {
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

func getCampaignID(c *echo.Context) (int64, error) {
	idStr := c.Param("id")
	campaignID, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		return 0, echo.NewHTTPError(http.StatusBadRequest, "id must be integer")
	}

	if campaignID <= 0 {
		return 0, echo.NewHTTPError(http.StatusBadRequest, "id must be positive integer")
	}

	return campaignID, nil
}
