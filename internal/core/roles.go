package core

import (
	"database/sql"
	"encoding/json"
	"net/http"

	"github.com/knadh/listmonk/internal/auth"
	"github.com/knadh/listmonk/models"
	"github.com/labstack/echo/v5"
	"github.com/lib/pq"
)

// GetRoles retrieves all roles.
func (c *Core) GetRoles(searchStr, orderBy, order string) ([]auth.Role, error) {
	if order == "" {
		order = models.OrderAsc
	}

	var (
		out            = []auth.Role{}
		queryStr, stmt = makeSearchQuery(searchStr, orderBy, order, c.q.GetUserRoles, roleQuerySortFields)
	)
	if err := c.db.Select(&out, stmt, 0, queryStr); err != nil {
		return nil, echo.NewHTTPError(http.StatusInternalServerError,
			c.i18n.Ts("globals.messages.errorFetching", "name", "role", "error", pqErrMsg(err)))
	}

	return out, nil
}

// GetRole retrieves a role.
func (c *Core) GetRole(id int) (auth.Role, error) {
	out := []auth.Role{}
	_, stmt := makeSearchQuery("", "", models.OrderAsc, c.q.GetUserRoles, roleQuerySortFields)
	if err := c.db.Select(&out, stmt, id, ""); err != nil {
		return auth.Role{}, echo.NewHTTPError(http.StatusInternalServerError,
			c.i18n.Ts("globals.messages.errorFetching", "name", "role", "error", pqErrMsg(err)))
	}

	// Role does not exist.
	if len(out) == 0 {
		return auth.Role{}, echo.NewHTTPError(http.StatusInternalServerError,
			c.i18n.Ts("globals.messages.errorFetching", "name", "role", "error", "role not found"))
	}

	return out[0], nil
}

// GetListRoles retrieves all list roles.
func (c *Core) GetListRoles(searchStr, orderBy, order string) ([]auth.ListRole, error) {
	if order == "" {
		order = models.OrderAsc
	}

	var (
		out            = []auth.ListRole{}
		queryStr, stmt = makeSearchQuery(searchStr, orderBy, order, c.q.GetListRoles, roleQuerySortFields)
	)
	if err := c.db.Select(&out, stmt, queryStr); err != nil {
		return nil, echo.NewHTTPError(http.StatusInternalServerError,
			c.i18n.Ts("globals.messages.errorFetching", "name", "role", "error", pqErrMsg(err)))
	}

	// Unmarshall the nested list permissions, if any.
	for n, r := range out {
		if r.ListsRaw == nil {
			continue
		}

		if err := json.Unmarshal(r.ListsRaw, &out[n].Lists); err != nil {
			c.log.Printf("error unmarshalling list permissions for role %d: %v", r.ID, err)
		}
	}

	return out, nil
}

// CreateRole creates a new role.
func (c *Core) CreateRole(r auth.Role) (auth.Role, error) {
	var out auth.Role

	if err := c.q.CreateRole.Get(&out, r.Name, auth.RoleTypeUser, pq.Array(r.Permissions)); err != nil {
		return out, echo.NewHTTPError(http.StatusInternalServerError,
			c.i18n.Ts("globals.messages.errorCreating", "name", "{globals.terms.role}", "error", pqErrMsg(err)))
	}

	return out, nil
}

// SaveListRole creates or updates the role and its list grants atomically.
func (c *Core) SaveListRole(id int, r auth.ListRole) (auth.ListRole, error) {
	var out auth.Role
	tx, err := c.db.Beginx()
	if err != nil {
		return auth.ListRole{}, err
	}
	defer tx.Rollback()

	if id == 0 {
		err = tx.Stmtx(c.q.CreateRole).Get(&out, r.Name, auth.RoleTypeList, pq.Array([]string{}))
	} else {
		err = tx.Stmtx(c.q.UpdateRole).Get(&out, id, r.Name, pq.Array([]string{}), auth.RoleTypeList)
	}
	if err == sql.ErrNoRows {
		return auth.ListRole{}, echo.NewHTTPError(http.StatusNotFound, c.i18n.Ts("globals.messages.notFound", "name", "{users.listRole}"))
	}
	if err != nil {
		return auth.ListRole{}, echo.NewHTTPError(http.StatusInternalServerError,
			c.i18n.Ts("globals.messages.errorUpdating", "name", "{users.listRole}", "error", pqErrMsg(err)))
	}

	var (
		listIDs   = make([]int, 0, len(r.Lists))
		listPerms = make([][]string, 0, len(r.Lists))
	)
	for _, p := range r.Lists {
		if len(p.Permissions) == 0 {
			continue
		}

		listIDs = append(listIDs, p.ID)

		// For the Postgres array unnesting query to work, all permissions arrays should
		// have equal number of entries. Add "" in case there's only one of either list:get or list:manage
		perms := make([]string, 2)
		copy(perms[:], p.Permissions[:])
		listPerms = append(listPerms, perms)
	}

	if _, err := tx.Stmtx(c.q.UpsertListPermissions).Exec(out.ID, pq.Array(listIDs), pq.Array(listPerms)); err != nil {
		return auth.ListRole{}, echo.NewHTTPError(http.StatusInternalServerError,
			c.i18n.Ts("globals.messages.errorUpdating", "name", "{users.listRole}", "error", pqErrMsg(err)))
	}
	return auth.ListRole{Base: out.Base, Name: out.Name}, tx.Commit()
}

// DeleteListPermission deletes a list permission entry from a role.
func (c *Core) DeleteListPermission(roleID, listID int) error {
	if _, err := c.q.DeleteListPermission.Exec(roleID, listID); err != nil {
		if pqErr, ok := err.(*pq.Error); ok && pqErr.Constraint == "users_role_id_fkey" {
			return echo.NewHTTPError(http.StatusBadRequest, c.i18n.T("users.cantDeleteRole"))
		}
		return echo.NewHTTPError(http.StatusInternalServerError,
			c.i18n.Ts("globals.messages.errorDeleting", "name", "{globals.terms.role}", "error", pqErrMsg(err)))
	}

	return nil
}

// UpdateUserRole updates a given role.
func (c *Core) UpdateUserRole(id int, r auth.Role) (auth.Role, error) {
	var out auth.Role

	err := c.q.UpdateRole.Get(&out, id, r.Name, pq.Array(r.Permissions), auth.RoleTypeUser)
	if err == sql.ErrNoRows {
		return out, echo.NewHTTPError(http.StatusNotFound, c.i18n.Ts("globals.messages.notFound", "name", "{users.userRole}"))
	}
	if err != nil {
		return out, echo.NewHTTPError(http.StatusInternalServerError,
			c.i18n.Ts("globals.messages.errorUpdating", "name", "{users.userRole}", "error", pqErrMsg(err)))
	}

	return out, nil
}

// DeleteRole deletes a given role.
func (c *Core) DeleteRole(id int) (auth.Role, error) {
	var role auth.Role
	if err := c.q.DeleteRole.Get(&role, id); err != nil {
		if err == sql.ErrNoRows {
			return role, ErrNotFound
		}
		if pqErr, ok := err.(*pq.Error); ok && pqErr.Constraint == "users_user_role_id_fkey" {
			return role, echo.NewHTTPError(http.StatusBadRequest, c.i18n.T("users.cantDeleteRole"))
		}
		return role, echo.NewHTTPError(http.StatusInternalServerError,
			c.i18n.Ts("globals.messages.errorDeleting", "name", "{globals.terms.role}", "error", pqErrMsg(err)))
	}

	return role, nil
}
