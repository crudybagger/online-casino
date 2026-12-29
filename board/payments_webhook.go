package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/stripe/stripe-go/v87"
	"github.com/stripe/stripe-go/v87/webhook"
)

var errInvalidReportEvent = errors.New("invalid report payment event")

func (p *payments) webhook(w http.ResponseWriter, r *http.Request) {
	if p.client == nil {
		checkoutUnavailable(w, r)
		return
	}
	payload, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 256<<10))
	if err != nil {
		http.Error(w, "Invalid body", http.StatusBadRequest)
		return
	}
	event, err := webhook.ConstructEvent(payload, r.Header.Get("Stripe-Signature"), p.secret)
	if err != nil || event.Livemode != p.live || event.Account != "" || event.Data == nil || event.ID == "" {
		http.Error(w, "Invalid Stripe event", http.StatusBadRequest)
		return
	}
	change, err := reportChange(event)
	if err == nil && change != nil {
		err = p.recordEvent(r.Context(), event, *change)
	}
	switch {
	case errors.Is(err, errInvalidReportEvent):
		http.Error(w, "Invalid report payment", http.StatusBadRequest)
	case err != nil:
		// Never acknowledge a delivery that could not be committed.
		checkoutUnavailable(w, r)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

type reportTransition struct {
	order, session, intent, state string
	amount                        int64
}

// Ignore other Stripe products. For this product accept only card payments
// confirmed by Stripe, never the customer-controlled browser redirect.
func reportChange(event stripe.Event) (*reportTransition, error) {
	switch event.Type {
	case "checkout.session.completed", "checkout.session.expired":
		var s stripe.CheckoutSession
		if err := json.Unmarshal(event.Data.Raw, &s); err != nil {
			return nil, errInvalidReportEvent
		}
		if s.Metadata["product"] != reportProduct {
			return nil, nil
		}
		if s.ID == "" || s.ClientReferenceID == "" || s.Metadata["report_order"] != s.ClientReferenceID ||
			s.Livemode != event.Livemode || s.Mode != "payment" || s.Currency != reportCurrency || s.AmountTotal != reportAmount {
			return nil, errInvalidReportEvent
		}
		if event.Type == "checkout.session.expired" && s.Status == "expired" && s.PaymentStatus == "unpaid" {
			return &reportTransition{order: s.ClientReferenceID, session: s.ID, state: "expired"}, nil
		}
		if event.Type != "checkout.session.completed" || s.Status != "complete" || s.PaymentStatus != "paid" || s.PaymentIntent == nil || s.PaymentIntent.ID == "" {
			return nil, errInvalidReportEvent
		}
		return &reportTransition{order: s.ClientReferenceID, session: s.ID, state: "paid", intent: s.PaymentIntent.ID, amount: s.AmountTotal}, nil
	case "charge.refunded":
		var c stripe.Charge
		if err := json.Unmarshal(event.Data.Raw, &c); err != nil {
			return nil, errInvalidReportEvent
		}
		if c.Metadata["product"] != reportProduct {
			return nil, nil
		}
		if c.Livemode != event.Livemode || c.Metadata["report_order"] == "" || c.PaymentIntent == nil || c.PaymentIntent.ID == "" ||
			c.Currency != reportCurrency || c.Amount != reportAmount || c.AmountRefunded <= 0 || c.AmountRefunded > c.Amount {
			return nil, errInvalidReportEvent
		}
		return &reportTransition{order: c.Metadata["report_order"], state: "refunded", intent: c.PaymentIntent.ID, amount: c.AmountRefunded}, nil
	default:
		return nil, nil
	}
}

func (p *payments) recordEvent(ctx context.Context, event stripe.Event, change reportTransition) error {
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var state, session, intent string
	err = tx.QueryRowContext(ctx, `SELECT state,coalesce(stripe_session,''),coalesce(stripe_intent,'')
		FROM report_orders WHERE id=$1 AND amount_minor=$2 AND currency=$3 AND live=$4 FOR UPDATE`,
		change.order, reportAmount, reportCurrency, p.live).Scan(&state, &session, &intent)
	if errors.Is(err, sql.ErrNoRows) {
		return errInvalidReportEvent
	}
	if err != nil {
		return err
	}
	if session == "" || (change.session != "" && change.session != session) || (intent != "" && intent != change.intent) ||
		(state == "expired" && change.state != "expired") {
		return errInvalidReportEvent
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO report_events(event_id,order_id,event_type,amount_minor)
		VALUES($1,$2,$3,$4) ON CONFLICT DO NOTHING`, event.ID, change.order, string(event.Type), change.amount)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	// The refund webhook may arrive before checkout completion. Keep both
	// ledger facts, but never let a late completion restore revoked access.
	if n == 1 && state != "refunded" {
		_, err = tx.ExecContext(ctx, `UPDATE report_orders SET state=$2,stripe_intent=nullif($3,''),updated_at=now() WHERE id=$1`,
			change.order, change.state, change.intent)
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}
