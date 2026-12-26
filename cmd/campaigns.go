package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/knadh/listmonk/internal/auth"
	"github.com/knadh/listmonk/internal/messenger/email"
	"github.com/knadh/listmonk/internal/notifs"
	"github.com/knadh/listmonk/models"
	"github.com/labstack/echo/v5"
	"github.com/lib/pq"
	"gopkg.in/volatiletech/null.v6"
)

// campReq is a wrapper over the Campaign model for receiving
// campaign creation and update data from APIs.
type campReq struct {
	models.Campaign

	// This overrides Campaign.Lists to receive and
	// write a list of int IDs during creation and updation.
	// Campaign.Lists is JSONText for sending lists children
	// to the outside world.
	ListIDs []int `json:"lists"`

	MediaIDs []int `json:"media"`

	// This is only relevant to campaign test requests.
	SubscriberEmails pq.StringArray `json:"subscribers"`
}

// campContentReq wraps params coming from API requests for converting
// campaign content formats.
type campContentReq struct {
	models.Campaign
	From string `json:"from"`
	To   string `json:"to"`
}

var (
	reFromAddress = regexp.MustCompile(`((.+?)\s)?<(.+?)@(.+?)>`)
	reSlug        = regexp.MustCompile(`[^\p{L}\p{M}\p{N}]`)

	// campaignsQueryDefaults is the allow list of filter query params.
	campaignsQueryDefaults = map[string]string{
		"page":     "",
		"per_page": "",
		"query":    "",
		"order_by": "",
		"order":    "",
		"status":   "",
		"type":     "",
		"tag":      "",
	}
)

// campaignsView is the admin page view for the campaigns list page.
type campaignsView struct {
	adminView

	Campaigns []models.Campaign
	Page      models.PageProps
}

// campaignView is the admin page view for creating/editing a single campaign.
type campaignView struct {
	adminView

	IsNew           bool
	Campaign        models.Campaign
	Templates       []models.Template
	AllLists        []models.List
	SelectedListIDs []int
	ArchiveURL      string
	Analytics       *analyticsData
}

// ViewNewCampaign renders the new campaign page (only the "campaign" tab).
func (a *App) ViewNewCampaign(c *echo.Context) error {
	var tpls []models.Template
	if can(auth.GetUser(c), auth.PermTemplatesGet) {
		var err error
		tpls, err = a.core.GetTemplates("", "", true, "", "")
		if err != nil {
			return err
		}
	}

	// Pre-selected lists from ?list_id query params (filtered by permission).
	var selIDs []int
	if raw := c.QueryParams()["list_id"]; len(raw) > 0 {
		ids, _ := parseStringIDs(raw)
		user := auth.GetUser(c)
		selIDs = user.GetPermittedListIDs(auth.PermTypeGet|auth.PermTypeManage, ids)
	}

	allLists, err := a.getViewableLists(c)
	if err != nil {
		return err
	}

	data := campaignView{
		adminView:       newAdminView(c, a.i18n.T("campaigns.newCampaign")+" / "+a.i18n.T("globals.terms.campaigns"), "", "campaigns.new"),
		IsNew:           true,
		Campaign:        models.Campaign{Type: models.CampaignTypeRegular, ContentType: models.CampaignContentTypeRichtext},
		Templates:       tpls,
		AllLists:        allLists,
		SelectedListIDs: selIDs,
	}

	return c.Render(http.StatusOK, "admin-campaign", data)
}

// ViewCampaign renders the single-page editor for an existing campaign. The
// tabs (campaign/content/attribs/archive) are inline on this page, deep-linked
// via the URL hash (#tab=<id>). Legacy per-tab paths (/campaigns/:id/:tab) are
// redirected to the canonical hash form for backward compatibility.
func (a *App) ViewCampaign(c *echo.Context) error {
	id := getID(c)

	switch c.Param("tab") {
	case "content", "attribs", "archive":
		return c.Redirect(http.StatusFound, fmt.Sprintf("%s/campaigns/%d#tab=%s", uriAdmin, id, c.Param("tab")))
	}

	// Check if the user has access to the campaign.
	if err := a.checkCampaignPerm(auth.PermTypeGet, id, c); err != nil {
		return err
	}

	camp, err := a.core.GetCampaign(id, "", "")
	if err != nil {
		return err
	}
	camp.Lists = maskRestrictedLists(auth.GetUser(c), camp.Lists)

	// Enrich the attached media with their public URL + thumbnail so the frontend
	// can render an image gallery. The stored media JSON only carries id + filename.
	if med := camp.ParsedMedia(); len(med) > 0 {
		for i := range med {
			// Look up the full media record for its URL + thumbnail. Media may have
			// been deleted (id 0), in which case fall back to the stored filename.
			if med[i].ID > 0 {
				if m, err := a.core.GetMedia(med[i].ID, "", "", a.media); err == nil {
					med[i].URL = m.URL
					med[i].ThumbURL = m.ThumbURL.String
					med[i].CreatedAt = m.CreatedAt
					continue
				}
			}
			med[i].URL = a.media.GetURL(med[i].Filename)
		}
		if b, err := json.Marshal(med); err == nil {
			camp.Media = b
		}
	}

	var tpls []models.Template
	if can(auth.GetUser(c), auth.PermTemplatesGet) {
		var err error
		tpls, err = a.core.GetTemplates("", "", true, "", "")
		if err != nil {
			return err
		}
	}

	allLists, err := a.getViewableLists(c)
	if err != nil {
		return err
	}

	// Public archive URL has the slug if its set or the campaign UUID otherwise.
	archiveURL := a.urlCfg.ArchiveURL
	if camp.ArchiveSlug.Valid {
		archiveURL, _ = url.JoinPath(a.urlCfg.ArchiveURL, camp.ArchiveSlug.String)
	} else {
		archiveURL, _ = url.JoinPath(a.urlCfg.ArchiveURL, camp.UUID)
	}

	data := campaignView{
		adminView:  newAdminView(c, camp.Name+" / "+a.i18n.T("globals.terms.campaigns"), "", "campaigns.all"),
		Campaign:   camp,
		Templates:  tpls,
		AllLists:   allLists,
		ArchiveURL: archiveURL,
	}

	// Show the overview with stats/analytics for the last 90 days.
	if data.Can(auth.PermCampaignsGetAnalytics) {
		var (
			now  = time.Now()
			from = now.AddDate(0, 0, -90).Format(time.RFC3339)
			ids  = []int{id}
		)

		// If the campaign is up to 4 weeks old, show daily interval, otherwise weekly.
		intVal := models.AnalyticsIntervalDay
		if camp.UpdatedAt.Valid && camp.UpdatedAt.Time.Before(now.AddDate(0, 0, -28)) {
			intVal = models.AnalyticsIntervalWeek
		}

		data.Analytics = &analyticsData{
			Interval: intVal,
			Items:    []models.AnalyticsItem{{ID: camp.ID, Name: camp.Name, Sent: camp.Sent}},
		}

		data.Analytics.Views, err = a.core.GetCampaignAnalyticsCounts(ids, models.AnalyticsTypeTotalViews, from, now.Format(time.RFC3339), intVal)
		if err != nil {
			return err
		}

		data.Analytics.Clicks, err = a.core.GetCampaignAnalyticsCounts(ids, models.AnalyticsTypeTotalClicks, from, now.Format(time.RFC3339), intVal)
		if err != nil {
			return err
		}

		data.Analytics.Links, err = a.core.GetCampaignAnalyticsLinks(ids, from, now.Format(time.RFC3339))
		if err != nil {
			return err
		}
	}

	return c.Render(http.StatusOK, "admin-campaign", data)
}

// ViewCampaigns renders the HTML list view for campaigns.
func (a *App) ViewCampaigns(c *echo.Context) error {
	camps, props, err := a.getViewCampaigns(c)
	if err != nil {
		return err
	}

	data := campaignsView{
		adminView: newAdminView(c, a.i18n.T("globals.terms.campaigns"), "", "campaigns.all"),
		Campaigns: camps,
		Page:      props,
	}

	return renderPaginated(c, "admin-campaigns", data, data.Page, len(camps))
}

// getViewCampaigns queries paginated campaigns for the HTML list view.
func (a *App) getViewCampaigns(c *echo.Context, listIDs ...int) ([]models.Campaign, models.PageProps, error) {
	q := makeQuery(c.Request().URL.Query(), campaignsQueryDefaults)

	// Get the authenticated user.
	user := auth.GetUser(c)

	// Either the user has campaigns:get_all permissions and can view all campaigns,
	// or the campaigns are filtered by the lists the user has get|manage access to.
	hasAllPerm := user.HasPerm(auth.PermCampaignsGetAll)
	var permittedLists []int
	if !hasAllPerm {
		hasAllPerm, permittedLists = user.GetPermittedLists(auth.PermTypeGet | auth.PermTypeManage)
	}

	if len(listIDs) > 0 {
		hasAllPerm, permittedLists = false, listIDs
	}

	// Run the DB query.
	pg := a.pg.NewFromURL(q)
	res, total, err := a.core.QueryCampaigns(q.Get("query"), q["status"], q["tag"], q.Get("type"),
		q.Get("order_by"), q.Get("order"), hasAllPerm, permittedLists, pg.Offset, pg.Limit)
	if err != nil {
		return nil, models.PageProps{}, err
	}

	// The list view doesn't need campaign bodies.
	for i := range res {
		res[i].Body = ""
		res[i].BodySource.Valid = false
		res[i].Lists = maskRestrictedLists(user, res[i].Lists)
	}

	return res, models.NewPageProps(q, total, pg.Page, pg.PerPage), nil
}

// GetCampaigns handles retrieval of campaigns.
func (a *App) GetCampaigns(c *echo.Context) error {
	// Get the authenticated user.
	user := auth.GetUser(c)

	var (
		hasAllPerm     = user.HasPerm(auth.PermCampaignsGetAll)
		permittedLists []int
	)

	if !hasAllPerm {
		// Either the user has campaigns:get_all permissions and can view all campaigns,
		// or the campaigns are filtered by the lists the user has get|manage access to.
		hasAllPerm, permittedLists = user.GetPermittedLists(auth.PermTypeGet | auth.PermTypeManage)
	}

	var (
		pg = a.pg.NewFromURL(c.Request().URL.Query())

		status    = c.QueryParams()["status"]
		tags      = c.QueryParams()["tag"]
		typ       = c.QueryParam("type")
		query     = strings.TrimSpace(c.FormValue("query"))
		orderBy   = c.FormValue("order_by")
		order     = c.FormValue("order")
		noBody, _ = strconv.ParseBool(c.QueryParam("no_body"))
	)

	// Query and retrieve campaigns from the DB.
	res, total, err := a.core.QueryCampaigns(query, status, tags, typ, orderBy, order, hasAllPerm, permittedLists, pg.Offset, pg.Limit)
	if err != nil {
		return err
	}

	// Remove the body from the response if requested.
	for i := range res {
		if noBody {
			res[i].Body = ""
			res[i].BodySource.Valid = false
		}
		res[i].Lists = maskRestrictedLists(user, res[i].Lists)
	}

	// Paginate the response.
	if len(res) == 0 {
		return c.JSON(http.StatusOK, okResp{models.PageResults{Results: []models.Campaign{}}})
	}

	out := models.PageResults{
		Results: res,
		PageProps: models.PageProps{
			Query:   query,
			Total:   total,
			Page:    pg.Page,
			PerPage: pg.PerPage,
		},
	}

	return c.JSON(http.StatusOK, okResp{out})
}

// GetCampaign handles retrieval of campaigns.
func (a *App) GetCampaign(c *echo.Context) error {
	// Get the campaign ID.
	id := getID(c)

	// Check if the user has access to the campaign.
	if err := a.checkCampaignPerm(auth.PermTypeGet, id, c); err != nil {
		return err
	}

	// Get the campaign from the DB.
	out, err := a.core.GetCampaign(id, "", "")
	if err != nil {
		return err
	}

	out.Lists = maskRestrictedLists(auth.GetUser(c), out.Lists)

	// Blank out the body if requested.
	noBody, _ := strconv.ParseBool(c.QueryParam("no_body"))
	if noBody {
		out.Body = ""
	}

	return c.JSON(http.StatusOK, okResp{out})
}

// PreviewCampaign renders the HTML preview of a campaign body.
func (a *App) PreviewCampaign(c *echo.Context) error {
	// Get the campaign ID.
	id := getID(c)

	// Check if the user has access to the campaign.
	if err := a.checkCampaignPerm(auth.PermTypeGet, id, c); err != nil {
		return err
	}

	var (
		isPost      = c.Request().Method == http.MethodPost
		contentType = c.FormValue("content_type")
		tplID, _    = strconv.Atoi(c.FormValue("template_id"))
	)
	// For visual content, template ID for previewing is irrelevant.
	if contentType == models.CampaignContentTypeVisual || tplID < 1 {
		tplID = 0
	}

	// Get the campaign from the DB for previewing with the `template_body` field.
	camp, err := a.core.GetCampaignForPreview(id, tplID)
	if err != nil {
		return err
	}

	if !canUseTemplate(auth.GetUser(c), tplID, camp.TemplateID.Int) {
		return auth.ErrPermDenied
	}

	// There's a body in the request to preview instead of the body in the DB.
	if isPost {
		camp.ContentType = contentType
		camp.Body = c.FormValue("body")
		camp.TemplateID = null.NewInt(tplID, tplID > 0)
	}

	// Use a dummy campaign ID to prevent views and clicks from {{ TrackView }}
	// and {{ TrackLink }} being registered on preview.
	camp.UUID = dummySubscriber.UUID
	if err := camp.CompileTemplate(a.manager.TemplateFuncs(&camp, models.CampPreview)); err != nil {
		a.log.Printf("error compiling template: %v", err)
		return echo.NewHTTPError(http.StatusBadRequest,
			a.i18n.Ts("templates.errorCompiling", "error", err.Error()))
	}

	// Render the message body.
	msg, err := a.manager.NewCampaignMessage(&camp, dummySubscriber)
	if err != nil {
		a.log.Printf("error rendering message: %v", err)
		return echo.NewHTTPError(http.StatusBadRequest,
			a.i18n.Ts("templates.errorRendering", "error", err.Error()))
	}

	// Plaintext headers for plain body.
	if camp.ContentType == models.CampaignContentTypePlain {
		c.Response().Header().Set("X-Content-Type-Options", "nosniff")
		return c.String(http.StatusOK, string(msg.Body()))
	}

	return renderSandboxedHTML(c, string(msg.Body()))
}

// PreviewCampaignArchive renders the public campaign archives page.
func (a *App) PreviewCampaignArchive(c *echo.Context) error {
	// Get the campaign ID.
	id := getID(c)

	// Check if the user has access to the campaign.
	if err := a.checkCampaignPerm(auth.PermTypeGet, id, c); err != nil {
		return err
	}

	// Fetch the campaign body from the DB.
	tplID, _ := strconv.Atoi(c.FormValue("template_id"))
	camp, err := a.core.GetCampaignForPreview(id, tplID)
	if err != nil {
		return err
	}

	if !canUseTemplate(auth.GetUser(c), tplID, camp.ArchiveTemplateID.Int) {
		return auth.ErrPermDenied
	}

	if typ := c.FormValue("content_type"); typ != "" && c.Request().PostForm.Has("body") {
		camp.ContentType = typ
		camp.Body = c.FormValue("body")
	}
	camp.ArchiveTemplateID = null.NewInt(tplID, tplID > 0)
	camp.ArchiveMeta = json.RawMessage([]byte(c.FormValue("archive_meta")))

	// "Compile" the campaign template with appropriate data.
	res, err := a.compileArchiveCampaigns([]models.Campaign{camp}, models.CampPreview)
	if err != nil {
		return err
	}

	// Render the campaign body.
	out := res[0].Campaign
	msg, err := a.manager.NewCampaignMessage(out, res[0].Subscriber)
	if err != nil {
		a.log.Printf("error rendering campaign: %v", err)
		return c.Render(http.StatusInternalServerError, tplMessage,
			makeMsgTpl(a.i18n.T("globals.terms.error"), "", a.i18n.Ts("public.errorFetchingCampaign")))
	}

	return renderSandboxedHTML(c, transformArchiveToTxt(msg))
}

// CampaignContent handles campaign content (body) format conversions.
func (a *App) CampaignContent(c *echo.Context) error {
	var camp campContentReq
	if err := c.Bind(&camp); err != nil {
		return err
	}

	// Convert formats, eg: markdown to HTML.
	out, err := camp.ConvertContent(camp.From, camp.To)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, err.Error())
	}

	return c.JSON(http.StatusOK, okResp{out})
}

// CreateCampaign handles campaign creation.
// Newly created campaigns are always drafts.
func (a *App) CreateCampaign(c *echo.Context) error {
	var o campReq
	if err := c.Bind(&o); err != nil {
		return err
	}

	// Filter lists against the current user's permitted lists.
	user := auth.GetUser(c)
	o.ListIDs = user.FilterListsByPerm(auth.PermTypeManage, o.ListIDs)
	if !canUseTemplate(user, o.TemplateID.Int, 0) || !canUseTemplate(user, o.ArchiveTemplateID.Int, 0) {
		return auth.ErrPermDenied
	}

	// If the campaign's 'opt-in', prepare a default message.
	switch o.Type {
	case models.CampaignTypeOptin:
		op, err := a.makeOptinCampaignMessage(o)
		if err != nil {
			return err
		}
		o = op
	case "", models.CampaignTypeRegular:
		o.Type = models.CampaignTypeRegular
	default:
		return echo.NewHTTPError(http.StatusBadRequest, a.i18n.Ts("globals.messages.invalidFields", "name", "type"))
	}

	if o.Messenger == "" {
		o.Messenger = email.MessengerName
	}
	if o.ArchiveTemplateID.Int == 0 {
		o.ArchiveTemplateID = o.TemplateID
	}

	// Validate.
	if c, err := a.validateCampaignFields(o); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, err.Error())
	} else {
		o = c
	}

	out, err := a.core.CreateCampaign(o.Campaign, o.ListIDs, o.MediaIDs)
	if err != nil {
		return err
	}
	a.audit(c, "campaign.created", models.JSON{"id": out.ID, "name": out.Name})

	return c.JSON(http.StatusOK, okResp{out})
}

// UpdateCampaign handles campaign modification.
// Campaigns that are done cannot be modified.
func (a *App) UpdateCampaign(c *echo.Context) error {
	// Get the campaign ID.
	id := getID(c)

	// Check if the user has access to the campaign.
	if err := a.checkCampaignPerm(auth.PermTypeManage, id, c); err != nil {
		return err
	}

	// Retrieve the campaign from the DB.
	cm, err := a.core.GetCampaign(id, "", "")
	if err != nil {
		return err
	}

	if !canEditCampaign(cm.Status) {
		return echo.NewHTTPError(http.StatusBadRequest, a.i18n.T("campaigns.cantUpdate"))
	}

	// Clear attribs to avoid merging old and new values as json.Unmarshal in JSON.scan() merges maps,
	// merging values already in the DB and incoming values. If this is nil, then DB values remain
	// unchanged.
	cm.Attribs = nil

	// Read the incoming params into the existing campaign fields from the DB.
	// This allows updating of values that have been sent whereas fields
	// that are not in the request retain the old values.
	o := campReq{Campaign: cm}
	if err := c.Bind(&o); err != nil {
		return err
	}

	// Filter lists against the current user's permitted lists.
	user := auth.GetUser(c)
	o.ListIDs = user.FilterListsByPerm(auth.PermTypeManage, o.ListIDs)
	if !canUseTemplate(user, o.TemplateID.Int, cm.TemplateID.Int) ||
		!canUseTemplate(user, o.ArchiveTemplateID.Int, cm.ArchiveTemplateID.Int) {
		return auth.ErrPermDenied
	}

	if c, err := a.validateCampaignFields(o); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, err.Error())
	} else {
		o = c
	}

	out, err := a.core.UpdateCampaign(id, o.Campaign, o.ListIDs, o.MediaIDs)
	if err != nil {
		return err
	}
	a.audit(c, "campaign.updated", models.JSON{"id": out.ID, "name": out.Name})

	return c.JSON(http.StatusOK, okResp{out})
}

// UpdateCampaignStatus handles campaign status modification.
func (a *App) UpdateCampaignStatus(c *echo.Context) error {
	// Get the campaign ID.
	id := getID(c)

	// Check if the user has access to the campaign.
	if err := a.checkCampaignPerm(auth.PermTypeManage, id, c); err != nil {
		return err
	}

	req := struct {
		Status string `json:"status"`
	}{}
	if err := c.Bind(&req); err != nil {
		return err
	}

	// Update the campaign status in the DB.
	out, err := a.core.UpdateCampaignStatus(id, req.Status)
	if err != nil {
		return err
	}
	a.audit(c, "campaign."+out.Status, models.JSON{"id": out.ID, "name": out.Name})

	// If the campaign is being stopped, send the signal to the manager to stop it in flight.
	if req.Status == models.CampaignStatusPaused || req.Status == models.CampaignStatusCancelled {
		a.manager.StopCampaign(id)
	}

	return c.JSON(http.StatusOK, okResp{out})
}

// UpdateCampaignArchive handles campaign status modification.
func (a *App) UpdateCampaignArchive(c *echo.Context) error {
	id := getID(c)

	// Check if the user has access to the campaign.
	if err := a.checkCampaignPerm(auth.PermTypeManage, id, c); err != nil {
		return err
	}

	camp, err := a.core.GetCampaignForPreview(id, 0)
	if err != nil {
		return err
	}

	req := struct {
		Archive     bool        `json:"archive"`
		TemplateID  null.Int    `json:"archive_template_id"`
		Meta        models.JSON `json:"archive_meta"`
		ArchiveSlug string      `json:"archive_slug"`
	}{TemplateID: camp.ArchiveTemplateID}
	if err := c.Bind(&req); err != nil {
		return err
	}

	if !canUseTemplate(auth.GetUser(c), req.TemplateID.Int, camp.ArchiveTemplateID.Int) {
		return auth.ErrPermDenied
	}
	if req.Archive {
		if err := a.validateCampaignTemplate(camp, req.TemplateID); err != nil {
			return echo.NewHTTPError(http.StatusBadRequest, err.Error())
		}
	}

	if req.ArchiveSlug != "" {
		// Format the slug to be alpha-numeric-dash.
		s := strings.ToLower(req.ArchiveSlug)
		s = strings.TrimSpace(reSlug.ReplaceAllString(s, " "))
		s = regexpSpaces.ReplaceAllString(s, "-")
		req.ArchiveSlug = s
	}

	if err := a.core.UpdateCampaignArchive(id, req.Archive, req.TemplateID.Int, req.Meta, req.ArchiveSlug); err != nil {
		return err
	}

	a.audit(c, "campaign.archive_updated", models.JSON{"id": id, "archive": req.Archive})
	return c.JSON(http.StatusOK, okResp{req})
}

// DeleteCampaign handles campaign deletion.
// Only scheduled campaigns that have not started yet can be deleted.
func (a *App) DeleteCampaign(c *echo.Context) error {
	// Get the campaign ID.
	id := getID(c)

	// Check if the user has access to the campaign.
	if err := a.checkCampaignPerm(auth.PermTypeManage, id, c); err != nil {
		return err
	}

	// Delete the campaign from the DB.
	if err := a.core.DeleteCampaign(id); err != nil {
		return err
	}
	a.audit(c, "campaign.deleted", models.JSON{"id": id})

	return c.JSON(http.StatusOK, okResp{true})
}

// DeleteCampaigns deletes multiple campaigns by IDs or by query.
func (a *App) DeleteCampaigns(c *echo.Context) error {
	// Get the authenticated user.
	user := auth.GetUser(c)

	var (
		hasAllPerm     = user.HasPerm(auth.PermCampaignsManageAll)
		permittedLists []int
	)

	if !hasAllPerm {
		// Either the user has campaigns:manage_all permissions and can manage all campaigns,
		// or the campaigns are filtered by the lists the user has manage access to.
		hasAllPerm, permittedLists = user.GetPermittedLists(auth.PermTypeManage)
	}

	var (
		ids   []int
		query string
		all   bool
	)

	// Check for IDs in query params.
	if len(c.Request().URL.Query()["id"]) > 0 {
		var err error
		ids, err = parseStringIDs(c.Request().URL.Query()["id"])
		if err != nil {
			return echo.NewHTTPError(http.StatusBadRequest,
				a.i18n.Ts("globals.messages.errorInvalidIDs", "error", err.Error()))
		}
	} else {
		// Check for query param.
		query = strings.TrimSpace(c.FormValue("query"))
		all = c.FormValue("all") == "true"
	}

	// Validate that either IDs or query is provided.
	if len(ids) == 0 && (query == "" && !all) {
		return echo.NewHTTPError(http.StatusBadRequest,
			a.i18n.Ts("globals.messages.errorInvalidIDs", "error", "id or query required"))
	}

	// Delete the campaigns from the DB.
	n, err := a.core.DeleteCampaigns(ids, query, c.QueryParams()["status"], c.QueryParams()["tag"], c.QueryParam("type"), hasAllPerm, permittedLists)
	if err != nil {
		return err
	}

	a.audit(c, "campaign.deleted", models.JSON{"count": n, "requested_ids": ids, "search": query != "", "all": all,
		"status": c.QueryParams()["status"], "tag": c.QueryParams()["tag"], "type": c.QueryParam("type")})
	return c.JSON(http.StatusOK, okResp{true})
}

// GetRunningCampaignStats returns stats of permitted running campaigns.
func (a *App) GetRunningCampaignStats(c *echo.Context) error {
	user := auth.GetUser(c)

	var permittedLists []int
	hasAllPerm := user.HasPerm(auth.PermCampaignsGetAll)
	if !hasAllPerm {
		hasAllPerm, permittedLists = user.GetPermittedLists(auth.PermTypeGet | auth.PermTypeManage)
	}

	// Get the running campaign stats from the DB.
	out, err := a.core.GetRunningCampaignStats(hasAllPerm, permittedLists)
	if err != nil {
		return err
	}

	if len(out) == 0 {
		return c.JSON(http.StatusOK, okResp{[]struct{}{}})
	}

	// Compute rate and stats.
	for i, c := range out {
		stats := a.manager.GetCampaignStats(c.ID)
		c.Sent = max(c.Sent, stats.Sent)
		out[i].Sent = c.Sent
		out[i].Rate = stats.SendRate

		if c.Started.Valid && c.UpdatedAt.Valid {
			diff := max(int(c.UpdatedAt.Time.Sub(c.Started.Time).Minutes()), 1)

			rate := c.Sent / diff
			if rate > c.Sent || rate > c.ToSend {
				rate = c.Sent
			}

			// Rate since the starting of the campaign.
			out[i].NetRate = rate

		}
	}

	return c.JSON(http.StatusOK, okResp{out})
}

// TestCampaign handles the sending of a campaign message to
// arbitrary subscribers for testing.
func (a *App) TestCampaign(c *echo.Context) error {
	// Get the campaign ID.
	id := getID(c)

	// Check if the user has access to the campaign.
	if err := a.checkCampaignPerm(auth.PermTypeManage, id, c); err != nil {
		return err
	}

	// Get and validate fields.
	var req campReq
	if err := c.Bind(&req); err != nil {
		return err
	}

	// Get the campaign from the DB for previewing.
	user := auth.GetUser(c)
	camp, err := a.core.GetCampaignForPreview(id, req.TemplateID.Int)
	if err != nil {
		return err
	}

	if !canUseTemplate(user, req.TemplateID.Int, camp.TemplateID.Int) {
		return auth.ErrPermDenied
	}

	// Test sends only use the email template.
	req.Archive = false
	if c, err := a.validateCampaignFields(req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, err.Error())
	} else {
		req = c
	}
	if len(req.SubscriberEmails) == 0 {
		return echo.NewHTTPError(http.StatusBadRequest, a.i18n.T("campaigns.noSubsToTest"))
	}

	// Sanitize subscriber e-mails.
	for i := range req.SubscriberEmails {
		req.SubscriberEmails[i] = strings.ToLower(strings.TrimSpace(req.SubscriberEmails[i]))
	}

	// Get the subscribers from the DB by their e-mails.
	subs, err := a.core.GetSubscribersByEmail(req.SubscriberEmails)
	if err != nil {
		return err
	}

	// Exclude subscribers from lists that the user doesn't have access to.
	validSubs := subs[:0]
	for _, s := range subs {
		if err := a.hasSubPerm(user, auth.PermTypeGet|auth.PermTypeManage, []int{s.ID}, false); err == nil {
			s.Lists = maskRestrictedLists(user, s.Lists)
			validSubs = append(validSubs, s)
		}
	}
	subs = validSubs

	// No subscribers.
	if len(subs) == 0 {
		return echo.NewHTTPError(http.StatusBadRequest, a.i18n.T("campaigns.noKnownSubsToTest"))
	}

	// Override certain values from the DB with incoming values.
	camp.Name = req.Name
	camp.Subject = req.Subject
	camp.FromEmail = req.FromEmail
	camp.Body = req.Body
	camp.AltBody = req.AltBody
	camp.Messenger = req.Messenger
	camp.ContentType = req.ContentType
	camp.Headers = req.Headers
	camp.TemplateID = req.TemplateID
	for _, id := range req.MediaIDs {
		if id > 0 {
			camp.MediaIDs = append(camp.MediaIDs, int64(id))
		}
	}

	// Send the test messages.
	queued := 0
	defer func() {
		if queued > 0 {
			a.audit(c, "campaign.test_queued", models.JSON{"id": id, "count": queued})
		}
	}()
	for _, s := range subs {
		sub := s

		if err := a.sendTestMessage(sub, &camp); err != nil {
			a.log.Printf("error sending test message: %v", err)
			return echo.NewHTTPError(http.StatusInternalServerError,
				a.i18n.Ts("campaigns.errorSendTest", "error", err.Error()))
		}
		queued++
	}

	return c.JSON(http.StatusOK, okResp{true})
}

// sendTestMessage takes a campaign and a subscriber and sends out a sample campaign message.
func (a *App) sendTestMessage(sub models.Subscriber, camp *models.Campaign) error {
	if err := a.manager.LoadInlineImages(camp); err != nil {
		a.log.Printf("error loading inline images: %v", err)
		return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}

	if err := camp.CompileTemplate(a.manager.TemplateFuncs(camp)); err != nil {
		a.log.Printf("error compiling template: %v", err)
		return echo.NewHTTPError(http.StatusInternalServerError,
			a.i18n.Ts("templates.errorCompiling", "error", err.Error()))
	}

	// Create a sample campaign message.
	msg, err := a.manager.NewCampaignMessage(camp, sub)
	if err != nil {
		a.log.Printf("error rendering message: %v", err)
		return echo.NewHTTPError(http.StatusNotFound, a.i18n.Ts("templates.errorRendering", "error", err.Error()))
	}

	return a.manager.PushCampaignMessage(msg)
}

// validateCampaignFields validates incoming campaign field values.
func (a *App) validateCampaignFields(c campReq) (campReq, error) {
	if c.FromEmail == "" {
		c.FromEmail = a.cfg.FromEmail
	} else if !models.HasTplExpr(c.FromEmail) && !reFromAddress.Match([]byte(c.FromEmail)) {
		if _, err := a.importer.SanitizeEmail(c.FromEmail); err != nil {
			return c, errors.New(a.i18n.T("campaigns.fieldInvalidFromEmail"))
		}
	}

	if !strHasLen(c.Name, 1, stdInputMaxLen) {
		return c, errors.New(a.i18n.T("campaigns.fieldInvalidName"))
	}

	// Larger char limit for subject as it can contain {{ go templating }} logic.
	if !strHasLen(c.Subject, 1, 5000) {
		return c, errors.New(a.i18n.T("campaigns.fieldInvalidSubject"))
	}

	// If no content-type is specified, default to richtext.
	if c.ContentType != models.CampaignContentTypeRichtext &&
		c.ContentType != models.CampaignContentTypeHTML &&
		c.ContentType != models.CampaignContentTypePlain &&
		c.ContentType != models.CampaignContentTypeVisual &&
		c.ContentType != models.CampaignContentTypeMarkdown &&
		c.ContentType != models.CampaignContentTypeMJML {
		c.ContentType = models.CampaignContentTypeRichtext
	}

	if c.ContentType != models.CampaignContentTypeVisual {
		c.BodySource.Valid = false
	}

	// If there's a "send_at" date, it should be in the future.
	if c.SendAt.Valid {
		if c.SendAt.Time.Before(time.Now()) {
			return c, errors.New(a.i18n.T("campaigns.fieldInvalidSendAt"))
		}
	}

	if len(c.ListIDs) == 0 {
		return c, errors.New(a.i18n.T("campaigns.fieldInvalidListIDs"))
	}

	if !a.manager.HasMessenger(c.Messenger) {
		// If it's a specific SMTP, but it's no longer available (removed/disabled), fall back to general email messenger.
		if strings.HasPrefix(c.Messenger, "email-") {
			c.Messenger = email.MessengerName
		} else {
			return c, errors.New(a.i18n.Ts("campaigns.fieldInvalidMessenger", "name", c.Messenger))
		}
	}

	// MJML templates can be None.
	c.TemplateID.Valid = c.TemplateID.Int > 0
	c.ArchiveTemplateID.Valid = c.ArchiveTemplateID.Int > 0

	if err := a.validateCampaignTemplate(c.Campaign, c.TemplateID); err != nil {
		return c, err
	}
	if c.Archive && c.ArchiveTemplateID != c.TemplateID {
		if err := a.validateCampaignTemplate(c.Campaign, c.ArchiveTemplateID); err != nil {
			return c, err
		}
	}

	if len(c.Headers) == 0 {
		c.Headers = make([]map[string]string, 0)
	}

	// Validate and initialize attribs.
	if c.Attribs != nil {
		if _, err := json.Marshal(c.Attribs); err != nil {
			return c, errors.New(a.i18n.T("subscribers.invalidJSON"))
		}
	}

	if len(c.ArchiveMeta) == 0 {
		c.ArchiveMeta = json.RawMessage("{}")
	}

	if c.ArchiveSlug.String != "" {
		// Format the slug to be alpha-numeric-dash.
		s := strings.ToLower(c.ArchiveSlug.String)
		s = strings.TrimSpace(reSlug.ReplaceAllString(s, " "))
		s = regexpSpaces.ReplaceAllString(s, "-")

		c.ArchiveSlug = null.NewString(s, true)
	} else {
		// If there's no slug set, set it to NULL in the DB.
		c.ArchiveSlug.Valid = false
	}

	return c, nil
}

// makeOptinCampaignMessage makes a default opt-in campaign message body.
func (a *App) makeOptinCampaignMessage(o campReq) (campReq, error) {
	if len(o.ListIDs) == 0 {
		return o, echo.NewHTTPError(http.StatusBadRequest, a.i18n.T("campaigns.fieldInvalidListIDs"))
	}

	// Fetch double opt-in lists from the given list IDs from the DB.
	lists, err := a.core.GetListsByOptin(o.ListIDs, nil, models.ListOptinDouble)
	if err != nil {
		return o, err
	}

	// There are no double opt-in lists.
	if len(lists) == 0 {
		return o, echo.NewHTTPError(http.StatusBadRequest, a.i18n.T("campaigns.noOptinLists"))
	}

	// Construct the opt-in URL with list IDs.
	listIDs := url.Values{}
	for _, l := range lists {
		listIDs.Add("l", l.UUID)
	}

	optinURLAttr := template.HTMLAttr(fmt.Sprintf("href=\"{{ OptinURL . `%s` }}\"", listIDs.Encode()))

	// Prepare sample opt-in message for the campaign.
	var b bytes.Buffer

	if err := notifs.Tpls.ExecuteTemplate(&b, "optin-campaign", struct {
		Lists        []models.List
		OptinURLAttr template.HTMLAttr
	}{lists, optinURLAttr}); err != nil {
		a.log.Printf("error compiling 'optin-campaign' template: %v", err)
		return o, echo.NewHTTPError(http.StatusBadRequest,
			a.i18n.Ts("templates.errorCompiling", "error", err.Error()))
	}

	o.Body = b.String()
	return o, nil
}

// checkCampaignPerm checks if the user has get or manage access to the given campaign.
// Either the user has blanket get_all/manage_all permissions, or the campaign
// belongs to lists that the user has access to.
func (a *App) checkCampaignPerm(types auth.PermType, id int, c *echo.Context) error {
	// Get the authenticated user.
	user := auth.GetUser(c)

	perm := auth.PermCampaignsGet
	listPerm := auth.PermTypeGet | auth.PermTypeManage
	if types&auth.PermTypeGet != 0 {
		// It's a get request and there's a blanket get all permission.
		if user.HasPerm(auth.PermCampaignsGetAll) {
			return nil
		}
	} else {
		// It's a manage request and there's a blanket manage_all permission.
		if user.HasPerm(auth.PermCampaignsManageAll) {
			return nil
		}

		perm = auth.PermCampaignsManage
		listPerm = auth.PermTypeManage
	}

	// There are no *_all campaign permissions. Instead, check if the user access
	// blanket get_all/manage_all list permissions. If yes, then the user can access
	// all campaigns. If there are no *_all permissions, then ensure that the
	// campaign belongs to the lists that the user has access to.
	if hasAllPerm, permittedListIDs := user.GetPermittedLists(listPerm); !hasAllPerm {
		if ok, err := a.core.CampaignHasLists(id, permittedListIDs, types&auth.PermTypeGet == 0); err != nil {
			return err
		} else if !ok {
			return echo.NewHTTPError(http.StatusForbidden,
				a.i18n.Ts("globals.messages.permissionDenied", "name", perm))
		}
	}

	return nil
}

// validateCampaignTemplate compiles the campaign template.
func (a *App) validateCampaignTemplate(c models.Campaign, id null.Int) error {
	c.TemplateID = id
	c.TemplateBody = ""
	if id.Int > 0 && c.ContentType != models.CampaignContentTypeVisual {
		tpl, err := a.core.GetTemplate(id.Int, false)
		if err != nil {
			return err
		}
		c.TemplateBody = tpl.Body
	}

	if err := c.CompileTemplate(a.manager.TemplateFuncs(&c)); err != nil {
		return errors.New(a.i18n.Ts("campaigns.fieldInvalidBody", "error", err.Error()))
	}

	return nil
}

// canEditCampaign returns true if a campaign is in a status where updating
// its properties is allowed.
func canEditCampaign(status string) bool {
	return status == models.CampaignStatusDraft ||
		status == models.CampaignStatusPaused ||
		status == models.CampaignStatusScheduled
}

// canUseTemplate checks if the user can use the given template.
func canUseTemplate(user auth.User, id, currentID int) bool {
	return id == 0 || id == currentID || user.HasPerm(auth.PermTemplatesGet)
}
