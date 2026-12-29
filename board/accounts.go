package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"errors"
	"net"
	"net/http"
	"net/mail"
	"regexp"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

const accountLifetimeSeconds = 86400

type accounts struct {
	db        *sql.DB
	secure    bool
	hashSlots chan struct{}
}

func newAccounts(db *sql.DB, secure bool) *accounts {
	// Bound simultaneous Argon2 memory use even if the request rate spikes.
	return &accounts{db: db, secure: secure, hashSlots: make(chan struct{}, 2)}
}

type accountProfile struct {
	ID    string `json:"id"`
	Email string `json:"email"`
}

type accountCredentials struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (a *accounts) routes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/accounts", a.register)
	mux.HandleFunc("POST /api/v1/login", a.login)
	mux.HandleFunc("POST /api/v1/logout", a.logout)
	mux.HandleFunc("GET /api/v1/me", a.me)
}

func (a *accounts) register(w http.ResponseWriter, r *http.Request) {
	var req struct {
		accountCredentials
		Adult bool `json:"adult"`
		Terms bool `json:"terms"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		accountError(w, r, err)
		return
	}
	if !req.Adult || !req.Terms {
		writeAPIError(w, r, apiError{400, "CONSENT_REQUIRED", "Confirm you are an adult and accept the research terms."})
		return
	}
	a.authenticate(w, r, req.accountCredentials, true)
}

func (a *accounts) login(w http.ResponseWriter, r *http.Request) {
	var req accountCredentials
	if err := decodeJSON(w, r, &req); err != nil {
		accountError(w, r, err)
		return
	}
	a.authenticate(w, r, req, false)
}

var accountDomain = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

func (c *accountCredentials) valid() bool {
	c.Email = strings.TrimSpace(c.Email)
	if len(c.Email) > 254 || len(c.Email) != utf8.RuneCountInString(c.Email) {
		return false
	}
	c.Email = strings.ToLower(c.Email)
	address, err := mail.ParseAddress(c.Email)
	local, domain, _ := strings.Cut(c.Email, "@")
	if err != nil || address.Address != c.Email || len(local) > 64 || !accountDomain.MatchString(domain) {
		return false
	}
	n := utf8.RuneCountInString(c.Password)
	return n >= 15 && n <= 128 && strings.TrimSpace(c.Password) != ""
}

func (a *accounts) authenticate(w http.ResponseWriter, r *http.Request, c accountCredentials, register bool) {
	if !c.valid() {
		writeAPIError(w, r, apiError{400, "INVALID_CREDENTIALS", "Enter a valid email address and a password of 15 to 128 characters."})
		return
	}
	select {
	case a.hashSlots <- struct{}{}:
		defer func() { <-a.hashSlots }()
	default:
		w.Header().Set("Retry-After", "2")
		writeAPIError(w, r, apiError{429, "BUSY", "Sign-in is busy. Please retry shortly."})
		return
	}
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	ctx := r.Context()
	if err := a.admit(ctx, "peer:"+ip, 300); err != nil {
		accountError(w, r, err)
		return
	}
	if err := a.admit(ctx, "email:"+c.Email, 10); err != nil {
		accountError(w, r, err)
		return
	}
	profile, token, err := a.openSession(ctx, c, register, a.digest(r))
	if err != nil {
		accountError(w, r, err)
		return
	}
	http.SetCookie(w, a.cookie(token))
	if register {
		writeJSON(w, http.StatusCreated, profile)
		return
	}
	writeJSON(w, http.StatusOK, profile)
}

// Atomic counters shared by all replicas. Never trust a client-supplied forwarding header.
func (a *accounts) admit(ctx context.Context, key string, limit int) error {
	bucket := sha256.Sum256([]byte(key))
	res, err := a.db.ExecContext(ctx, `
		INSERT INTO auth_limits AS l (bucket, attempts, resets_at)
		VALUES ($1,1,now()+interval '15 minutes')
		ON CONFLICT (bucket) DO UPDATE SET
			attempts = CASE WHEN l.resets_at <= now() THEN 1 ELSE l.attempts+1 END,
			resets_at = CASE WHEN l.resets_at <= now() THEN excluded.resets_at ELSE l.resets_at END
		WHERE l.resets_at <= now() OR l.attempts < $2`, bucket[:], limit)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n == 0 {
		return apiError{429, "RATE_LIMITED", "Too many attempts. Try again in 15 minutes."}
	}
	return err
}

func accountHash(password string, salt []byte) []byte {
	return argon2.IDKey([]byte(password), salt, 2, 19*1024, 1, 32)
}

func (a *accounts) openSession(ctx context.Context, c accountCredentials, register bool, previous []byte) (accountProfile, string, error) {
	profile := accountProfile{Email: c.Email}
	salt := make([]byte, 16)
	stored := make([]byte, 32)
	if register {
		if _, err := rand.Read(salt); err != nil {
			return accountProfile{}, "", err
		}
	} else {
		err := a.db.QueryRowContext(ctx, `SELECT id, password_salt, password_digest FROM users WHERE email=$1`, c.Email).
			Scan(&profile.ID, &salt, &stored)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return accountProfile{}, "", err
		}
	}
	// Always perform the same expensive check for a missing account.
	hash := accountHash(c.Password, salt)
	if !register && (subtle.ConstantTimeCompare(hash, stored) != 1 || profile.ID == "") {
		return accountProfile{}, "", apiError{401, "LOGIN_FAILED", "Incorrect email or password."}
	}

	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return accountProfile{}, "", err
	}
	defer tx.Rollback()
	if register {
		err = tx.QueryRowContext(ctx, `
			INSERT INTO users (email,password_salt,password_digest,adult_attested_at,terms_version,terms_accepted_at)
			VALUES ($1,$2,$3,now(),'research-v1',now())
			ON CONFLICT (email) DO NOTHING RETURNING id`, c.Email, salt, hash).Scan(&profile.ID)
		if errors.Is(err, sql.ErrNoRows) {
			return accountProfile{}, "", apiError{409, "REGISTRATION_FAILED", "Unable to register this address. Try signing in."}
		}
		if err != nil {
			return accountProfile{}, "", err
		}
	}

	// Rotate this browser's session and bound the cost of clearing expired rows.
	if previous != nil {
		if _, err = tx.ExecContext(ctx, `DELETE FROM account_sessions WHERE token_digest=$1`, previous); err != nil {
			return accountProfile{}, "", err
		}
	}
	_, err = tx.ExecContext(ctx, `DELETE FROM account_sessions WHERE token_digest IN
		(SELECT token_digest FROM account_sessions WHERE expires_at<=now() ORDER BY expires_at LIMIT 50 FOR UPDATE SKIP LOCKED)`)
	if err != nil {
		return accountProfile{}, "", err
	}
	_, err = tx.ExecContext(ctx, `DELETE FROM auth_limits WHERE bucket IN
		(SELECT bucket FROM auth_limits WHERE resets_at<=now() ORDER BY resets_at LIMIT 100 FOR UPDATE SKIP LOCKED)`)
	if err != nil {
		return accountProfile{}, "", err
	}

	token := make([]byte, 32)
	if _, err = rand.Read(token); err != nil {
		return accountProfile{}, "", err
	}
	digest := sha256.Sum256(token)
	_, err = tx.ExecContext(ctx, `INSERT INTO account_sessions(token_digest,user_id,expires_at)
		VALUES ($1,$2,now()+$3 * interval '1 second')`, digest[:], profile.ID, accountLifetimeSeconds)
	if err != nil {
		return accountProfile{}, "", err
	}
	if err = tx.Commit(); err != nil {
		return accountProfile{}, "", err
	}
	return profile, base64.RawURLEncoding.EncodeToString(token), nil
}

func (a *accounts) cookie(token string) *http.Cookie {
	name := "account"
	if a.secure {
		name = "__Host-account"
	}
	age := accountLifetimeSeconds
	if token == "" {
		age = -1
	}
	return &http.Cookie{Name: name, Value: token, Path: "/", MaxAge: age, HttpOnly: true, Secure: a.secure, SameSite: http.SameSiteLaxMode}
}

func (a *accounts) digest(r *http.Request) []byte {
	c, err := r.Cookie(a.cookie("").Name)
	if err != nil || len(c.Value) != base64.RawURLEncoding.EncodedLen(32) {
		return nil
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(c.Value)
	if err != nil || len(raw) != 32 {
		return nil
	}
	digest := sha256.Sum256(raw)
	return digest[:]
}

func (a *accounts) profile(r *http.Request) (accountProfile, error) {
	digest := a.digest(r)
	if digest == nil {
		return accountProfile{}, nil
	}
	var p accountProfile
	err := a.db.QueryRowContext(r.Context(), `SELECT u.id,u.email FROM users u
		JOIN account_sessions s ON s.user_id=u.id WHERE s.token_digest=$1 AND s.expires_at>now()`, digest).Scan(&p.ID, &p.Email)
	if errors.Is(err, sql.ErrNoRows) {
		return accountProfile{}, nil
	}
	return p, err
}

func (a *accounts) userID(r *http.Request) (string, error) {
	p, err := a.profile(r)
	return p.ID, err
}

func (a *accounts) me(w http.ResponseWriter, r *http.Request) {
	p, err := a.profile(r)
	if err != nil {
		accountError(w, r, err)
		return
	}
	if p.ID == "" {
		writeAPIError(w, r, apiError{401, "UNAUTHENTICATED", "Please sign in."})
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (a *accounts) logout(w http.ResponseWriter, r *http.Request) {
	if err := decodeJSON(w, r, &struct{}{}); err != nil {
		accountError(w, r, err)
		return
	}
	if digest := a.digest(r); digest != nil {
		if _, err := a.db.ExecContext(r.Context(), `DELETE FROM account_sessions WHERE token_digest=$1`, digest); err != nil {
			accountError(w, r, err)
			return
		}
	}
	http.SetCookie(w, a.cookie(""))
	writeJSON(w, http.StatusOK, map[string]string{"status": "signed_out"})
}

func accountError(w http.ResponseWriter, r *http.Request, err error) {
	if problem, ok := asAPIError(err); ok {
		writeAPIError(w, r, problem)
		return
	}
	// Driver errors may contain personally identifying information.
	writeAPIError(w, r, apiError{503, "AUTH_UNAVAILABLE", "Account service unavailable."})
}
