package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const accountRegistration = `{"email":" Rose@Example.org ","password":"a unique passphrase","adult":true,"terms":true}`
const accountLogin = `{"email":"rose@example.org","password":"a unique passphrase"}`

func accountHandler(a *accounts) http.Handler {
	mux := http.NewServeMux()
	a.routes(mux)
	return mux
}

func accountRequest(t *testing.T, handler http.Handler, path, body string, cookie *http.Cookie, status int) *httptest.ResponseRecorder {
	t.Helper()
	method := "POST"
	if path == "me" {
		method = "GET"
	}
	req := httptest.NewRequest(method, "/api/v1/"+path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if cookie != nil {
		req.AddCookie(cookie)
	}
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != status {
		t.Fatalf("%s: status=%d, want %d, response=%s", path, res.Code, status, res.Body)
	}
	if status >= 400 {
		var failure struct {
			Error struct {
				Code    string
				Message string
			}
		}
		if err := json.Unmarshal(res.Body.Bytes(), &failure); err != nil || failure.Error.Code == "" || failure.Error.Message == "" || len(res.Result().Cookies()) != 0 {
			t.Fatalf("malformed account error or session issued on failure: %s", res.Body)
		}
	}
	return res
}

func TestAccountValidation(t *testing.T) {
	handler := accountHandler(newAccounts(nil, true))
	for _, body := range []string{
		`{}`,
		strings.Replace(accountRegistration, `"adult":true`, `"adult":false`, 1),
		strings.Replace(accountRegistration, `"terms":true`, `"terms":false`, 1),
		strings.Replace(accountRegistration, `"terms":true`, `"terms":true,"role":"admin"`, 1),
		accountRegistration + `{}`,
		strings.Replace(accountRegistration, "Rose@Example.org", "bad", 1),
		strings.Replace(accountRegistration, "Rose@Example.org", "Rose <rose@example.org>", 1),
		strings.Replace(accountRegistration, "a unique passphrase", strings.Repeat("x", 14), 1),
		strings.Replace(accountRegistration, "a unique passphrase", strings.Repeat("x", 129), 1),
		strings.Replace(accountRegistration, "a unique passphrase", strings.Repeat(" ", 15), 1),
	} {
		accountRequest(t, handler, "accounts", body, nil, 400)
	}
	for _, n := range []int{15, 128} {
		c := accountCredentials{Email: "  Rose+123@example.ORG  ", Password: strings.Repeat("ê", n)}
		if !c.valid() || c.Email != "rose+123@example.org" {
			t.Fatalf("valid length %d rejected or email not normalized", n)
		}
	}
}

func TestAccountMalformedSessionAndCapacity(t *testing.T) {
	a := newAccounts(nil, true)
	handler := accountHandler(a)
	for _, c := range []*http.Cookie{nil, a.cookie("short"), a.cookie(strings.Repeat("!", 43))} {
		accountRequest(t, handler, "me", "", c, 401)
	}
	for len(a.hashSlots) < cap(a.hashSlots) {
		a.hashSlots <- struct{}{}
	}
	if accountRequest(t, handler, "login", accountLogin, nil, 429).Header().Get("Retry-After") == "" {
		t.Fatal("expected retry guidance on overload")
	}
}

func accountResponseCookie(t *testing.T, res *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	cookies := res.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("got %d cookies", len(cookies))
	}
	c := cookies[0]
	if c.Name != "__Host-account" || c.Path != "/" || c.Domain != "" || !c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteLaxMode || c.MaxAge != accountLifetimeSeconds {
		t.Fatal("session cookie missing security attributes or expiration")
	}
	return c
}

func TestAccountSessionLifecycle(t *testing.T) {
	db := testDB(t, "accounts")
	a := newAccounts(db, true)
	handler := accountHandler(a)
	created := accountRequest(t, handler, "accounts", accountRegistration, nil, 201)
	c := accountResponseCookie(t, created)
	var profile map[string]string
	if err := json.Unmarshal(created.Body.Bytes(), &profile); err != nil || len(profile) != 2 || len(profile["id"]) != 36 || profile["email"] != "rose@example.org" {
		t.Fatalf("unexpected account response: %s", created.Body)
	}
	req := httptest.NewRequest("GET", "/api/v1/me", nil)
	req.AddCookie(c)
	var storedID string
	err := db.QueryRow(`SELECT u.id FROM users u JOIN account_sessions s ON u.id=s.user_id
		WHERE s.token_digest=$1 AND u.terms_version='research-v1' AND u.adult_attested_at IS NOT NULL`, a.digest(req)).Scan(&storedID)
	if err != nil || storedID != profile["id"] {
		t.Fatalf("missing consent or session: %v", err)
	}
	if id, err := a.userID(req); err != nil || id != storedID {
		t.Fatal("failed to resolve account ID")
	}

	accountRequest(t, handler, "accounts", accountRegistration, nil, 409)
	bad := accountRequest(t, handler, "login", strings.Replace(accountLogin, "unique", "wrong", 1), nil, 401)
	unknown := accountRequest(t, handler, "login", strings.Replace(accountLogin, "rose", "new", 1), nil, 401)
	if bad.Body.String() != unknown.Body.String() {
		t.Fatal("different errors for incorrect and missing accounts")
	}

	otherReplica := accountHandler(newAccounts(db, true))
	if got := accountRequest(t, otherReplica, "me", "", c, 200).Body.String(); got != created.Body.String() {
		t.Fatal("session did not survive replica change")
	}
	login := accountRequest(t, otherReplica, "login", accountLogin, c, 200)
	rotated := accountResponseCookie(t, login)
	if rotated.Value == c.Value || login.Body.String() != created.Body.String() {
		t.Fatal("session did not rotate or account ID changed")
	}
	accountRequest(t, handler, "me", "", c, 401)
	accountRequest(t, handler, "me", "", rotated, 200)
	logout := accountRequest(t, handler, "logout", "{}", rotated, 200)
	if deleted := logout.Result().Cookies(); len(deleted) != 1 || deleted[0].MaxAge >= 0 {
		t.Fatal("cookie was not cleared")
	}
	accountRequest(t, otherReplica, "me", "", rotated, 401)
	accountRequest(t, otherReplica, "logout", "{}", rotated, 200)

	expiring := accountResponseCookie(t, accountRequest(t, handler, "login", accountLogin, nil, 200))
	if _, err := db.Exec(`UPDATE account_sessions SET issued_at=now()-interval '25 hours',expires_at=now()-interval '1 hour'`); err != nil {
		t.Fatal(err)
	}
	accountRequest(t, handler, "me", "", expiring, 401)
}

func TestAccountLimitAcrossReplicas(t *testing.T) {
	db := testDB(t, "accounts")
	a := newAccounts(db, false)
	for i := 0; i < 10; i++ {
		if err := a.admit(t.Context(), "email:rose@example.org", 10); err != nil {
			t.Fatal(err)
		}
	}
	handler := accountHandler(newAccounts(db, false))
	accountRequest(t, handler, "login", accountLogin, nil, 429)
	if _, err := db.Exec(`UPDATE auth_limits SET resets_at=now()-interval '1 second'`); err != nil {
		t.Fatal(err)
	}
	accountRequest(t, handler, "login", accountLogin, nil, 401)
}

func TestAccountConcurrentRegistration(t *testing.T) {
	db := testDB(t, "accounts")
	a := newAccounts(db, true)
	errs := make(chan error, 2)
	for range 2 {
		go func() {
			_, _, err := a.openSession(t.Context(), accountCredentials{Email: "rose@example.org", Password: "a unique passphrase"}, true, nil)
			errs <- err
		}()
	}
	var created, conflicts int
	for range 2 {
		err := <-errs
		if err == nil {
			created++
		} else if problem, ok := asAPIError(err); ok && problem.status == 409 {
			conflicts++
		} else {
			t.Errorf("registration failed: %v", err)
		}
	}
	var count int
	if err := db.QueryRow("SELECT count(*) FROM account_sessions").Scan(&count); err != nil || count != 1 || created != 1 || conflicts != 1 {
		t.Fatalf("got %d registrations, %d conflicts and %d sessions (%v)", created, conflicts, count, err)
	}
}

func TestAccountSessionFailureRollsBackEnrollment(t *testing.T) {
	db := testDB(t, "accounts")
	if _, err := db.Exec(`ALTER TABLE account_sessions ADD CONSTRAINT reject_new CHECK (false)`); err != nil {
		t.Fatal(err)
	}
	res := accountRequest(t, accountHandler(newAccounts(db, true)), "accounts", accountRegistration, nil, 503)
	if strings.Contains(res.Body.String(), "reject_new") || strings.Contains(res.Body.String(), "@") {
		t.Fatal("account error disclosed internal details")
	}
	var users int
	if err := db.QueryRow("SELECT count(*) FROM users").Scan(&users); err != nil || users != 0 {
		t.Fatalf("found %d users after failed signup (%v)", users, err)
	}
}
