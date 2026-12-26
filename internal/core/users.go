package core

import (
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/knadh/listmonk/internal/auth"
	"github.com/knadh/listmonk/internal/utils"
	"github.com/knadh/listmonk/models"
	"github.com/labstack/echo/v5"
	"github.com/lib/pq"
	"gopkg.in/volatiletech/null.v6"
)

// GetUsers retrieves users.
func (c *Core) GetUsers(typ, status string, userRoleID, listRoleID int, orderBy, order string) ([]auth.User, error) {
	if order == "" {
		order = models.OrderAsc
	}

	var (
		out     = []auth.User{}
		_, stmt = makeSearchQuery("", orderBy, order, c.q.GetUsers, userQuerySortFields)
	)
	if err := c.db.Select(&out, stmt, typ, status, userRoleID, listRoleID, c.consts.SessionDuration.Seconds()); err != nil {
		return nil, echo.NewHTTPError(http.StatusInternalServerError,
			c.i18n.Ts("globals.messages.errorFetching", "name", "{globals.terms.users}", "error", pqErrMsg(err)))
	}

	return c.setupUserFields(out), nil
}

// GetUser retrieves a specific user based on any one given identifier.
func (c *Core) GetUser(id int, username, email string) (auth.User, error) {
	var out auth.User
	if err := c.q.GetUser.Get(&out, id, username, email); err != nil {
		if err == sql.ErrNoRows {
			return out, echo.NewHTTPError(http.StatusNotFound,
				c.i18n.Ts("globals.messages.notFound", "name", "{globals.terms.user}"))

		}

		return out, echo.NewHTTPError(http.StatusInternalServerError,
			c.i18n.Ts("globals.messages.errorFetching", "name", "{globals.terms.users}", "error", pqErrMsg(err)))
	}

	return c.setupUserFields([]auth.User{out})[0], nil
}

// CreateUser creates a new user.
func (c *Core) CreateUser(u auth.User) (auth.User, error) {
	var (
		apiToken   string
		dbPassword = u.Password
	)

	// If it's an API user, generate a random token for password
	// and set the e-mail to default.
	if u.Type == auth.UserTypeAPI {
		// Generate a random API token.
		tk, err := utils.GenerateRandomString(48)
		if err != nil {
			return auth.User{}, err
		}
		apiToken = tk

		u.Email = null.String{String: u.Username + "@api", Valid: true}
		u.PasswordLogin = false
		u.Password = null.String{String: tk, Valid: true}
		dbPassword = null.String{String: auth.HashAPIToken(tk), Valid: true}
	}

	var id int
	if err := c.q.CreateUser.Get(&id, u.Username, u.PasswordLogin, dbPassword, u.Email, u.Name, u.Type, u.UserRoleID, u.ListRoleID, u.Status); err != nil {
		return auth.User{}, echo.NewHTTPError(http.StatusInternalServerError,
			c.i18n.Ts("globals.messages.errorCreating", "name", "{globals.terms.user}", "error", pqErrMsg(err)))
	}

	// Hide the password field in the response except for when the user type is an API token,
	// where the frontend shows the token on the UI just once.
	if u.Type != auth.UserTypeAPI {
		u.Password = null.String{Valid: false}
	}

	out, err := c.GetUser(id, "", "")
	if u.Type == auth.UserTypeAPI {
		out.Password = null.String{String: apiToken, Valid: true}
	}

	return out, err
}

// UpdateUser updates a given user.
func (c *Core) UpdateUser(id int, u auth.User) (auth.User, error) {
	listRoleID := 0
	if u.ListRoleID == nil {
		listRoleID = -1
	} else {
		listRoleID = *u.ListRoleID
	}

	res, err := c.q.UpdateUser.Exec(id, u.Username, u.PasswordLogin, u.Password, u.Email, u.Name, u.Type, u.UserRoleID, listRoleID, u.Status)
	if err != nil {
		return auth.User{}, echo.NewHTTPError(http.StatusInternalServerError,
			c.i18n.Ts("globals.messages.errorUpdating", "name", "{globals.terms.user}", "error", pqErrMsg(err)))
	}

	if n, _ := res.RowsAffected(); n == 0 {
		return auth.User{}, echo.NewHTTPError(http.StatusBadRequest, c.i18n.T("users.needSuper"))
	}

	out, err := c.GetUser(id, "", "")

	return out, err
}

// UpdateUserProfile updates the name and password of a given user.
func (c *Core) UpdateUserProfile(id int, u auth.User) (auth.User, error) {
	res, err := c.q.UpdateUserProfile.Exec(id, u.Name, u.PasswordLogin, u.Password)
	if err != nil {
		return auth.User{}, echo.NewHTTPError(http.StatusInternalServerError,
			c.i18n.Ts("globals.messages.errorUpdating", "name", "{globals.terms.user}", "error", pqErrMsg(err)))
	}

	if n, _ := res.RowsAffected(); n == 0 {
		return auth.User{}, echo.NewHTTPError(http.StatusBadRequest,
			c.i18n.Ts("globals.messages.notFound", "name", "{globals.terms.user}"))
	}

	return c.GetUser(id, "", "")
}

// UpdateUserLogin updates a user's record post-login.
func (c *Core) UpdateUserLogin(id int, avatar string) error {
	if _, err := c.q.UpdateUserLogin.Exec(id, avatar); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError,
			c.i18n.Ts("globals.messages.errorUpdating", "name", "{globals.terms.user}", "error", pqErrMsg(err)))
	}

	return nil
}

// UpdateUserEmail changes a verified e-mail.
func (c *Core) UpdateUserEmail(id int, oldEmail, email string) error {
	res, err := c.q.UpdateUserEmail.Exec(id, oldEmail, email)
	if err != nil {
		return err
	}

	n, err := res.RowsAffected()
	if err != nil {
		return err
	}

	if n == 0 {
		return sql.ErrNoRows
	}

	return nil
}

// SetTwoFA updates TOTP and revokes all sessions except the given one.
func (c *Core) SetTwoFA(id int, twofaType, twofaKey, excludeID string) error {
	if _, err := c.q.SetUserTwoFA.Exec(id, twofaType, twofaKey, excludeID); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError,
			c.i18n.Ts("globals.messages.errorUpdating", "name", "{globals.terms.user}", "error", pqErrMsg(err)))
	}

	return nil
}

// GetUserSessions returns the active login sessions for a user.
func (c *Core) GetUserSessions(userID int, currentID string) ([]auth.Session, error) {
	out := []auth.Session{}
	if err := c.q.GetUserSessions.Select(&out, strconv.Itoa(userID), c.consts.SessionDuration.Seconds()); err != nil {
		return nil, echo.NewHTTPError(http.StatusInternalServerError,
			c.i18n.Ts("globals.messages.errorFetching", "name", "{users.sessions}", "error", pqErrMsg(err)))
	}

	var (
		sum = sha256.Sum256([]byte(currentID))
		cur = hex.EncodeToString(sum[:])
	)
	for n := range out {
		out[n].IsCurrent = out[n].ID == cur
	}

	return out, nil
}

// ClearSessions removes one session by hash or all sessions, except the current one.
func (c *Core) ClearSessions(userID int, hash, excludeID string) (int64, error) {
	res, err := c.q.DeleteUserSessions.Exec(strconv.Itoa(userID), excludeID, hash)
	if err != nil {
		return 0, echo.NewHTTPError(http.StatusInternalServerError,
			c.i18n.Ts("globals.messages.errorDeleting", "name", "{users.sessions}", "error", pqErrMsg(err)))
	}
	return res.RowsAffected()
}

// DeleteUserSessions invalidates sessions after credential changes.
func (c *Core) DeleteUserSessions(userID int, excludeID string) error {
	_, err := c.ClearSessions(userID, "", excludeID)
	return err
}

// DeleteUsers deletes the given users and returns them (id, username, type).
func (c *Core) DeleteUsers(ids []int) ([]auth.User, error) {
	var out []auth.User
	if err := c.q.DeleteUsers.Select(&out, pq.Array(ids)); err != nil {
		return nil, echo.NewHTTPError(http.StatusInternalServerError,
			c.i18n.Ts("globals.messages.errorDeleting", "name", "{globals.terms.user}", "error", pqErrMsg(err)))
	}
	if len(out) == 0 {
		return nil, echo.NewHTTPError(http.StatusBadRequest, c.i18n.T("users.needSuper"))
	}

	return out, nil
}

// InsertUserLog records an audit log entry.
func (c *Core) InsertUserLog(userID int, username, event, ip, userAgent string, meta models.JSON) error {
	_, err := c.q.InsertUserLog.Exec(userID, username, event, ip, userAgent, meta)
	return err
}

// DeleteUserLog deletes audit log entries, or only those of a user if userID > 0.
func (c *Core) DeleteUserLog(userID int, before *time.Time, actor auth.User, ip, ua string) (int, error) {
	var n int
	if err := c.q.DeleteUserLog.Get(&n, userID, before, actor.ID, actor.Username, ip, ua); err != nil {
		return 0, echo.NewHTTPError(http.StatusInternalServerError,
			c.i18n.Ts("globals.messages.errorDeleting", "name", "{users.auditLog}", "error", pqErrMsg(err)))
	}

	return n, nil
}

// QueryUserLog returns paginated audit log entries, optionally filtered by user and event.
func (c *Core) QueryUserLog(userID int, event string, offset, limit int) ([]models.UserLog, int, error) {
	out := []models.UserLog{}
	if err := c.q.QueryUserLog.Select(&out, userID, event, offset, limit); err != nil {
		return nil, 0, echo.NewHTTPError(http.StatusInternalServerError,
			c.i18n.Ts("globals.messages.errorFetching", "name", "{users.auditLog}", "error", pqErrMsg(err)))
	}

	total := 0
	if len(out) > 0 {
		total = out[0].Total
	}

	return out, total, nil
}

// LoginUser attempts to log the given user_id in by matching the password.
func (c *Core) LoginUser(username, password string) (auth.User, error) {
	var out auth.User
	if err := c.q.LoginUser.Get(&out, username, password); err != nil {
		if err == sql.ErrNoRows {
			return out, echo.NewHTTPError(http.StatusForbidden, c.i18n.T("users.invalidLogin"))
		}

		return out, echo.NewHTTPError(http.StatusInternalServerError,
			c.i18n.Ts("globals.messages.errorFetching", "name", "{globals.terms.users}", "error", pqErrMsg(err)))
	}

	return c.setupUserFields([]auth.User{out})[0], nil
}

// setupUserFields prepares and sets up various user fields.
func (c *Core) setupUserFields(users []auth.User) []auth.User {
	for n, u := range users {
		u := u

		if u.Password.String != "" {
			u.HasPassword = true
			u.PasswordLogin = true
		}

		if u.Type == auth.UserTypeAPI {
			u.Email = null.String{}
		}

		u.UserRole.ID = u.UserRoleID
		u.UserRole.Name = u.UserRoleName
		u.UserRole.Permissions = u.UserRolePerms
		u.UserRoleID = 0

		// Prepare lookup maps.
		u.ListPermissionsMap = make(map[int]map[string]struct{})
		u.PermissionsMap = make(map[string]struct{})
		for _, p := range u.UserRolePerms {
			u.PermissionsMap[p] = struct{}{}
		}

		if u.ListRoleID != nil {
			// Unmarshall the raw list perms map.
			var listPerms []auth.ListPermission
			if u.ListsPermsRaw != nil {
				if err := json.Unmarshal(*u.ListsPermsRaw, &listPerms); err != nil {
					c.log.Printf("error unmarshalling list permissions for role %d: %v", u.ID, err)
				}
			}

			u.ListRole = &auth.ListRolePermissions{ID: *u.ListRoleID, Name: u.ListRoleName.String, Lists: listPerms}

			// Iterate each list in the list permissions and setup get/manage list IDs.
			for _, p := range listPerms {
				u.ListPermissionsMap[p.ID] = make(map[string]struct{})

				for _, perm := range p.Permissions {
					u.ListPermissionsMap[p.ID][perm] = struct{}{}

					// List IDs with get / manage permissions.
					if perm == auth.PermListGet {
						u.GetListIDs = append(u.GetListIDs, p.ID)
					}
					if perm == auth.PermListManage {
						u.ManageListIDs = append(u.ManageListIDs, p.ID)
					}
				}
			}
		}

		users[n] = u
	}

	return users
}

// GetPasskeys returns the user's passkeys.
func (c *Core) GetPasskeys(userID int) ([]auth.Passkey, error) {
	var out []auth.Passkey
	if err := c.q.GetPasskeys.Select(&out, userID); err != nil {
		return nil, echo.NewHTTPError(http.StatusInternalServerError,
			c.i18n.Ts("globals.messages.errorFetching", "name", "{users.passkeys}", "error", pqErrMsg(err)))
	}

	return out, nil
}

// CreatePasskey adds a verified credential to a user's profile.
func (c *Core) CreatePasskey(userID int, name string, key *webauthn.Credential) error {
	b, err := json.Marshal(key)
	if err != nil {
		return err
	}

	res, err := c.q.CreatePasskey.Exec(userID, name, b)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError,
			c.i18n.Ts("globals.messages.errorCreating", "name", "{users.passkeys}", "error", pqErrMsg(err)))
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return echo.NewHTTPError(http.StatusConflict, c.i18n.T("users.passkeyExists"))
	}

	return nil
}

// DeletePasskey removes a passkey from the given user.
func (c *Core) DeletePasskey(userID, pkId int, keepOne bool) error {
	res, err := c.q.DeletePasskey.Exec(userID, pkId, keepOne)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError,
			c.i18n.Ts("globals.messages.errorDeleting", "name", "{users.passkeys}", "error", pqErrMsg(err)))
	}
	if n, _ := res.RowsAffected(); n == 0 {
		if keepOne {
			return echo.NewHTTPError(http.StatusForbidden, c.i18n.T("users.twoFAMandatory"))
		}
		return echo.NewHTTPError(http.StatusNotFound, c.i18n.T("users.invalidRequest"))
	}
	return nil
}

// LoginPasskey verifies a discoverable credential and returns its active owner.
func (c *Core) LoginPasskey(w *webauthn.WebAuthn, sess webauthn.SessionData, assertion *protocol.ParsedCredentialAssertionData) (auth.User, error) {
	var out auth.User

	id, b, err := c.validatePasskey(w, sess, assertion)
	if err != nil {
		return out, err
	}

	if err := c.q.LoginPasskey.Get(&out, id, b); err != nil {
		if err != sql.ErrNoRows {
			c.log.Printf("error logging in with passkey: %v", err)
		}

		return out, echo.NewHTTPError(http.StatusForbidden, c.i18n.T("users.passkeyError"))
	}

	return out, nil
}

// VerifyPasskey reconfirms the current user's identity with one of their existing keys.
func (c *Core) VerifyPasskey(w *webauthn.WebAuthn, sess webauthn.SessionData, assertion *protocol.ParsedCredentialAssertionData, userID int) error {
	id, b, err := c.validatePasskey(w, sess, assertion)
	if err != nil {
		return err
	}

	// The update matches only if the key belongs to the user.
	invalid := echo.NewHTTPError(http.StatusForbidden, c.i18n.T("users.passkeyError"))
	res, err := c.q.UpdatePasskey.Exec(id, userID, b)
	if err != nil {
		c.log.Printf("error updating passkey: %v", err)
		return invalid
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return invalid
	}

	return nil
}

// validatePasskey verifies a passkey assertion and returns the
// key's ID and the credential with its updated sign count.
func (c *Core) validatePasskey(w *webauthn.WebAuthn, sess webauthn.SessionData, assertion *protocol.ParsedCredentialAssertionData) (int, []byte, error) {
	var id int

	// Look up only the asserted credential. WebAuthn checks the supplied user
	// handle against the owner returned by the database.
	lookup := func(rawID, _ []byte) (webauthn.User, error) {
		var (
			u    auth.PasskeyUser
			cred []byte
		)

		if err := c.q.GetPasskey.QueryRow(base64.StdEncoding.EncodeToString(rawID)).Scan(&id, &u.ID, &cred); err != nil {
			return nil, err
		}

		u.Credentials = make([]webauthn.Credential, 1)
		return u, json.Unmarshal(cred, &u.Credentials[0])
	}

	_, key, err := w.ValidatePasskeyLogin(lookup, sess, assertion)
	if err != nil || key.Authenticator.CloneWarning {
		return 0, nil, echo.NewHTTPError(http.StatusForbidden, c.i18n.T("users.passkeyError"))
	}

	b, err := json.Marshal(key)
	if err != nil {
		return 0, nil, err
	}

	return id, b, nil
}
