package users

import (
	"time"

	"github.com/yash492/statusy/internal/domain/roles"
)

type Status string

const (
	StatusEnabled  Status = "enabled"
	StatusDisabled Status = "disabled"
)

type Type string

const (
	TypeUser Type = "user"
	// TypeAPI signs in with a token only: no email, password or sessions.
	TypeAPI Type = "api"
)

type User struct {
	Type         Type
	TOTPEnabled  bool
	PasskeyCount int
	UpdatedAt    time.Time
	ID           int
	Email        string
	Name         string
	Status       Status
	Role         roles.Role
	HasPassword  bool
	LoggedInAt   *time.Time
	CreatedAt    time.Time
}

// Session is a signed-in browser. ID is the SHA-256 of the session ID, never the ID itself.
type Session struct {
	ID         string
	IP         string
	OS         string
	Browser    string
	Method     string
	CreatedAt  time.Time
	LastActive *time.Time
}

// CurrentSession is the session a request was made with.
type CurrentSession struct {
	ID     string
	UserID int
	Method string
}

// How a session signed in.
const (
	MethodPassword = "password"
	MethodOIDC     = "oidc"
	MethodPasskey  = "passkey"
)

type TOTP struct {
	Secret    string
	Confirmed bool
}

type Passkey struct {
	ID         int
	UserID     int
	Name       string
	Credential Credential
	CreatedAt  time.Time
	LastUsedAt *time.Time
}

// Credential is a WebAuthn credential. Data is opaque to everything but the
// passkey adapter.
type Credential struct {
	ID   []byte
	Data []byte
}
