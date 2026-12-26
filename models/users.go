package models

import (
	"encoding/json"
	"time"

	null "gopkg.in/volatiletech/null.v6"
)

// UserLog is an audit log entry of an action performed by a user.
type UserLog struct {
	ID        int64           `db:"id" json:"id"`
	UserID    null.Int        `db:"user_id" json:"user_id"`
	Username  string          `db:"username" json:"username"`
	Event     string          `db:"event" json:"event"`
	IP        string          `db:"ip" json:"ip"`
	UserAgent string          `db:"user_agent" json:"user_agent"`
	Meta      json.RawMessage `db:"meta" json:"meta"`
	CreatedAt time.Time       `db:"created_at" json:"created_at"`

	// The user's current details. Null if the user no longer exists.
	UserName   null.String `db:"user_name" json:"user_name"`
	UserAvatar null.String `db:"user_avatar" json:"user_avatar"`
	UserStatus null.String `db:"user_status" json:"user_status"`

	// Pseudofield for getting the total number of entries in paginated queries.
	Total int `db:"total" json:"-"`
}
