package main

import (
	"context"
	"sync"
)

type InMemoryBoardRepository struct {
	board *Board
}

func NewInMemoryBoardRepository(board *Board) *InMemoryBoardRepository {
	return &InMemoryBoardRepository{board: board}
}

func (r *InMemoryBoardRepository) WithBoard(_ context.Context, operation func(*Board) error) error {
	r.board.Lock()
	defer r.board.Unlock()
	return operation(r.board)
}

func (r *InMemoryBoardRepository) Ready(context.Context) error { return nil }

// inMemoryEventPublisher is an outbox-shaped development adapter. It keeps
// event delivery decoupled from game operations so it can be replaced by a
// transactional-outbox dispatcher backed by Kafka without changing services.
type inMemoryEventPublisher struct {
	mu     sync.Mutex
	events []DomainEvent
}

func newInMemoryEventPublisher() *inMemoryEventPublisher { return &inMemoryEventPublisher{} }

func (p *inMemoryEventPublisher) Publish(_ context.Context, events []DomainEvent) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.events = append(p.events, events...)
	return nil
}

func (p *inMemoryEventPublisher) Events() []DomainEvent {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]DomainEvent(nil), p.events...)
}

type systemClock struct{}

func (systemClock) NowUnixMilli() int64 { return nowUnixMilli() }
