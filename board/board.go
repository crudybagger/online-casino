package main

import (
	"slices"
	"sync"
)

type Request struct {
	Game, Pick string
	Round      int64
	Amount     int
}

type Bet struct {
	Request
	Player string
	Paid   int
	Result string
}

type Round struct {
	Game, Result   string
	Round, Time    int64
	Players, Total int
}

type Table struct {
	Game
	Round, End int64
	Bets       []Bet
	Recent     []Round
	Players    int `json:",omitempty"`
}

type Player struct {
	Name    string
	Balance int
	History []Bet
	seen    int64
}

// Board is the in-memory aggregate used by the development adapter. Its public
// fields preserve the original browser response shape; production persistence
// belongs behind BoardRepository rather than in HTTP handlers.
type Board struct {
	sync.Mutex
	players     map[string]*Player
	names       map[string]*Player
	tables      []*Table
	idempotency map[string]commandResult
}

type commandResult struct {
	Request Request
}

func newBoard(now int64) *Board {
	b := &Board{
		players:     map[string]*Player{},
		names:       map[string]*Player{},
		idempotency: map[string]commandResult{},
	}
	for _, g := range games {
		b.tables = append(b.tables, &Table{Game: g, Round: now / 1000, End: now + int64(g.Seconds)*1000})
	}
	return b
}

func prepend[T any](list []T, item T, limit int) []T {
	list = append([]T{item}, list...)
	return list[:min(len(list), limit)]
}

// advance settles all due rounds. Callers must hold b's lock.
func (b *Board) advance(now int64) []DomainEvent {
	events := make([]DomainEvent, 0)
	for _, t := range b.tables {
		if now < t.End {
			continue
		}
		out := t.draw()
		r := Round{t.ID, out.Label, t.Round, t.End, len(t.Bets), 0}
		for _, bet := range t.Bets {
			p := b.names[bet.Player]
			bet.Paid = bet.Amount * out.rates[bet.Pick] / 100
			bet.Result = out.Label
			p.Balance += bet.Paid
			p.History = prepend(p.History, bet, 50)
			r.Total += bet.Amount
		}
		t.Recent = prepend(t.Recent, r, 12)
		t.Bets = nil
		t.Round++
		t.End = now + int64(t.Seconds)*1000
		events = append(events, NewRoundSettledEvent(r, out, now))
	}
	return events
}

// wager validates and debits a play-credit wager. Callers must hold b's lock.
func (b *Board) wager(p *Player, q Request) string {
	for _, t := range b.tables {
		if t.ID != q.Game {
			continue
		}
		if t.Round != q.Round {
			return "Round closed. Try the next round."
		}
		if !slices.Contains(t.Picks, q.Pick) || q.Amount < t.Min || q.Amount > t.Max {
			return "Check your selection and stake."
		}
		if q.Amount > p.Balance {
			return "Insufficient credits. Add credits to your wallet."
		}
		for _, bet := range t.Bets {
			if bet.Player == p.Name {
				return "Already entered this round."
			}
		}
		p.Balance -= q.Amount
		t.Bets = append(t.Bets, Bet{Request: q, Player: p.Name})
		return ""
	}
	return "Unknown game."
}

// Local toy payment adapter. Never accepts card data or handles real funds.
func topUp(p *Player, amount int) string {
	if amount < 1 || amount > 10000 {
		return "Add between 1 and 10,000 credits."
	}
	p.Balance += amount
	return ""
}
