package main

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFailClosedConfiguration(t *testing.T) {
	t.Setenv("BOARD_ENV", "production")
	for _, key := range []string{"BOARD_PUBLIC_URL", "STRIPE_SECRET_KEY", "STRIPE_WEBHOOK_SECRET", "ACCOUNTS_DATABASE_URL", "GAMES_DATABASE_URL", "PAYMENTS_DATABASE_URL"} {
		t.Setenv(key, "")
	}
	for _, raw := range []string{"", "http://127.0.0.1:8090", "https://example.test/board", "https://example.test?test"} {
		t.Setenv("BOARD_PUBLIC_URL", raw)
		if _, err := loadConfig(); err == nil {
			t.Errorf("accepted origin %q", raw)
		}
	}
	t.Setenv("BOARD_PUBLIC_URL", "https://example.test")
	cfg, err := loadConfig()
	if err != nil || !cfg.cookieSecure {
		t.Fatal("secure production origin rejected")
	}
	if _, err = openDatabases(t.Context(), true); err == nil {
		t.Fatal("missing production stores accepted")
	}
	if _, err = newApplication(cfg, nil, slog.Default()); err == nil {
		t.Fatal("production guest fallback allowed")
	}
	t.Setenv("ACCOUNTS_DATABASE_URL", "postgres://demo:REDACT_ME@localhost/accounts?sslmode=disable")
	if _, err = openDatabases(t.Context(), true); err == nil || !strings.Contains(err.Error(), "verify-full") || strings.Contains(err.Error(), "REDACT_ME") {
		t.Fatal("did not safely reject database TLS downgrade")
	}
}

func TestGuestSnapshotAndStaticAssets(t *testing.T) {
	app, err := newApplication(Config{}, nil, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	token, before, err := app.service.CreateGuest(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	_, err = app.service.TopUp(t.Context(), token, "demo", 100)
	if err != nil || before.Me.Balance != initialPlayCredits {
		t.Fatal("guest response mutated after return")
	}
	h := app.Routes()
	for path, marker := range map[string]string{"/": "id=\"welcome\"", "/app.js": "startBoard()", "/account.js": "showAccess", "/api/v1/mode": `"accounts":false`} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), marker) || rec.Header().Get("Content-Security-Policy") == "" {
			t.Errorf("bad asset %s (%d)", path, rec.Code)
		}
	}
}

func TestPersistentBoardAcrossReplicas(t *testing.T) {
	for _, key := range []string{"STRIPE_SECRET_KEY", "STRIPE_WEBHOOK_SECRET"} {
		t.Setenv(key, "")
	}
	dbs := databases{}
	for _, d := range domains {
		dbs[d] = testDB(t, d)
	}
	const origin = "https://private.example"
	replica := func() http.Handler {
		app, err := newApplication(Config{origin: origin, cookieSecure: true}, dbs, slog.New(slog.DiscardHandler))
		if err != nil {
			t.Fatal(err)
		}
		return app.Routes()
	}
	first, second := replica(), replica()
	var cookie *http.Cookie
	call := func(h http.Handler, method, path, body string, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		if cookie != nil {
			r.AddCookie(cookie)
		}
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", origin)
		r.Header.Set("Idempotency-Key", "retry1")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != want {
			t.Fatalf("%s %s: got %d want %d", method, path, rec.Code, want)
		}
		return rec
	}
	call(first, "GET", "/readyz", "", 200)
	call(first, "GET", "/api/v1/board-state", "", 401)
	call(first, "GET", "/api/state", "", 401)
	call(first, "POST", "/api/v1/sessions/guest", "{}", 405)
	registered := call(first, "POST", "/api/v1/accounts", accountRegistration, 201)
	cookie = registered.Result().Cookies()[0]
	if !cookie.Secure || !cookie.HttpOnly || !strings.HasPrefix(cookie.Name, "__Host-") {
		t.Fatal("insecure cookie")
	}
	call(second, "POST", "/api/v1/wallet/top-ups", `{"Amount":750}`, 201)
	call(first, "POST", "/api/add", `{"Amount":750}`, 201)
	call(second, "POST", "/api/add", `{"Amount":200}`, 409)
	call(first, "POST", "/api/v1/checkout", "{}", 503)
	call(first, "POST", "/api/v1/logout", "{}", 200)
	call(second, "GET", "/api/v1/board-state", "", 401)
	cookie = call(second, "POST", "/api/v1/login", accountLogin, 200).Result().Cookies()[0]
	result := call(replica(), "GET", "/api/v1/board-state", "", 200)
	var state BoardState
	if err := json.Unmarshal(result.Body.Bytes(), &state); err != nil || state.Me == nil || state.Me.Balance != 10750 || strings.Contains(result.Body.String(), "@") {
		t.Fatal("wallet restoration or board privacy failed")
	}
	dbs["payments"].Close()
	call(first, "GET", "/readyz", "", 503)
	call(first, "GET", "/healthz", "", 200)
}
