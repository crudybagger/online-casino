package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"time"
)

const initialPlayCredits = 10000

type BoardState struct {
	Me     *Player  `json:"me"`
	Tables []*Table `json:"tables"`
	Now    int64    `json:"now"`
	Online int      `json:"online"`
}

type BoardService struct {
	repository BoardRepository
	events     EventPublisher
	metrics    Metrics
	clock      Clock
}

func NewBoardService(repository BoardRepository, events EventPublisher, metrics Metrics, clock Clock) *BoardService {
	return &BoardService{repository: repository, events: events, metrics: metrics, clock: clock}
}

func (s *BoardService) CreateGuest(ctx context.Context) (string, BoardState, error) {
	var token string
	var state BoardState
	var events []DomainEvent
	err := s.repository.WithBoard(ctx, func(board *Board) error {
		now := s.clock.NowUnixMilli()
		events = board.advance(now)
		var err error
		token, err = createGuest(board)
		if err != nil {
			return err
		}
		board.players[token].seen = now
		state = boardState(board, board.players[token], now)
		return nil
	})
	if err != nil {
		return "", BoardState{}, err
	}
	s.publish(ctx, events)
	return token, state, nil
}

func (s *BoardService) State(ctx context.Context, token string) (BoardState, error) {
	var state BoardState
	var events []DomainEvent
	err := s.repository.WithBoard(ctx, func(board *Board) error {
		now := s.clock.NowUnixMilli()
		events = board.advance(now)
		player := board.players[token]
		if player == nil {
			return apiError{status: 401, code: "UNAUTHENTICATED", message: "Guest session is missing or expired."}
		}
		player.seen = now
		state = boardState(board, player, now)
		return nil
	})
	if err != nil {
		return BoardState{}, err
	}
	s.publish(ctx, events)
	return state, nil
}

func (s *BoardService) PlaceBet(ctx context.Context, token, idempotencyKey string, request Request) (BoardState, error) {
	if idempotencyKey == "" {
		return BoardState{}, apiError{status: 400, code: "IDEMPOTENCY_KEY_REQUIRED", message: "Idempotency-Key is required for commands."}
	}
	var state BoardState
	var events []DomainEvent
	err := s.repository.WithBoard(ctx, func(board *Board) error {
		now := s.clock.NowUnixMilli()
		events = board.advance(now)
		player := board.players[token]
		if player == nil {
			return apiError{status: 401, code: "UNAUTHENTICATED", message: "Guest session is missing or expired."}
		}
		player.seen = now
		key := token + ":bet:" + idempotencyKey
		if previous, ok := board.idempotency[key]; ok {
			if previous.Request != request {
				return apiError{status: 409, code: "IDEMPOTENCY_CONFLICT", message: "Idempotency-Key was already used with a different request."}
			}
			state = boardState(board, player, now)
			return nil
		}
		if message := board.wager(player, request); message != "" {
			s.metrics.ObserveBet("rejected")
			return wagerError(message)
		}
		state = boardState(board, player, now)
		board.idempotency[key] = commandResult{Request: request}
		events = append(events, NewBetAcceptedEvent(player.Name, request, now))
		s.metrics.ObserveBet("accepted")
		return nil
	})
	if err != nil {
		return BoardState{}, err
	}
	s.publish(ctx, events)
	return state, nil
}

func (s *BoardService) TopUp(ctx context.Context, token, idempotencyKey string, amount int) (BoardState, error) {
	if idempotencyKey == "" {
		return BoardState{}, apiError{status: 400, code: "IDEMPOTENCY_KEY_REQUIRED", message: "Idempotency-Key is required for commands."}
	}
	var state BoardState
	var events []DomainEvent
	err := s.repository.WithBoard(ctx, func(board *Board) error {
		now := s.clock.NowUnixMilli()
		events = board.advance(now)
		player := board.players[token]
		if player == nil {
			return apiError{status: 401, code: "UNAUTHENTICATED", message: "Guest session is missing or expired."}
		}
		player.seen = now
		key := fmt.Sprintf("%s:top-up:%s", token, idempotencyKey)
		request := Request{Amount: amount}
		if previous, ok := board.idempotency[key]; ok {
			if previous.Request != request {
				return apiError{status: 409, code: "IDEMPOTENCY_CONFLICT", message: "Idempotency-Key was already used with a different request."}
			}
			state = boardState(board, player, now)
			return nil
		}
		if message := topUp(player, amount); message != "" {
			return apiError{status: 400, code: "INVALID_AMOUNT", message: message}
		}
		state = boardState(board, player, now)
		board.idempotency[key] = commandResult{Request: request}
		events = append(events, NewWalletCreditedEvent(player.Name, int64(amount), now))
		return nil
	})
	if err != nil {
		return BoardState{}, err
	}
	s.publish(ctx, events)
	return state, nil
}

func (s *BoardService) Settle(ctx context.Context) error {
	var events []DomainEvent
	err := s.repository.WithBoard(ctx, func(board *Board) error {
		events = board.advance(s.clock.NowUnixMilli())
		return nil
	})
	if err == nil && len(events) > 0 {
		s.metrics.ObserveSettlement(len(events))
		s.publish(ctx, events)
	}
	return err
}

func (s *BoardService) RunSettlementLoop(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			_ = s.Settle(ctx)
		}
	}
}

func (s *BoardService) Ready(ctx context.Context) error { return s.repository.Ready(ctx) }

func (s *BoardService) publish(ctx context.Context, events []DomainEvent) {
	if len(events) == 0 {
		return
	}
	if err := s.events.Publish(ctx, events); err != nil {
		s.metrics.ObserveEventPublish("error")
		return
	}
	s.metrics.ObserveEventPublish("success")
}

func createGuest(board *Board) (string, error) {
	var raw [24]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("generate guest session token: %w", err)
	}
	token := hex.EncodeToString(raw[:])
	player := &Player{Name: fmt.Sprintf("Guest-%d", len(board.players)+1), Balance: initialPlayCredits}
	board.players[token] = player
	board.names[player.Name] = player
	return token, nil
}

func boardState(board *Board, player *Player, now int64) BoardState {
	online := 0
	for _, guest := range board.players {
		if now-guest.seen < 10000 {
			online++
		}
	}
	// The HTTP encoder runs outside the repository lock. Return a snapshot
	// so another request or the settlement loop cannot race with encoding.
	me := *player
	me.History = slices.Clone(player.History)
	tables := make([]*Table, len(board.tables))
	for i, t := range board.tables {
		snapshot := *t
		snapshot.Bets = slices.Clone(t.Bets)
		snapshot.Recent = slices.Clone(t.Recent)
		tables[i] = &snapshot
	}
	return BoardState{Me: &me, Tables: tables, Now: now, Online: online}
}

func wagerError(message string) error {
	switch message {
	case "Round closed. Try the next round.":
		return apiError{status: 409, code: "ROUND_CLOSED", message: message}
	case "Already entered this round.":
		return apiError{status: 409, code: "DUPLICATE_BET", message: message}
	case "Insufficient credits. Add credits to your wallet.":
		return apiError{status: 409, code: "INSUFFICIENT_FUNDS", message: message}
	case "Unknown game.":
		return apiError{status: 404, code: "TABLE_NOT_FOUND", message: message}
	default:
		return apiError{status: 400, code: "INVALID_BET", message: message}
	}
}

type apiError struct {
	status  int
	code    string
	message string
}

func (e apiError) Error() string { return e.message }

func asAPIError(err error) (apiError, bool) {
	var target apiError
	if errors.As(err, &target) {
		return target, true
	}
	return apiError{}, false
}

func nowUnixMilli() int64 { return time.Now().UnixMilli() }
