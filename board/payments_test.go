package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stripe/stripe-go/v87"
	"github.com/stripe/stripe-go/v87/webhook"
)

const (
	reportUser   = "17a2f5e1-4efb-46c7-b658-f96b14bd8652"
	reportSecret = "whsec_fake_for_testing"
)

func mockAccount(*http.Request) (string, error) { return reportUser, nil }

func TestPaymentConfiguration(t *testing.T) {
	t.Setenv("STRIPE_MODE", "test")
	t.Setenv("STRIPE_SECRET_KEY", "")
	t.Setenv("STRIPE_WEBHOOK_SECRET", "")
	p, err := newPayments(nil, nil)
	if err != nil || p.client != nil {
		t.Fatal("expected disabled checkout")
	}
	rec := httptest.NewRecorder()
	p.checkout(rec, httptest.NewRequest("POST", "/api/v1/checkout", nil))
	if rec.Code != 503 {
		t.Fatal("disabled checkout accepted")
	}
	t.Setenv("BOARD_PUBLIC_URL", "https://reports.example")
	t.Setenv("STRIPE_SECRET_KEY", "sk_test_local")
	if _, err := newPayments(&sql.DB{}, mockAccount); err == nil {
		t.Error("allowed missing webhook secret")
	}
	t.Setenv("STRIPE_WEBHOOK_SECRET", reportSecret)
	t.Setenv("STRIPE_SECRET_KEY", "sk_live_invalid")
	if _, err := newPayments(&sql.DB{}, mockAccount); err == nil {
		t.Error("allowed live key")
	}
	t.Setenv("STRIPE_SECRET_KEY", "sk_test_local")
	for _, origin := range []string{"http://example.com", "https://u@host", "https://example.com?a=b", "https://example.com/path", "javascript:invalid"} {
		t.Setenv("BOARD_PUBLIC_URL", origin)
		if _, err := newPayments(&sql.DB{}, mockAccount); err == nil {
			t.Errorf("allowed origin %q", origin)
		}
	}
	t.Setenv("BOARD_PUBLIC_URL", "http://127.0.0.1:8090")
	if _, err := newPayments(&sql.DB{}, mockAccount); err != nil {
		t.Fatal(err)
	}
}

func reportDelivery(handler http.Handler, id, kind string, object map[string]any, secret string, when time.Time) int {
	return signedReportDelivery(handler, id, kind, object, secret, when, false)
}

func signedReportDelivery(handler http.Handler, id, kind string, object map[string]any, secret string, when time.Time, live bool) int {
	payload, _ := json.Marshal(map[string]any{
		"id": id, "livemode": live, "object": "event", "type": kind, "api_version": stripe.APIVersion,
		"data": map[string]any{"object": object},
	})
	signature := webhook.GenerateTestSignedPayload(&webhook.UnsignedPayload{Payload: payload, Secret: secret, Timestamp: when})
	r := httptest.NewRequest("POST", "/api/v1/stripe/webhook", bytes.NewReader(payload))
	r.Header.Set("Stripe-Signature", signature.Header)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, r)
	return rec.Code
}

func TestPaymentWebhookRejectsInvalidSignatureAndReplay(t *testing.T) {
	p := &payments{client: &stripe.Client{}, secret: reportSecret}
	mux := http.NewServeMux()
	p.routes(mux)
	for _, tc := range []struct {
		secret string
		when   time.Time
		want   int
	}{
		{"wrong", time.Now(), 400},
		{reportSecret, time.Now().Add(-6 * time.Minute), 400},
		{reportSecret, time.Now(), 204},
	} {
		if got := reportDelivery(mux, "evt_1", "irrelevant", map[string]any{}, tc.secret, tc.when); got != tc.want {
			t.Errorf("webhook status %d, want %d", got, tc.want)
		}
	}
}

// Exercise the real SDK's encoder, idempotency header and response decoder
// against a loopback Stripe double. No production URL or credentials are used.
func reportFixture(t *testing.T) (*payments, http.Handler, *atomic.Int32) {
	t.Helper()
	p := &payments{db: testDB(t, "payments"), userID: mockAccount, origin: "https://reports.example", secret: reportSecret}
	created := new(atomic.Int32)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var order string
		switch r.Method {
		case "POST":
			created.Add(1)
			order = r.FormValue("client_reference_id")
			if r.URL.Path != "/v1/checkout/sessions" || order == "" || r.Header.Get("Idempotency-Key") != "report-"+order {
				t.Error("checkout must use a stable server-generated key")
			}
			for k, want := range map[string]string{
				"line_items[0][price_data][unit_amount]": "500", "line_items[0][price_data][currency]": "usd",
				"metadata[report_order]": order, "payment_intent_data[metadata][report_order]": order,
				"success_url": p.origin + "/?checkout=success", "allowed_payment_method_types[0]": "card",
			} {
				if r.FormValue(k) != want {
					t.Errorf("wrong Stripe parameter %s", k)
				}
			}
		case "GET":
			order = strings.TrimPrefix(r.URL.Path, "/v1/checkout/sessions/cs_test_")
		default:
			t.Errorf("unexpected method %s", r.Method)
		}
		writeJSON(w, 200, map[string]any{
			"id": "cs_test_" + order, "client_reference_id": order, "mode": "payment", "status": "open",
			"amount_total": 500, "currency": "usd", "url": "https://checkout.stripe.com/c/pay/" + order,
		})
	}))
	t.Cleanup(srv.Close)
	p.client = stripe.NewClient("sk_test_mock", stripe.WithBackends(stripe.NewBackendsWithConfig(&stripe.BackendConfig{
		URL: stripe.String(srv.URL), HTTPClient: srv.Client(), MaxNetworkRetries: stripe.Int64(0),
	})))
	mux := http.NewServeMux()
	p.routes(mux)
	return p, mux, created
}

func reportCheckout(t *testing.T, h http.Handler, key, body string, want int) string {
	t.Helper()
	req := httptest.NewRequest("POST", "/api/v1/checkout", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", key)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != want {
		t.Fatalf("checkout status %d expected %d: %s", rec.Code, want, rec.Body)
	}
	if want != 200 {
		return ""
	}
	var reply struct{ URL string }
	if err := json.Unmarshal(rec.Body.Bytes(), &reply); err != nil || !strings.HasPrefix(reply.URL, "https://checkout.stripe.com/c/pay/") {
		t.Fatal("invalid redirect")
	}
	return strings.TrimPrefix(reply.URL, "https://checkout.stripe.com/c/pay/")
}

func paidReport(order string) map[string]any {
	return map[string]any{
		"id": "cs_test_" + order, "object": "checkout.session", "mode": "payment", "status": "complete",
		"payment_status": "paid", "payment_intent": "pi_" + order, "amount_total": 500, "currency": "usd",
		"client_reference_id": order, "metadata": map[string]string{"product": reportProduct, "report_order": order},
	}
}

func reportRefund(order string) map[string]any {
	return map[string]any{
		"id": "ch_1", "object": "charge", "payment_intent": "pi_" + order, "amount": 500, "amount_refunded": 100,
		"currency": "usd", "metadata": map[string]string{"product": reportProduct, "report_order": order},
	}
}

func checkReportAccess(t *testing.T, p *payments, want bool) {
	t.Helper()
	if paid, err := p.entitled(t.Context(), reportUser); err != nil || paid != want {
		t.Fatalf("access=%v want=%v err=%v", paid, want, err)
	}
	if paid, err := p.entitled(t.Context(), "b927cb48-1a71-405a-b58a-13fdb8b6a1a0"); err != nil || paid {
		t.Fatalf("unrelated account access=%v err=%v", paid, err)
	}
	rec := httptest.NewRecorder()
	p.purchase(rec, httptest.NewRequest("GET", "/api/v1/purchase", nil))
	var reply struct {
		Paid, Enabled bool
		Amount        int
		Currency      string
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &reply); err != nil || rec.Code != 200 || !reply.Enabled || reply.Paid != want || reply.Currency != "usd" || reply.Amount != 500 {
		t.Fatalf("unexpected purchase status: %s", rec.Body)
	}
}

func TestPaymentPostgresCheckoutAndFulfillment(t *testing.T) {
	p, h, created := reportFixture(t)
	p.userID = func(*http.Request) (string, error) { return "", nil }
	reportCheckout(t, h, "abc", "{}", 401)
	p.userID = mockAccount
	reportCheckout(t, h, "", "{}", 400)
	reportCheckout(t, h, "abc", `{"amount":1}`, 400)
	reportCheckout(t, h, "abc", "null", 400)
	order := reportCheckout(t, h, "abc", "{}", 200)
	for _, key := range []string{"abc", "different"} {
		if got := reportCheckout(t, h, key, "{}", 200); got != order || created.Load() != 1 {
			t.Fatal("duplicate Stripe session created")
		}
	}
	for field, bad := range map[string]any{"currency": "gbp", "amount_total": 5, "id": "cs_test_wrong", "payment_status": "unpaid", "livemode": true, "payment_intent": nil} {
		object := paidReport(order)
		object[field] = bad
		if got := reportDelivery(h, "evt_bad", "checkout.session.completed", object, reportSecret, time.Now()); got != 400 {
			t.Errorf("accepted invalid %s: %d", field, got)
		}
	}
	checkReportAccess(t, p, false)
	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if got := reportDelivery(h, "evt_paid", "checkout.session.completed", paidReport(order), reportSecret, time.Now()); got != 204 {
				t.Errorf("payment status %d", got)
			}
		}()
	}
	wg.Wait()
	checkReportAccess(t, p, true)
	reportCheckout(t, h, "new", "{}", 409)
	if got := reportDelivery(h, "evt_refund", "charge.refunded", reportRefund(order), reportSecret, time.Now()); got != 204 {
		t.Fatalf("refund status %d", got)
	}
	if got := reportDelivery(h, "evt_paid_late", "checkout.session.completed", paidReport(order), reportSecret, time.Now()); got != 204 {
		t.Fatalf("duplicate completion status %d", got)
	}
	checkReportAccess(t, p, false)
	var count int
	if err := p.db.QueryRow("SELECT count(*) FROM report_events").Scan(&count); err != nil || count != 2 {
		t.Fatalf("ledger size %d want 2: %v", count, err)
	}
}

func TestPaymentPostgresExpirationAndOutOfOrderRefund(t *testing.T) {
	p, h, _ := reportFixture(t)
	order := reportCheckout(t, h, "first", "{}", 200)
	expired := paidReport(order)
	expired["status"], expired["payment_status"], expired["payment_intent"] = "expired", "unpaid", nil
	if got := reportDelivery(h, "evt_expired", "checkout.session.expired", expired, reportSecret, time.Now()); got != 204 {
		t.Fatalf("expired status %d", got)
	}
	reportCheckout(t, h, "first", "{}", 409)
	next := reportCheckout(t, h, "next", "{}", 200)
	if next == order {
		t.Fatal("reused expired checkout")
	}
	if got := reportDelivery(h, "evt_refund", "charge.refunded", reportRefund(next), reportSecret, time.Now()); got != 204 {
		t.Fatalf("refund status %d", got)
	}
	if got := reportDelivery(h, "evt_paid", "checkout.session.completed", paidReport(next), reportSecret, time.Now()); got != 204 {
		t.Fatalf("completion status %d", got)
	}
	checkReportAccess(t, p, false)
}

// Cover the same middleware, database session cookie and protected download
// used by the browser. Only the outbound Stripe service is substituted.
func TestPaymentPostgresAccountToProtectedCSV(t *testing.T) {
	t.Setenv("STRIPE_MODE", "test")
	p, _, created := reportFixture(t)
	t.Setenv("STRIPE_SECRET_KEY", "sk_test_mock")
	t.Setenv("STRIPE_WEBHOOK_SECRET", reportSecret)
	t.Setenv("BOARD_PUBLIC_URL", p.origin)
	dbs := databases{"accounts": testDB(t, "accounts"), "games": testDB(t, "games"), "payments": p.db}
	start := func() http.Handler {
		app, err := newApplication(Config{origin: p.origin, cookieSecure: true}, dbs, slog.New(slog.DiscardHandler))
		if err != nil {
			t.Fatal(err)
		}
		app.payments.client = p.client
		return app.Routes()
	}
	h := start()
	var cookie *http.Cookie
	request := func(method, path, body, origin string, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, p.origin+"/api/v1/"+path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", origin)
		r.Header.Set("Idempotency-Key", "browser-checkout")
		if cookie != nil {
			r.AddCookie(cookie)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != want {
			t.Fatalf("%s returned %d, want %d", path, rec.Code, want)
		}
		return rec
	}
	request("POST", "checkout", "{}", p.origin, 401)
	request("GET", "report.csv", "", "", 401)
	registration := request("POST", "accounts", accountRegistration, p.origin, 201)
	cookie = registration.Result().Cookies()[0]
	request("POST", "checkout", "{}", "https://unrelated.example", 403)
	request("POST", "checkout", "{}", "", 403)
	if created.Load() != 0 {
		t.Fatal("unauthorized checkout reached Stripe")
	}
	rec := request("POST", "checkout", "{}", p.origin, 200)
	var reply struct{ URL string }
	if err := json.Unmarshal(rec.Body.Bytes(), &reply); err != nil {
		t.Fatal(err)
	}
	order := strings.TrimPrefix(reply.URL, "https://checkout.stripe.com/c/pay/")
	request("GET", "report.csv?checkout=success", "", "", 403)
	if got := reportDelivery(h, "evt_paid", "checkout.session.completed", paidReport(order), reportSecret, time.Now()); got != 204 {
		t.Fatalf("completion status %d", got)
	}
	h = start() // The entitlement and the authenticated session survive restart.
	file := request("GET", "report.csv", "", "", 200)
	if !bytes.Equal(file.Body.Bytes(), fairReport) || file.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("expected uncached report attachment")
	}
	if got := reportDelivery(h, "evt_refund", "charge.refunded", reportRefund(order), reportSecret, time.Now()); got != 204 {
		t.Fatalf("refund status %d", got)
	}
	request("GET", "report.csv", "", "", 403)
}

func TestReportLiveOptIn(t *testing.T) {
	t.Setenv("BOARD_ENV", "development")
	t.Setenv("BOARD_PUBLIC_URL", "https://reports.example")
	t.Setenv("STRIPE_SECRET_KEY", "sk_live_synthetic_fixture")
	t.Setenv("STRIPE_WEBHOOK_SECRET", reportSecret)
	t.Setenv("STRIPE_MODE", "live")
	if _, err := newPayments(&sql.DB{}, mockAccount); err == nil {
		t.Fatal("live mode accepted outside production")
	}
	t.Setenv("BOARD_ENV", "production")
	p, err := newPayments(&sql.DB{}, mockAccount)
	if err != nil || !p.live {
		t.Fatal("explicit production configuration rejected")
	}
	// No network access. The handler must reject test deliveries before any SQL.
	h := http.NewServeMux()
	p.routes(h)
	if got := reportDelivery(h, "evt_test", "checkout.session.completed", paidReport("stub"), reportSecret, time.Now()); got != 400 {
		t.Fatalf("test delivery on live destination: %d", got)
	}
	t.Setenv("STRIPE_SECRET_KEY", "sk_test_synthetic_fixture")
	if _, err := newPayments(&sql.DB{}, mockAccount); err == nil {
		t.Fatal("accepted test key in live mode")
	}
}

func TestPaymentPostgresEnvironmentIsolation(t *testing.T) {
	p, h, _ := reportFixture(t)
	id := reportCheckout(t, h, "same", "{}", 200)
	if got := reportDelivery(h, "evt_test", "checkout.session.completed", paidReport(id), reportSecret, time.Now()); got != 204 {
		t.Fatal("test fulfillment failed")
	}
	live := *p
	live.live = true
	checkReportAccess(t, &live, false)
	if _, err := live.checkoutURL(t.Context(), reportUser, "same"); err == nil {
		t.Fatal("accepted test SDK response in live mode")
	}
	var count int
	if err := p.db.QueryRow("SELECT count(*) FROM report_orders WHERE user_id=$1 AND request_key='same'", reportUser).Scan(&count); err != nil || count != 2 {
		t.Fatal("expected independent test and live reservations", err)
	}
	checkReportAccess(t, p, true)

	liveMux := http.NewServeMux()
	live.routes(liveMux)
	// Sign a synthetic live-mode event with the test fixture, never a provider key.
	attempt := func(order string) int {
		object := paidReport(order)
		object["livemode"] = true
		return signedReportDelivery(liveMux, "evt_live", "checkout.session.completed", object, reportSecret, time.Now(), true)
	}
	if got := attempt(id); got != 400 {
		t.Fatalf("test order received live event: %d", got)
	}
	var liveID string
	if err := p.db.QueryRow("UPDATE report_orders SET stripe_session='cs_test_'||id WHERE live RETURNING id").Scan(&liveID); err != nil {
		t.Fatal(err)
	}
	if got := attempt(liveID); got != 204 {
		t.Fatalf("synthetic live event status: %d", got)
	}
	checkReportAccess(t, &live, true)
}
