package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/stripe/stripe-go/v87"
)

// The report is a single digital product. No checkout input or webhook can
// change any board balance or buy a wager.
const (
	reportAmount   = 500
	reportCurrency = "usd"
	reportProduct  = "research-csv-v1"
)

var checkoutKey = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,128}$`)

type payments struct {
	db             *sql.DB
	userID         func(*http.Request) (string, error)
	client         *stripe.Client
	secret, origin string
	live           bool
}

func newPayments(db *sql.DB, userID func(*http.Request) (string, error)) (*payments, error) {
	p := &payments{db: db, userID: userID}
	mode := envOrDefault("STRIPE_MODE", "test")
	switch mode {
	case "test":
	case "live":
		if os.Getenv("BOARD_ENV") != "production" {
			return nil, errors.New("live report checkout requires production mode")
		}
		p.live = true
	default:
		return nil, errors.New("STRIPE_MODE must be test or live")
	}
	key := os.Getenv("STRIPE_SECRET_KEY")
	p.secret = os.Getenv("STRIPE_WEBHOOK_SECRET")
	if key == "" && p.secret == "" {
		return p, nil
	}
	if db == nil || userID == nil || (!strings.HasPrefix(key, "sk_"+mode+"_") && !strings.HasPrefix(key, "rk_"+mode+"_")) ||
		!strings.HasPrefix(p.secret, "whsec_") || len(key) <= 8 || len(p.secret) <= 6 {
		return nil, errors.New("report checkout requires account and payment stores, a matching Stripe key and webhook secret")
	}
	u, err := url.Parse(os.Getenv("BOARD_PUBLIC_URL"))
	if err != nil || !validCheckoutOrigin(u) || (p.live && u.Scheme != "https") {
		return nil, errors.New("BOARD_PUBLIC_URL must be an HTTPS origin or HTTP loopback origin")
	}
	p.origin = u.Scheme + "://" + u.Host
	p.client = stripe.NewClient(key, stripe.WithBackends(stripe.NewBackendsWithConfig(&stripe.BackendConfig{
		HTTPClient:        &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		LeveledLogger:     &stripe.LeveledLogger{Level: stripe.LevelNull},
		MaxNetworkRetries: stripe.Int64(1),
	})))
	return p, nil
}

func validCheckoutOrigin(u *url.URL) bool {
	if u.Hostname() == "" || u.User != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return false
	}
	loopback := u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1"
	return u.Scheme == "https" || (u.Scheme == "http" && loopback)
}

func (p *payments) routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/purchase", p.purchase)
	mux.HandleFunc("POST /api/v1/checkout", p.checkout)
	mux.HandleFunc("POST /api/v1/stripe/webhook", p.webhook)
}

func (p *payments) entitled(ctx context.Context, userID string) (bool, error) {
	if p.db == nil || userID == "" {
		return false, nil
	}
	var paid bool
	err := p.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM report_orders WHERE user_id=$1 AND live=$2 AND state='paid')`, userID, p.live).Scan(&paid)
	return paid, err
}

func checkoutUnavailable(w http.ResponseWriter, r *http.Request) {
	writeAPIError(w, r, apiError{503, "CHECKOUT_UNAVAILABLE", "Checkout is unavailable. Try again later."})
}

func (p *payments) account(w http.ResponseWriter, r *http.Request) string {
	user, err := p.userID(r)
	if err != nil {
		checkoutUnavailable(w, r)
		return ""
	}
	if user == "" {
		writeAPIError(w, r, apiError{401, "UNAUTHENTICATED", "Sign in to access research reports."})
	}
	return user
}

func (p *payments) purchase(w http.ResponseWriter, r *http.Request) {
	var paid bool
	if p.userID != nil && p.db != nil {
		user := p.account(w, r)
		if user == "" {
			return
		}
		var err error
		paid, err = p.entitled(r.Context(), user)
		if err != nil {
			checkoutUnavailable(w, r)
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"enabled": p.client != nil, "live": p.live, "paid": paid, "amount": reportAmount, "currency": reportCurrency})
}

func (p *payments) checkout(w http.ResponseWriter, r *http.Request) {
	if p.client == nil {
		checkoutUnavailable(w, r)
		return
	}
	user := p.account(w, r)
	if user == "" {
		return
	}
	key := r.Header.Get("Idempotency-Key")
	if !checkoutKey.MatchString(key) {
		writeAPIError(w, r, apiError{400, "INVALID_IDEMPOTENCY_KEY", "Supply an Idempotency-Key of 1–128 letters, digits or ._:-."})
		return
	}
	var body *struct{}
	if err := decodeJSON(w, r, &body); err != nil || body == nil {
		writeAPIError(w, r, apiError{400, "INVALID_REQUEST", "Send an empty JSON object."})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 9*time.Second)
	defer cancel()
	target, err := p.checkoutURL(ctx, user, key)
	if err != nil {
		if problem, ok := asAPIError(err); ok {
			writeAPIError(w, r, problem)
		} else {
			checkoutUnavailable(w, r)
		}
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"url": target})
}

func (p *payments) checkoutURL(ctx context.Context, user, key string) (string, error) {
	// Reserve before making network calls. An ambiguous timeout can be retried
	// with exactly the same server-generated Stripe idempotency key.
	_, err := p.db.ExecContext(ctx, `INSERT INTO report_orders(user_id,request_key,amount_minor,currency,live)
		VALUES($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING`, user, key, reportAmount, reportCurrency, p.live)
	if err != nil {
		return "", err
	}
	var order, state, sessionID string
	err = p.db.QueryRowContext(ctx, `SELECT id,state,coalesce(stripe_session,'') FROM report_orders
		WHERE user_id=$1 AND live=$3 AND (request_key=$2 OR state IN ('pending','paid'))
		ORDER BY (request_key=$2) DESC LIMIT 1`, user, key, p.live).Scan(&order, &state, &sessionID)
	if err != nil {
		return "", err
	}
	if state != "pending" {
		return "", apiError{409, "CHECKOUT_CLOSED", "This checkout has closed. Refresh your purchase status."}
	}
	var session *stripe.CheckoutSession
	if sessionID == "" {
		session, err = p.client.V1CheckoutSessions.Create(ctx, p.sessionParams(order))
	} else {
		// Avoid persisting the bearer checkout URL. Stripe returns the current
		// session state even after its idempotency cache has expired.
		session, err = p.client.V1CheckoutSessions.Retrieve(ctx, sessionID, nil)
	}
	if err != nil {
		return "", err
	}
	target, err := url.Parse(session.URL)
	if err != nil || target.Scheme != "https" || target.Host != "checkout.stripe.com" || target.User != nil ||
		session.Livemode != p.live || session.ID == "" || session.Status != "open" || session.Mode != "payment" ||
		session.ClientReferenceID != order || session.AmountTotal != reportAmount || session.Currency != reportCurrency {
		return "", errors.New("unexpected checkout session")
	}
	// A browser can only see the redirect after this exact session has been
	// bound to the local order, so a paid event can always verify both IDs.
	var bound string
	err = p.db.QueryRowContext(ctx, `UPDATE report_orders SET stripe_session=$2,updated_at=now()
		WHERE id=$1 AND state='pending' AND (stripe_session IS NULL OR stripe_session=$2)
		RETURNING stripe_session`, order, session.ID).Scan(&bound)
	if err != nil {
		return "", err
	}
	return target.String(), nil
}

func (p *payments) sessionParams(order string) *stripe.CheckoutSessionCreateParams {
	metadata := map[string]string{"product": reportProduct, "report_order": order}
	params := &stripe.CheckoutSessionCreateParams{
		Mode:                      stripe.String("payment"),
		ClientReferenceID:         stripe.String(order),
		SuccessURL:                stripe.String(p.origin + "/?checkout=success"),
		CancelURL:                 stripe.String(p.origin + "/?checkout=cancel"),
		AllowedPaymentMethodTypes: stripe.StringSlice([]string{"card"}),
		AdaptivePricing:           &stripe.CheckoutSessionCreateAdaptivePricingParams{Enabled: stripe.Bool(false)},
		Metadata:                  metadata,
		PaymentIntentData:         &stripe.CheckoutSessionCreatePaymentIntentDataParams{Metadata: metadata},
		LineItems: []*stripe.CheckoutSessionCreateLineItemParams{{
			Quantity: stripe.Int64(1),
			PriceData: &stripe.CheckoutSessionCreateLineItemPriceDataParams{
				Currency:    stripe.String(reportCurrency),
				UnitAmount:  stripe.Int64(reportAmount),
				ProductData: &stripe.CheckoutSessionCreateLineItemPriceDataProductDataParams{Name: stripe.String("Fair experiment summary (CSV)")},
			},
		}},
	}
	params.SetIdempotencyKey("report-" + order)
	return params
}
