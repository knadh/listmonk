package main

import (
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/knadh/listmonk/internal/auth"
	"github.com/knadh/listmonk/internal/core"
	"github.com/knadh/listmonk/internal/notifs"
	"github.com/knadh/listmonk/internal/tmptokens"
	"github.com/knadh/listmonk/internal/utils"
	"github.com/knadh/listmonk/models"
	"github.com/labstack/echo/v5"
	"github.com/pquerna/otp/totp"
	"gopkg.in/volatiletech/null.v6"
)

var (
	reUsername = regexp.MustCompile(`^[a-zA-Z0-9_\-\.@]+$`)

	// usersQueryDefaults is the allow list of filter query params.
	usersQueryDefaults = map[string]string{
		"type":         "",
		"status":       "",
		"user_role_id": "",
		"list_role_id": "",
		"order_by":     models.FieldCreatedAt,
		"order":        models.OrderAsc,
	}

	// userLogQueryDefaults is the allow list of audit log query params.
	userLogQueryDefaults = map[string]string{
		"page":     "",
		"per_page": "",
		"event":    "",
	}
)

// emailChange binds a verification link to an account and its current e-mail.
type emailChange struct {
	UserID    int
	Username  string
	OldEmail  string
	Email     string
	SessionID string
}

// usersView is the admin page view for the users list page.
type usersView struct {
	adminView

	Users []auth.User
	Page  models.PageProps

	// Filters.
	Type         string
	Status       string
	UserRoleID   int
	UserRoleName string
	ListRoleID   int
	ListRoleName string
}

// userView is the admin page view for a single user's add/edit form.
type userView struct {
	adminView

	User      auth.User
	IsNew     bool
	UserRoles []auth.Role
	ListRoles []auth.ListRole

	// Tabs (user, sessions, audit).
	Tab      string
	Sessions []auth.Session
	Logs     []models.UserLog
	Page     models.PageProps
}

// ViewUsers renders the HTML view listing all users.
func (a *App) ViewUsers(c *echo.Context) error {
	// Whitelisted filter params.
	q := makeQuery(c.Request().URL.Query(), usersQueryDefaults)
	var (
		fType        = q.Get("type")
		fStatus      = q.Get("status")
		fUserRole, _ = strconv.Atoi(q.Get("user_role_id"))
		fListRole, _ = strconv.Atoi(q.Get("list_role_id"))
	)

	// Filtering is done in SQL.
	users, err := a.core.GetUsers(fType, fStatus, fUserRole, fListRole, q.Get("order_by"), q.Get("order"))
	if err != nil {
		return err
	}

	data := usersView{
		adminView:  newAdminView(c, a.i18n.T("globals.terms.users"), "", "users.users"),
		Type:       fType,
		Status:     fStatus,
		UserRoleID: fUserRole,
		ListRoleID: fListRole,
	}

	for n := range users {
		// Empty the password hash.
		users[n].Password = null.String{}

		// Capture the role names for rendering in the filter badges on the admin UI.
		if fUserRole > 0 {
			data.UserRoleName = users[n].UserRole.Name
		}
		if fListRole > 0 && users[n].ListRole != nil {
			data.ListRoleName = users[n].ListRole.Name
		}
	}

	data.Users = users
	data.Page = models.NewPageProps(q, len(users), 1, 0)

	return c.Render(http.StatusOK, "admin-users", data)
}

// ViewUserSessions renders the login sessions tab of a user.
func (a *App) ViewUserSessions(c *echo.Context) error {
	user, err := a.core.GetUser(getID(c), "", "")
	if err != nil {
		return err
	}
	if user.Type == auth.UserTypeAPI {
		return echo.NewHTTPError(http.StatusBadRequest, a.i18n.T("users.invalidRequest"))
	}
	user.Password = null.String{}
	user.TwofaKey = null.String{}

	sessions, err := a.core.GetUserSessions(user.ID, auth.GetSessionID(c))
	if err != nil {
		return err
	}

	return c.Render(http.StatusOK, "admin-user", userView{
		adminView: newAdminView(c, user.Name+" / "+a.i18n.T("users.sessions"), "", "users.users"),
		Tab:       "sessions",
		User:      user,
		Sessions:  sessions,
	})
}

// ViewAuditLog renders the global audit log or a user's audit tab.
func (a *App) ViewAuditLog(c *echo.Context) error {
	var (
		title = a.i18n.T("users.auditLog")
		view  = "admin-audit-log"
		data  = userView{adminView: newAdminView(c, title, "", "settings.audit")}
	)
	if id, ok := c.Get("id").(int); ok {
		user, err := a.core.GetUser(id, "", "")
		if err != nil {
			return err
		}
		view = "admin-user"
		data.adminView = newAdminView(c, user.Name+" / "+title, "", "users.users")
		user.Password = null.String{}
		user.TwofaKey = null.String{}
		data.User = user
		data.Tab = "audit"
	}

	q := makeQuery(c.Request().URL.Query(), userLogQueryDefaults)
	// The shared paginator also supports unbounded API requests.
	if n, _ := strconv.Atoi(q.Get("per_page")); n < 1 || n > 50 {
		q.Del("per_page")
	}
	pg := a.pg.NewFromURL(q)
	logs, total, err := a.core.QueryUserLog(data.User.ID, q.Get("event"), pg.Offset, pg.Limit)
	if err != nil {
		return err
	}
	data.Logs = logs
	data.Page = models.NewPageProps(q, total, pg.Page, pg.PerPage)
	return renderPaginated(c, view, data, data.Page, len(logs))
}

// DeleteAuditLog clears the global log or a user's log, optionally before a cutoff.
func (a *App) DeleteAuditLog(c *echo.Context) error {
	if c.QueryParam("event") != "" {
		return echo.NewHTTPError(http.StatusBadRequest, a.i18n.T("globals.messages.invalidData"))
	}
	id, _ := c.Get("id").(int)
	if id > 0 {
		if _, err := a.core.GetUser(id, "", ""); err != nil {
			return err
		}
	}
	var before *time.Time
	if c.QueryParams().Has("before") {
		t, err := time.Parse(time.RFC3339, c.QueryParam("before"))
		if err != nil {
			return echo.NewHTTPError(http.StatusBadRequest, a.i18n.T("globals.messages.invalidData"))
		}
		before = &t
	}
	n, err := a.core.DeleteUserLog(id, before, auth.GetUser(c), c.RealIP(), c.Request().UserAgent())
	if err != nil {
		return err
	}

	return c.JSON(http.StatusOK, okResp{struct {
		Count int `json:"count"`
	}{n}})
}

// ViewUser renders the HTML add/edit form for a user. It handles both the "new user"
// (no ID) and the "edit user" (ID in the URI) cases.
func (a *App) ViewUser(c *echo.Context) error {
	var (
		user  auth.User
		isNew = true
	)
	if c.Get("id") != nil {
		out, err := a.core.GetUser(getID(c), "", "")
		if err != nil {
			return err
		}

		out.Password = null.String{}
		user = out
		isNew = false
	}

	// Roles for the role selectors.
	var (
		userRoles []auth.Role
		listRoles []auth.ListRole
	)
	if can(auth.GetUser(c), auth.PermRolesGet) {
		var err error
		userRoles, listRoles, err = a.getRoles()
		if err != nil {
			return err
		}
	}

	title := a.i18n.T("users.newUser")
	if !isNew {
		title = user.Name
	}
	title = fmt.Sprintf("%s / %s", title, a.i18n.T("globals.terms.users"))

	data := userView{
		adminView: newAdminView(c, title, "", "users.users"),
		Tab:       "user",
		User:      user,
		IsNew:     isNew,
		UserRoles: userRoles,
		ListRoles: listRoles,
	}

	return c.Render(http.StatusOK, "admin-user", data)
}

// profileView is the admin page view for the logged in user's profile.
type profileView struct {
	adminView

	User           auth.User
	CanManageTOTP  bool
	PasskeyEnabled bool
	Passkeys       []auth.Passkey
	TwofaMandatory bool
	Sessions       []auth.Session
}

// ViewProfile renders the HTML view for the logged in user's profile.
func (a *App) ViewProfile(c *echo.Context) error {
	user := auth.GetUser(c)

	// Blank out the password hash before sending (obviously!).
	user.Password = null.String{}

	data := profileView{
		adminView:      newAdminView(c, a.i18n.T("globals.terms.profile"), "", "globals.terms.profile"),
		User:           user,
		CanManageTOTP:  a.cfg.Security.EnablePasswordLogin && canManageTwofa(user),
		TwofaMandatory: a.isTwofaMandatory(user),
	}
	data.TwofaRequired = a.twofaPending(c)

	if a.passkeys != nil && canManageTwofa(user) {
		keys, err := a.core.GetPasskeys(user.ID)
		if err != nil {
			return err
		}

		data.PasskeyEnabled = true
		data.Passkeys = keys
	}

	if user.Type != auth.UserTypeAPI {
		sessions, err := a.core.GetUserSessions(user.ID, auth.GetSessionID(c))
		if err != nil {
			return err
		}
		data.Sessions = sessions
	}

	return c.Render(http.StatusOK, "admin-profile", data)
}

// getRoles fetches user and list roles for the user-form role selectors.
func (a *App) getRoles() ([]auth.Role, []auth.ListRole, error) {
	userRoles, err := a.core.GetRoles("", "", "")
	if err != nil {
		return nil, nil, err
	}
	listRoles, err := a.core.GetListRoles("", "", "")
	if err != nil {
		return nil, nil, err
	}
	return userRoles, listRoles, nil
}

// GetUser retrieves a single user by ID.
func (a *App) GetUser(c *echo.Context) error {
	// Get the user from the DB.
	id := getID(c)
	out, err := a.core.GetUser(id, "", "")
	if err != nil {
		return err
	}

	// Blank out the password hash in the response.
	out.Password = null.String{}

	return c.JSON(http.StatusOK, okResp{out})
}

// GetUsers retrieves all users.
func (a *App) GetUsers(c *echo.Context) error {
	// Get all users from the DB.
	out, err := a.core.GetUsers("", "", 0, 0, c.QueryParam("order_by"), c.QueryParam("order"))
	if err != nil {
		return err
	}

	// Blank out the password hash in the response.
	for n := range out {
		out[n].Password = null.String{}
	}

	return c.JSON(http.StatusOK, okResp{out})
}

// CreateUser handles user creation.
func (a *App) CreateUser(c *echo.Context) error {
	var u auth.User
	if err := c.Bind(&u); err != nil {
		return err
	}

	u.Username = strings.TrimSpace(u.Username)
	u.Name = strings.TrimSpace(u.Name)
	email := strings.ToLower(strings.TrimSpace(u.Email.String))

	// Validate fields.
	if u.Type != auth.UserTypeUser && u.Type != auth.UserTypeAPI {
		return echo.NewHTTPError(http.StatusBadRequest, a.i18n.Ts("globals.messages.invalidFields", "name", "type"))
	}
	if u.Status != auth.UserStatusEnabled && u.Status != auth.UserStatusDisabled {
		return echo.NewHTTPError(http.StatusBadRequest, a.i18n.Ts("globals.messages.invalidFields", "name", "status"))
	}
	if !strHasLen(u.Username, 3, stdInputMaxLen) {
		return echo.NewHTTPError(http.StatusBadRequest, a.i18n.Ts("globals.messages.invalidFields", "name", "username"))
	}
	if !reUsername.MatchString(u.Username) {
		return echo.NewHTTPError(http.StatusBadRequest, a.i18n.Ts("globals.messages.invalidFields", "name", "username"))
	}
	if u.Type != auth.UserTypeAPI {
		if !utils.ValidateEmail(email) {
			return echo.NewHTTPError(http.StatusBadRequest, a.i18n.Ts("globals.messages.invalidFields", "name", "email"))
		}
		if u.PasswordLogin {
			if !strHasLen(u.Password.String, 8, stdInputMaxLen) {
				return echo.NewHTTPError(http.StatusBadRequest, a.i18n.Ts("globals.messages.invalidFields", "name", "password"))
			}
		}

		u.Email = null.String{String: email, Valid: true}
	}

	if u.Name == "" {
		u.Name = u.Username
	}

	// Create the user in the DB.
	user, err := a.core.CreateUser(u)
	if err != nil {
		return err
	}

	// Blank out the password hash in the response.
	if user.Type != auth.UserTypeAPI {
		user.Password = null.String{}
		a.audit(c, "user.created", userLogMeta(user))
	} else {
		a.audit(c, "api.token_created", userLogMeta(user))
	}

	// Cache the API token for in-memory, off-DB /api/* request auth.
	if _, err := cacheUsers(a.core, a.auth); err != nil {
		return err
	}

	return c.JSON(http.StatusOK, okResp{user})
}

// UpdateUser handles user modification.
func (a *App) UpdateUser(c *echo.Context) error {
	// Incoming params.
	var u auth.User
	if err := c.Bind(&u); err != nil {
		return err
	}

	u.Username = strings.TrimSpace(u.Username)
	u.Name = strings.TrimSpace(u.Name)
	email := strings.ToLower(strings.TrimSpace(u.Email.String))

	// Validate fields.
	if u.Type != "" && u.Type != auth.UserTypeUser && u.Type != auth.UserTypeAPI {
		return echo.NewHTTPError(http.StatusBadRequest, a.i18n.Ts("globals.messages.invalidFields", "name", "type"))
	}
	if u.Status != "" && u.Status != auth.UserStatusEnabled && u.Status != auth.UserStatusDisabled {
		return echo.NewHTTPError(http.StatusBadRequest, a.i18n.Ts("globals.messages.invalidFields", "name", "status"))
	}
	if !strHasLen(u.Username, 3, stdInputMaxLen) {
		return echo.NewHTTPError(http.StatusBadRequest, a.i18n.Ts("globals.messages.invalidFields", "name", "username"))
	}
	if !reUsername.MatchString(u.Username) {
		return echo.NewHTTPError(http.StatusBadRequest, a.i18n.Ts("globals.messages.invalidFields", "name", "username"))
	}

	// Get the user ID and the existing record.
	id := getID(c)
	prev, err := a.core.GetUser(id, "", "")
	if err != nil {
		return err
	}

	if u.Type != auth.UserTypeAPI {
		if !utils.ValidateEmail(email) {
			return echo.NewHTTPError(http.StatusBadRequest, a.i18n.Ts("globals.messages.invalidFields", "name", "email"))
		}

		// Validate password if password login is enabled.
		if u.PasswordLogin {
			if u.Password.String != "" {
				// If a password is sent, validate it before updating in the DB. If it's not set, leave the password in the DB untouched.
				if !strHasLen(u.Password.String, 8, stdInputMaxLen) {
					return echo.NewHTTPError(http.StatusBadRequest, a.i18n.Ts("globals.messages.invalidFields", "name", "password"))
				}
			} else {
				// If password login is enabled, but there's no password in the DB and there's no incoming
				// password, throw an error.
				if !prev.HasPassword {
					return echo.NewHTTPError(http.StatusBadRequest, a.i18n.Ts("globals.messages.invalidFields", "name", "password"))
				}
			}
		}

		u.Email = null.String{String: email, Valid: true}
	}

	// Default the name to username if not set.
	if u.Name == "" {
		u.Name = u.Username
	}

	// Update the user in the DB.
	user, err := a.core.UpdateUser(id, u)
	if err != nil {
		return err
	}

	// Blank out the password hash in the response.
	user.Password = null.String{}

	meta := userLogMeta(user)
	meta["previous_user_role_id"] = prev.UserRole.ID
	meta["previous_list_role_id"] = prev.ListRoleID
	meta["previous_status"] = prev.Status
	meta["previous_password_login"] = prev.Type == auth.UserTypeUser && prev.PasswordLogin
	meta["password_changed"] = user.Type == auth.UserTypeUser && user.PasswordLogin && u.Password.String != ""
	meta["email_changed"] = prev.Email.String != user.Email.String
	a.audit(c, "user.updated", meta)

	// Invalidate pending links and sessions on credential changes or account deactivation.
	if u.Password.String != "" || prev.Email.String != user.Email.String ||
		user.Status != auth.UserStatusEnabled || (prev.PasswordLogin && !user.PasswordLogin) {
		deleteRecoveryTokens(id, prev.Email.String)
		if err := a.core.DeleteUserSessions(id, ""); err != nil {
			a.log.Printf("error destroying sessions on admin user update for user_id=%d: %v", id, err)
		}
	}

	// Cache the API token for in-memory, off-DB /api/* request auth.
	if _, err := cacheUsers(a.core, a.auth); err != nil {
		return err
	}

	return c.JSON(http.StatusOK, okResp{user})
}

// DeleteUser handles the deletion of a single user by ID.
func (a *App) DeleteUser(c *echo.Context) error {
	// Delete the user(s) from the DB.
	deleted, err := a.core.DeleteUsers([]int{getID(c)})
	if err != nil {
		return err
	}
	a.auditDeletedUsers(c, deleted)

	// Cache the API token for in-memory, off-DB /api/* request auth.
	if _, err := cacheUsers(a.core, a.auth); err != nil {
		return err
	}

	return c.JSON(http.StatusOK, okResp{true})
}

// DeleteUserSessions destroys all login sessions of a user. The active session
// of the admin (if they clear their own) is retained.
func (a *App) DeleteUserSessions(c *echo.Context) error {
	user, err := a.core.GetUser(getID(c), "", "")
	if err != nil {
		return err
	}
	if user.Type == auth.UserTypeAPI {
		return echo.NewHTTPError(http.StatusBadRequest, a.i18n.T("users.invalidRequest"))
	}

	return a.clearSessions(c, user.ID)
}

// DeleteProfileSessions deletes all of a user's own sessions. The current session is retained.
func (a *App) DeleteProfileSessions(c *echo.Context) error {
	user := auth.GetUser(c)
	return a.clearSessions(c, user.ID)
}

func (a *App) clearSessions(c *echo.Context, userID int) error {
	n, err := a.core.ClearSessions(userID, c.Param("session"), auth.GetSessionID(c))
	if err != nil {
		return err
	}
	if n > 0 {
		a.audit(c, "sessions.revoked", models.JSON{"user_id": userID, "count": n})
	}
	return c.JSON(http.StatusOK, okResp{true})
}

// RemoveUserTOTP resets another user's TOTP and signs them out.
func (a *App) RemoveUserTOTP(c *echo.Context) error {
	user, err := a.core.GetUser(getID(c), "", "")
	if err != nil {
		return err
	}

	if user.ID == auth.GetUser(c).ID || user.Type == auth.UserTypeAPI || user.TwofaType != models.TwofaTypeTOTP {
		return echo.NewHTTPError(http.StatusBadRequest, a.i18n.T("users.invalidRequest"))
	}

	if err := a.core.SetTwoFA(user.ID, models.TwofaTypeNone, "", ""); err != nil {
		return err
	}
	a.audit(c, "credentials.totp_disabled", models.JSON{"id": user.ID, "username": user.Username})

	return c.JSON(http.StatusOK, okResp{true})
}

// DeleteUsers handles user deletion, either a single one (ID in the URI), or a list.
func (a *App) DeleteUsers(c *echo.Context) error {
	ids, err := getQueryInts("id", c.QueryParams())
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, a.i18n.T("globals.messages.invalidID"))
	}

	// Delete the user(s) from the DB.
	deleted, err := a.core.DeleteUsers(ids)
	if err != nil {
		return err
	}
	a.auditDeletedUsers(c, deleted)

	// Cache the API token for in-memory, off-DB /api/* request auth.
	if _, err := cacheUsers(a.core, a.auth); err != nil {
		return err
	}

	return c.JSON(http.StatusOK, okResp{true})
}

// GetUserProfile fetches the uesr profile for the currently logged in user.
func (a *App) GetUserProfile(c *echo.Context) error {
	// Get the authenticated user.
	user := auth.GetUser(c)

	// Blank out the password hash in the response.
	user.Password.String = ""
	user.Password.Valid = false

	return c.JSON(http.StatusOK, okResp{user})
}

// UpdateUserProfile updates the current user's profile.
func (a *App) UpdateUserProfile(c *echo.Context) error {
	// Get the authenticated user.
	user := auth.GetUser(c)

	// Incoming params.
	var req struct {
		auth.User
		CurrentPassword string `json:"current_password"`
	}
	if err := c.Bind(&req); err != nil {
		return err
	}

	u := req.User
	u.PasswordLogin = user.PasswordLogin
	u.Name = strings.TrimSpace(u.Name)

	if u.PasswordLogin && u.Password.String != "" {
		if !strHasLen(u.Password.String, 8, stdInputMaxLen) {
			return echo.NewHTTPError(http.StatusBadRequest, a.i18n.Ts("globals.messages.invalidFields", "name", "password"))
		}

		// Verify the current password.
		if _, err := a.verifyPassword(user.Username, req.CurrentPassword); err != nil {
			return err
		}
	}

	// Update the user in the DB.
	out, err := a.core.UpdateUserProfile(user.ID, u)
	if err != nil {
		return err
	}

	if out.Name != user.Name {
		a.audit(c, "profile.updated", models.JSON{"name_changed": true})
	}

	// If password was changed, destroy all existing sessions for the user except for the current one.
	if u.PasswordLogin && u.Password.String != "" {
		a.audit(c, "credentials.password_changed", nil)
		deleteRecoveryTokens(user.ID, user.Email.String)
		if err := a.core.DeleteUserSessions(user.ID, auth.GetSessionID(c)); err != nil {
			a.log.Printf("error destroying sessions after profile password change for user_id=%d: %v", user.ID, err)
		}
	}

	// Blank out the password hash in the response.
	out.Password = null.String{}

	return c.JSON(http.StatusOK, okResp{out})
}

// RequestEmailChange sends a verification link to the proposed e-mail address.
func (a *App) RequestEmailChange(c *echo.Context) error {
	user := auth.GetUser(c)
	if !user.PasswordLogin || user.Type == auth.UserTypeAPI {
		return echo.NewHTTPError(http.StatusForbidden, a.i18n.T("public.invalidFeature"))
	}

	// Validate e-mail.
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := c.Bind(&req); err != nil {
		return err
	}
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	if !utils.ValidateEmail(req.Email) || strings.EqualFold(req.Email, user.Email.String) {
		return echo.NewHTTPError(http.StatusBadRequest, a.i18n.Ts("globals.messages.invalidFields", "name", "email"))
	}

	// Verify the password.
	if _, err := a.verifyPassword(user.Username, req.Password); err != nil {
		return err
	}

	// Reject addresses already assigned to another account before sending mail.
	if _, err := a.core.GetUser(0, "", req.Email); err == nil {
		return echo.NewHTTPError(http.StatusConflict, a.i18n.T("subscribers.emailExists"))
	} else if httpErr, ok := err.(*echo.HTTPError); !ok || httpErr.Code != http.StatusNotFound {
		return err
	}

	// Set up a temp request ID to e-mail.
	token, err := generateRandomString(tmpAuthTokenLen)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, a.i18n.T("globals.messages.internalError"))
	}

	// Allow one verification e-mail per minute per user.
	rateKey := fmt.Sprintf("email-change-rate:%d", user.ID)
	if tmptokens.SetNX(rateKey, time.Minute, token).(string) != token {
		return echo.NewHTTPError(http.StatusTooManyRequests, a.i18n.T("users.emailChangeRateLimit"))
	}

	// Set the token.
	key := "email-change:" + token
	tmptokens.Set(key, 30*time.Minute, emailChange{UserID: user.ID, Username: user.Username, OldEmail: user.Email.String, Email: req.Email, SessionID: auth.GetSessionID(c)})

	// Send the verification e-mail.
	data := struct {
		VerifyURL string
		OldEmail  string
		Email     string
		IP        string
		UserAgent string
	}{
		OldEmail:  user.Email.String,
		Email:     req.Email,
		IP:        c.RealIP(),
		UserAgent: c.Request().UserAgent(),
		VerifyURL: fmt.Sprintf("%s/admin/verify-email?token=%s", a.urlCfg.RootURL, token),
	}
	if err := notifs.Notify([]string{req.Email}, a.i18n.T("email.emailChange.subject"), notifs.TplVerifyEmail, data, nil); err != nil {
		tmptokens.Delete(key)
		a.log.Printf("error sending e-mail verification: %v", err)

		return echo.NewHTTPError(http.StatusInternalServerError, a.i18n.T("globals.messages.internalError"))
	}

	return c.JSON(http.StatusOK, okResp{true})
}

// VerifyEmail renders the verification page and consumes the link on POST.
func (a *App) VerifyEmail(c *echo.Context) error {
	c.Response().Header().Set("Cache-Control", "no-store")
	c.Response().Header().Set("Referrer-Policy", "no-referrer")
	if c.Request().Method == http.MethodGet {
		return c.Render(http.StatusOK, "verify-email", struct {
			publicTpl
			Token string
		}{publicTpl: publicTpl{Title: a.i18n.T("users.verifyEmail")}, Token: c.QueryParam("token")})
	}

	// Verify the token.
	data, err := tmptokens.Get("email-change:" + c.FormValue("token"))
	if err != nil {
		return c.Render(http.StatusBadRequest, tplMessage, makeMsgTpl(a.i18n.T("users.verifyEmail"), "", a.i18n.T("users.invalidRequest")))
	}

	change, ok := data.(emailChange)
	if !ok {
		return echo.NewHTTPError(http.StatusBadRequest, a.i18n.T("users.invalidRequest"))
	}

	// Verified. Update the user's e-mail.
	if err := a.core.UpdateUserEmail(change.UserID, change.OldEmail, change.Email); err != nil {
		return c.Render(http.StatusBadRequest, tplMessage, makeMsgTpl(a.i18n.T("users.verifyEmail"), "", a.i18n.T("users.invalidRequest")))
	}

	a.auditUser(c, auth.User{ID: change.UserID, Username: change.Username}, "credentials.email_changed", nil)

	// Invalidate pending links and all sessions except the current one.
	deleteRecoveryTokens(change.UserID, change.OldEmail)
	if err := a.core.DeleteUserSessions(change.UserID, change.SessionID); err != nil {
		a.log.Printf("error destroying sessions after e-mail change for user_id=%d: %v", change.UserID, err)
	}

	return c.Render(http.StatusOK, tplMessage, makeMsgTpl(a.i18n.T("users.verifyEmail"), "", a.i18n.T("users.emailChanged")))
}

// EnableTOTP enables or resets TOTP after verifying the user and the new code.
func (a *App) EnableTOTP(c *echo.Context) error {
	var req struct {
		identityRequest
		Code string `json:"code"`
	}
	if err := c.Bind(&req); err != nil {
		return err
	}

	if err := a.verifyIdentity(c, req.identityRequest); err != nil {
		return err
	}

	// Validate the code against the key generated for this session and consume
	// it only if it's still the same key (a newer QR may have replaced it).
	key := totpSetupPrefix + auth.GetSessionID(c)
	data, _ := tmptokens.Check(key)
	secret, _ := data.(string)
	if secret == "" || !totp.Validate(strings.TrimSpace(req.Code), secret) || !tmptokens.Match(key, secret, true) {
		a.audit(c, "credentials.verification_failed", models.JSON{"action": c.Path(), "method": auth.LoginTOTP})
		return echo.NewHTTPError(http.StatusBadRequest, a.i18n.Ts("globals.messages.invalidFields", "name", "{users.totpCode}"))
	}

	if err := a.core.SetTwoFA(auth.GetUser(c).ID, models.TwofaTypeTOTP, secret, auth.GetSessionID(c)); err != nil {
		return err
	}
	a.audit(c, "credentials.totp_enabled", nil)

	return c.JSON(http.StatusOK, okResp{true})
}

// DisableTOTP disables TOTP after verifying the current user.
func (a *App) DisableTOTP(c *echo.Context) error {
	u := auth.GetUser(c)
	var req identityRequest
	if err := c.Bind(&req); err != nil {
		return err
	}

	// TOTP isn't enabled.
	if u.TwofaType != models.TwofaTypeTOTP {
		return echo.NewHTTPError(http.StatusBadRequest, a.i18n.T("users.totpNotEnabled"))
	}

	// Mandatory 2FA can't be turned off unless a passkey remains.
	if a.isTwofaMandatory(u) && !(a.passkeys != nil && u.HasPasskey) {
		return echo.NewHTTPError(http.StatusForbidden, a.i18n.T("users.twoFAMandatory"))
	}

	if err := a.verifyIdentity(c, req); err != nil {
		return err
	}

	if err := a.core.SetTwoFA(u.ID, models.TwofaTypeNone, "", auth.GetSessionID(c)); err != nil {
		return err
	}
	a.audit(c, "credentials.totp_disabled", nil)

	return c.JSON(http.StatusOK, okResp{true})
}

// finishTwofaChange invalidates all sessions of the user except the current one.
func (a *App) finishTwofaChange(c *echo.Context) error {
	if err := a.core.DeleteUserSessions(auth.GetUser(c).ID, auth.GetSessionID(c)); err != nil {
		return err
	}

	return c.JSON(http.StatusOK, okResp{true})
}

// userLogMeta lists the account fields safe to record on creation and update.
func userLogMeta(u auth.User) models.JSON {
	return models.JSON{
		"id": u.ID, "username": u.Username, "status": u.Status, "type": u.Type,
		"user_role_id": u.UserRole.ID, "list_role_id": u.ListRoleID,
		"password_login": u.Type == auth.UserTypeUser && u.PasswordLogin,
	}
}

// audit records an action by the authenticated user.
func (a *App) audit(c *echo.Context, event string, meta models.JSON) {
	a.auditUser(c, auth.GetUser(c), event, meta)
}

// auditUser also works before a session has been established.
func (a *App) auditUser(c *echo.Context, u auth.User, event string, meta models.JSON) {
	if meta == nil {
		meta = models.JSON{}
	}
	if c.Request().Context().Value(mcpRequestKey{}) != nil {
		meta["via"] = "mcp"
	}

	if err := a.core.InsertUserLog(u.ID, u.Username, event, c.RealIP(), c.Request().UserAgent(), meta); err != nil {
		a.log.Printf("error recording audit log (%s) for user_id=%d: %v", event, u.ID, err)
	}
}

// auditDeletedUsers records audit log entries for deleted users. Deleting an API user revokes its token.
func (a *App) auditDeletedUsers(c *echo.Context, users []auth.User) {
	for _, u := range users {
		event := "user.deleted"
		if u.Type == auth.UserTypeAPI {
			event = "api.token_revoked"
		}
		a.audit(c, event, models.JSON{"id": u.ID, "username": u.Username})
	}
}

// cacheUsers fetches (API) users and caches them in the auth module.
// It also returns a bool indicating whether there are any actual users in the DB at all,
// which if there aren't, the first time user setup needs to be run.
func cacheUsers(co *core.Core, a *auth.Auth) (bool, error) {
	users, err := co.GetUsers("", "", 0, 0, "", "")
	if err != nil {
		return false, err
	}

	hasUser := false
	apiUsers := make([]auth.User, 0, len(users))
	for _, u := range users {
		if u.Type == auth.UserTypeAPI && u.Status == auth.UserStatusEnabled {
			apiUsers = append(apiUsers, u)
		}

		if u.Type == auth.UserTypeUser {
			hasUser = true
		}
	}

	a.CacheAPIUsers(apiUsers)
	return hasUser, nil
}

// deleteRecoveryTokens invalidates pending password reset and e-mail change tokens.
func deleteRecoveryTokens(userID int, email string) {
	email = strings.ToLower(email)
	tmptokens.DeleteFunc(func(id string, t tmptokens.Token) bool {
		change, ok := t.Data.(emailChange)
		return id == email || (ok && change.UserID == userID)
	})
}
