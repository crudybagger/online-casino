package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type fixedClock struct{ now int64 }

func (c fixedClock) NowUnixMilli() int64 { return c.now }

func newTestHTTPServer(now int64) (*HTTPServer, *inMemoryEventPublisher) {
	metrics := newPrometheusMetrics()
	publisher := newInMemoryEventPublisher()
	service := NewBoardService(NewInMemoryBoardRepository(newBoard(now)), publisher, metrics, fixedClock{now: now})
	return NewHTTPServer(service, metrics, slog.New(slog.NewTextHandler(io.Discard, nil)), Config{}), publisher
}

func TestVersionedBoardStateCreatesGuestSession(t *testing.T) {
	server, _ := newTestHTTPServer(1000)
	recorder := httptest.NewRecorder()
	server.Routes().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/board-state", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	if recorder.Header().Get("X-Request-ID") == "" {
		t.Fatal("request ID header missing")
	}
	if !strings.Contains(recorder.Header().Get("Set-Cookie"), "HttpOnly") {
		t.Fatal("guest session cookie was not set as HttpOnly")
	}
	var state BoardState
	if err := json.Unmarshal(recorder.Body.Bytes(), &state); err != nil {
		t.Fatal(err)
	}
	if state.Me == nil || state.Me.Balance != initialPlayCredits || state.Online != 1 {
		t.Fatalf("unexpected state: %#v", state)
	}
}

func TestBetRequiresIdempotencyKey(t *testing.T) {
	server, _ := newTestHTTPServer(1000)
	cookie := createTestSession(t, server)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/bets", bytes.NewBufferString(`{"Game":"slots","Pick":"Spin","Round":1,"Amount":10}`))
	request.Header.Set("Content-Type", "application/json")
	request.AddCookie(cookie)
	server.Routes().ServeHTTP(recorder, request)
	assertAPIError(t, recorder, http.StatusBadRequest, "IDEMPOTENCY_KEY_REQUIRED")
}

func TestBetIsIdempotentAndPublishesOneEvent(t *testing.T) {
	server, publisher := newTestHTTPServer(1000)
	cookie := createTestSession(t, server)
	body := `{"Game":"slots","Pick":"Spin","Round":1,"Amount":10}`
	for range 2 {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodPost, "/api/v1/bets", bytes.NewBufferString(body))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Idempotency-Key", "same-command")
		request.AddCookie(cookie)
		server.Routes().ServeHTTP(recorder, request)
		if recorder.Code != http.StatusCreated {
			t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
		}
	}
	events := publisher.Events()
	if len(events) != 1 || events[0].Type != EventBetAccepted {
		t.Fatalf("events = %#v", events)
	}
}

func TestCommandRejectsCrossOriginAndUnknownFields(t *testing.T) {
	server, _ := newTestHTTPServer(1000)
	cookie := createTestSession(t, server)

	crossOrigin := httptest.NewRequest(http.MethodPost, "/api/v1/wallet/top-ups", bytes.NewBufferString(`{"Amount":10}`))
	crossOrigin.Header.Set("Content-Type", "application/json")
	crossOrigin.Header.Set("Idempotency-Key", "cross-origin")
	crossOrigin.Header.Set("Origin", "https://attacker.invalid")
	crossOrigin.Host = "board.test"
	crossOrigin.AddCookie(cookie)
	crossRecorder := httptest.NewRecorder()
	server.Routes().ServeHTTP(crossRecorder, crossOrigin)
	assertAPIError(t, crossRecorder, http.StatusForbidden, "ORIGIN_NOT_ALLOWED")

	unknownField := httptest.NewRequest(http.MethodPost, "/api/v1/wallet/top-ups", bytes.NewBufferString(`{"Amount":10,"ignored":true}`))
	unknownField.Header.Set("Content-Type", "application/json")
	unknownField.Header.Set("Idempotency-Key", "unknown-field")
	unknownField.AddCookie(cookie)
	unknownRecorder := httptest.NewRecorder()
	server.Routes().ServeHTTP(unknownRecorder, unknownField)
	assertAPIError(t, unknownRecorder, http.StatusBadRequest, "INVALID_REQUEST")
}

func TestHealthReadinessAndMetrics(t *testing.T) {
	server, _ := newTestHTTPServer(1000)
	for _, path := range []string{"/healthz", "/readyz"} {
		recorder := httptest.NewRecorder()
		server.Routes().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		if recorder.Code != http.StatusOK {
			t.Fatalf("%s status = %d", path, recorder.Code)
		}
	}
	metrics := httptest.NewRecorder()
	server.Routes().ServeHTTP(metrics, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if metrics.Code != http.StatusOK || !strings.Contains(metrics.Body.String(), "board_http_requests_total") {
		t.Fatalf("unexpected metrics response: %d %s", metrics.Code, metrics.Body.String())
	}
}

func createTestSession(t *testing.T, server *HTTPServer) *http.Cookie {
	t.Helper()
	recorder := httptest.NewRecorder()
	server.Routes().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/board-state", nil))
	response := recorder.Result()
	cookies := response.Cookies()
	if len(cookies) != 1 {
		t.Fatalf("cookies = %#v", cookies)
	}
	return cookies[0]
}

func assertAPIError(t *testing.T, recorder *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if recorder.Code != status {
		t.Fatalf("status = %d, want %d, body = %s", recorder.Code, status, recorder.Body.String())
	}
	var payload struct {
		Error struct {
			Code string `json:"code"`
		}
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Error.Code != code {
		t.Fatalf("error code = %q, want %q", payload.Error.Code, code)
	}
}

func TestServiceSettlementPublishesRoundEvent(t *testing.T) {
	board := newBoard(1000)
	publisher := newInMemoryEventPublisher()
	service := NewBoardService(NewInMemoryBoardRepository(board), publisher, newPrometheusMetrics(), fixedClock{now: board.tables[0].End})
	if err := service.Settle(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(publisher.Events()) != 2 {
		t.Fatalf("settlement event count = %d, want 2", len(publisher.Events()))
	}
}
