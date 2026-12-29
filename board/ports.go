package main

import "context"

// BoardRepository is the aggregate persistence boundary. The in-memory adapter
// is suitable for development only; a PostgreSQL implementation must make the
// callback transactional and persist the outbox in that same transaction.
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
