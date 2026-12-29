package main

import (
	"fmt"
	"sort"
	"strings"
	"sync"
)

type prometheusMetrics struct {
	mu               sync.Mutex
	requests         map[string]uint64
	requestDurations map[string]float64
	bets             map[string]uint64
	settledRounds    uint64
	publishedEvents  map[string]uint64
	onlinePlayers    int
}

func newPrometheusMetrics() *prometheusMetrics {
	return &prometheusMetrics{
		requests:         map[string]uint64{},
		requestDurations: map[string]float64{},
		bets:             map[string]uint64{},
		publishedEvents:  map[string]uint64{},
	}
}

func (m *prometheusMetrics) ObserveRequest(route, method string, status int, durationSeconds float64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := fmt.Sprintf("route=%q,method=%q,status=%q", route, method, fmt.Sprint(status))
	m.requests[key]++
	m.requestDurations[key] += durationSeconds
}

func (m *prometheusMetrics) ObserveBet(result string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.bets[result]++
}

func (m *prometheusMetrics) ObserveSettlement(events int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.settledRounds += uint64(events)
}

func (m *prometheusMetrics) ObserveEventPublish(result string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.publishedEvents[result]++
}

func (m *prometheusMetrics) SetOnlinePlayers(count int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.onlinePlayers = count
}

func (m *prometheusMetrics) RenderPrometheus() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	var lines []string
	lines = append(lines,
		"# HELP board_http_requests_total HTTP requests handled by route, method, and status.",
		"# TYPE board_http_requests_total counter",
	)
	for _, key := range sortedKeys(m.requests) {
		lines = append(lines, fmt.Sprintf("board_http_requests_total{%s} %d", key, m.requests[key]))
	}
	lines = append(lines,
		"# HELP board_http_request_duration_seconds_total Total HTTP request duration by route, method, and status.",
		"# TYPE board_http_request_duration_seconds_total counter",
	)
	for _, key := range sortedKeys(m.requestDurations) {
		lines = append(lines, fmt.Sprintf("board_http_request_duration_seconds_total{%s} %.9f", key, m.requestDurations[key]))
	}
	lines = append(lines, "# HELP board_bets_total Bet commands by outcome.", "# TYPE board_bets_total counter")
	for _, key := range sortedKeys(m.bets) {
		lines = append(lines, fmt.Sprintf("board_bets_total{result=%q} %d", key, m.bets[key]))
	}
	lines = append(lines,
		"# HELP board_rounds_settled_total Settled table rounds.",
		"# TYPE board_rounds_settled_total counter",
		fmt.Sprintf("board_rounds_settled_total %d", m.settledRounds),
		"# HELP board_event_publish_total Domain event publish attempts by outcome.",
		"# TYPE board_event_publish_total counter",
	)
	for _, key := range sortedKeys(m.publishedEvents) {
		lines = append(lines, fmt.Sprintf("board_event_publish_total{result=%q} %d", key, m.publishedEvents[key]))
	}
	lines = append(lines,
		"# HELP board_online_players Recently active guest players.",
		"# TYPE board_online_players gauge",
		fmt.Sprintf("board_online_players %d", m.onlinePlayers),
	)
	return strings.Join(lines, "\n") + "\n"
}

func sortedKeys[V any](values map[string]V) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
