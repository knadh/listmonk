package auth

import (
	"strconv"
	"time"

	"github.com/go-webauthn/webauthn/webauthn"
)

// Passkey is a named WebAuthn credential added to a user's profile.
type Passkey struct {
	ID           int       `db:"id"`
	Name         string    `db:"name"`
	CreatedAt    time.Time `db:"created_at"`
	CredentialID []byte    `db:"credential_id"`
}

// PasskeyUser implements webauthn.User.
type PasskeyUser struct {
	User
	Credentials []webauthn.Credential
}

func (u PasskeyUser) WebAuthnID() []byte {
	return []byte(strconv.Itoa(u.ID))
}

func (u PasskeyUser) WebAuthnName() string {
	return u.Username
}

func (u PasskeyUser) WebAuthnDisplayName() string {
	return u.Name
}

func (u PasskeyUser) WebAuthnCredentials() []webauthn.Credential {
	return u.Credentials
}
