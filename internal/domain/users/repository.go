package users

import "context"

type Repository interface {
	Count(ctx context.Context) (int, error)
	// Setup creates the initial roles and the first user. It fails with a
	// conflict once any user exists, including for concurrent calls.
	Setup(ctx context.Context, user User, password string) (User, error)
	// Authenticate returns the user matching email and password, taking the
	// same time whether or not the email exists.
	Authenticate(ctx context.Context, email, password string) (User, bool, error)
	CheckPassword(ctx context.Context, id int, password string) (bool, error)
	RecordLogin(ctx context.Context, id int) error

	List(ctx context.Context) ([]User, error)
	Get(ctx context.Context, id int) (User, error)
	// Create stores a user; password is nil for none, tokenHash for people.
	Create(ctx context.Context, user User, password, tokenHash *string) (User, error)
	GetByEmail(ctx context.Context, email string) (User, error)
	GetByTokenHash(ctx context.Context, hash string) (User, error)
	// SetTokenHash replaces an API user's token.
	SetTokenHash(ctx context.Context, id int, hash string) error
	// ResetSignIn removes TOTP and passkeys and ends the user's sessions.
	ResetSignIn(ctx context.Context, id int) error
	// Update ends the user's sessions when a password is given or the user is disabled.
	Update(ctx context.Context, user User, password *string) (User, error)
	UpdateName(ctx context.Context, id int, name string) error
	// SetPassword ends every session of the user except keepSessionID.
	SetPassword(ctx context.Context, id int, password, keepSessionID string) error
	Delete(ctx context.Context, id int) error
}

type SessionRepository interface {
	// List returns the user's unexpired sessions.
	List(ctx context.Context, userID int) ([]Session, error)
	// Delete ends the user's session whose SHA-256 is hash.
	Delete(ctx context.Context, userID int, hash string) error
	DeleteAll(ctx context.Context, userID int) error
}

type TOTPRepository interface {
	// Get returns false if the user has no secret.
	Get(ctx context.Context, userID int) (TOTP, bool, error)
	// SavePending replaces an unconfirmed secret. It reports false if TOTP is on.
	SavePending(ctx context.Context, userID int, secret string) (bool, error)
	// UseStep accepts a code's time step once, confirming the secret. It reports
	// false if that step or a later one was already used.
	UseStep(ctx context.Context, userID int, step int64) (bool, error)
	Delete(ctx context.Context, userID int) error
}

type PasskeyRepository interface {
	List(ctx context.Context, userID int) ([]Passkey, error)
	Create(ctx context.Context, passkey Passkey) (Passkey, error)
	// Used stores what a sign-in changed in the credential.
	Used(ctx context.Context, credential Credential) error
	Delete(ctx context.Context, userID, id int) error
}
