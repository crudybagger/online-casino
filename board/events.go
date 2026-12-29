package main

import (
	"crypto/rand"
	"encoding/hex"
)

const (
	EventBetAccepted  = "board.bet.accepted.v1"
	EventWalletTopped = "board.wallet.credited.v1"
	EventRoundSettled = "board.round.settled.v1"
)

type DomainEvent struct {
	ID             string         `json:"id"`
	Type           string         `json:"type"`
	OccurredAtUnix int64          `json:"occurred_at_unix_ms"`
	PartitionKey   string         `json:"partition_key"`
	Data           map[string]any `json:"data"`
}

func NewBetAcceptedEvent(player string, request Request, now int64) DomainEvent {
	return DomainEvent{ID: newEventID(), Type: EventBetAccepted, OccurredAtUnix: now, PartitionKey: request.Game, Data: map[string]any{
		"player": player, "game": request.Game, "round": request.Round, "pick": request.Pick, "amount": request.Amount,
	}}
}

func NewWalletCreditedEvent(player string, amount, now int64) DomainEvent {
	return DomainEvent{ID: newEventID(), Type: EventWalletTopped, OccurredAtUnix: now, PartitionKey: player, Data: map[string]any{
		"player": player, "amount": amount, "reason": "demo_top_up",
	}}
}

func NewRoundSettledEvent(round Round, outcome Outcome, now int64) DomainEvent {
	return DomainEvent{ID: newEventID(), Type: EventRoundSettled, OccurredAtUnix: now, PartitionKey: round.Game, Data: map[string]any{
		"game": round.Game, "round": round.Round, "result": outcome.Label, "players": round.Players, "total": round.Total,
	}}
}

func newEventID() string {
	var token [16]byte
	if _, err := rand.Read(token[:]); err != nil {
		return "event-unavailable"
	}
	return hex.EncodeToString(token[:])
}
