package main

import (
	"context"
	"time"
)

type BoardAPI interface {
	CreateGuest(context.Context) (string, BoardState, error)
	State(context.Context, string) (BoardState, error)
	PlaceBet(context.Context, string, string, Request) (BoardState, error)
	TopUp(context.Context, string, string, int) (BoardState, error)
	Ready(context.Context) error
	RunSettlementLoop(context.Context, time.Duration)
}

// BoardRepository is the aggregate persistence boundary. The guest adapter
// uses it only in development. SQL commands implement BoardAPI directly.
type BoardRepository interface {
	WithBoard(context.Context, func(*Board) error) error
	Ready(context.Context) error
}

type EventPublisher interface {
	Publish(context.Context, []DomainEvent) error
}

type Metrics interface {
	ObserveRequest(route, method string, status int, durationSeconds float64)
	ObserveBet(result string)
	ObserveSettlement(events int)
	ObserveEventPublish(result string)
	SetOnlinePlayers(count int)
	RenderPrometheus() string
}

type Clock interface {
	NowUnixMilli() int64
}
