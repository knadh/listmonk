package auth

import (
	"strings"
	"time"

	"gopkg.in/volatiletech/null.v6"
)

// Login methods recorded on sessions.
const (
	LoginPassword = "password"
	LoginTOTP     = "totp"
	LoginPasskey  = "passkey"
	LoginOIDC     = "oidc"
)

// lastActiveInterval is the minimum interval between last_active updates on a session.
const lastActiveInterval = time.Minute

// Session is a user's login session. ID is a hash of the session ID and not
// the session ID itself, which is a secret.
type Session struct {
	ID         string    `db:"id" json:"id"`
	IP         string    `db:"ip" json:"ip"`
	UserAgent  string    `db:"user_agent" json:"user_agent"`
	OS         string    `db:"os" json:"os"`
	Browser    string    `db:"browser" json:"browser"`
	Method     string    `db:"method" json:"method"`
	CreatedAt  time.Time `db:"created_at" json:"created_at"`
	LastActive null.Time `db:"last_active" json:"last_active"`
	IsCurrent  bool      `db:"-" json:"is_current"`
}

var (
	// Order matters. eg: iPhone UAs contain "Mac OS X" and Android UAs contain "Linux".
	uaOS = [][2]string{
		{"Windows", "Windows"}, {"iPhone", "iOS"}, {"iPad", "iPadOS"}, {"Android", "Android"},
		{"CrOS", "ChromeOS"}, {"Mac OS X", "macOS"}, {"Linux", "Linux"},
	}

	// Order matters. eg: Edge and Opera UAs contain "Chrome" and Chrome UAs contain "Safari".
	uaBrowsers = [][2]string{
		{"Edg", "Edge"}, {"OPR/", "Opera"}, {"Firefox/", "Firefox"}, {"FxiOS/", "Firefox"},
		{"CriOS/", "Chrome"}, {"Chrome/", "Chrome"}, {"Safari/", "Safari"},
	}
)

// parseUA returns the OS and browser names from a user agent string.
func parseUA(ua string) (string, string) {
	return matchUA(ua, uaOS), matchUA(ua, uaBrowsers)
}

func matchUA(ua string, names [][2]string) string {
	for _, n := range names {
		if strings.Contains(ua, n[0]) {
			return n[1]
		}
	}
	return ""
}
