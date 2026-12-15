package main

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/knadh/listmonk/internal/sequences"
	"github.com/labstack/echo/v5"
)

func (a *App) viewSequences(c *echo.Context) error {
	return c.Render(http.StatusOK, "admin-sequences", newAdminView(c, a.i18n.T("sequences.title"), "", "campaigns.sequences"))
}

func (a *App) registerSequenceAPI(g *echo.Group) {
	pm := a.auth.Perm
	const manage = "sequences:manage"
	g.GET("/api/sequences", pm(a.listSequences, manage))
	g.GET("/api/sequences/campaigns", pm(a.sequenceCampaigns, manage))
	g.GET("/api/sequences/:id", pm(hasID(a.listSequences), manage))
	g.POST("/api/sequences", pm(a.saveSequence, manage))
	g.PUT("/api/sequences/:id", pm(hasID(a.saveSequence), manage))
	g.PUT("/api/sequences/:id/status", pm(hasID(a.sequenceStatus), manage))
	g.DELETE("/api/sequences/:id", pm(hasID(a.deleteSequence), manage))
	g.POST("/api/sequences/:id/enroll", pm(hasID(a.enrollSequence), manage, "sequences:enroll"))
	g.GET("/api/sequences/:id/enrollments", pm(hasID(a.sequenceEnrollments), manage))
	g.DELETE("/api/sequences/:id/enrollments/:subscriber", pm(hasID(a.stopEnrollment), manage))
}

func (a *App) sequenceResponse(c *echo.Context, data any, err error) error {
	switch {
	case err == nil:
		return c.JSON(http.StatusOK, okResp{data})
	case errors.Is(err, sequences.ErrNotFound):
		return echo.NewHTTPError(http.StatusNotFound, err.Error())
	case errors.Is(err, sequences.ErrBusy), errors.Is(err, sequences.ErrBlocked):
		return echo.NewHTTPError(http.StatusConflict, err.Error())
	case errors.Is(err, sequences.ErrInvalid):
		return echo.NewHTTPError(http.StatusBadRequest, err.Error())
	default:
		a.log.Printf("email sequences: %v", err)
		return echo.NewHTTPError(http.StatusInternalServerError, a.i18n.T("globals.messages.internalError"))
	}
}

func (a *App) sequenceCampaigns(c *echo.Context) error {
	out, err := a.sequences.Campaigns(c.Request().Context())
	return a.sequenceResponse(c, out, err)
}

func (a *App) listSequences(c *echo.Context) error {
	id, _ := c.Get("id").(int)
	out, err := a.sequences.List(c.Request().Context(), id)
	if id != 0 && err == nil {
		return a.sequenceResponse(c, out[0], nil)
	}
	return a.sequenceResponse(c, out, err)
}

func (a *App) saveSequence(c *echo.Context) error {
	var q sequences.Sequence
	if err := c.Bind(&q); err != nil {
		return err
	}
	id, _ := c.Get("id").(int)
	id, err := a.sequences.Save(c.Request().Context(), id, q)
	if err != nil {
		return a.sequenceResponse(c, nil, err)
	}
	c.Set("id", id)
	return a.listSequences(c)
}

func (a *App) sequenceStatus(c *echo.Context) error {
	var req struct {
		Enabled *bool `json:"enabled"`
	}
	if err := c.Bind(&req); err != nil {
		return err
	}
	if req.Enabled == nil {
		return echo.NewHTTPError(http.StatusBadRequest, "enabled is required")
	}
	return a.sequenceResponse(c, true, a.sequences.Enable(c.Request().Context(), getID(c), *req.Enabled))
}

func (a *App) deleteSequence(c *echo.Context) error {
	return a.sequenceResponse(c, true, a.sequences.Delete(c.Request().Context(), getID(c)))
}

func (a *App) enrollSequence(c *echo.Context) error {
	var req struct {
		SubscriberID int    `json:"subscriber_id"`
		Email        string `json:"email"`
	}
	if err := c.Bind(&req); err != nil {
		return err
	}
	out, err := a.sequences.Enroll(c.Request().Context(), getID(c), req.SubscriberID, req.Email)
	return a.sequenceResponse(c, out, err)
}

func (a *App) sequenceEnrollments(c *echo.Context) error {
	out, err := a.sequences.Enrollments(c.Request().Context(), getID(c), c.QueryParam("email"))
	return a.sequenceResponse(c, out, err)
}

func (a *App) stopEnrollment(c *echo.Context) error {
	sub, err := strconv.Atoi(c.Param("subscriber"))
	if err != nil || sub <= 0 {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid subscriber ID")
	}
	return a.sequenceResponse(c, true, a.sequences.Stop(c.Request().Context(), getID(c), sub))
}
