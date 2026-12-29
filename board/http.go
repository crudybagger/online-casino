package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

const (
	sessionCookie = "room"
	maxBodyBytes  = 1024
)

type HTTPServer struct {
	service *BoardService
	metrics Metrics
	logger  *slog.Logger
	config  Config
}

func NewHTTPServer(service *BoardService, metrics Metrics, logger *slog.Logger, config Config) *HTTPServer {
	return &HTTPServer{service: service, metrics: metrics, logger: logger, config: config}
}

func (s *HTTPServer) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("GET /readyz", s.ready)
	mux.HandleFunc("GET /metrics", s.prometheus)
	mux.HandleFunc("POST /api/v1/sessions/guest", s.createGuest)
	mux.HandleFunc("GET /api/v1/board-state", s.state)
	mux.HandleFunc("POST /api/v1/bets", s.placeBet)
	mux.HandleFunc("POST /api/v1/wallet/top-ups", s.topUp)
	// Legacy aliases keep the original standalone browser working during its API migration.
	mux.HandleFunc("GET /api/state", s.state)
	mux.HandleFunc("POST /api/bet", s.placeBet)
	mux.HandleFunc("POST /api/add", s.topUp)
	mux.Handle("/", http.FileServer(http.Dir("web")))
	return s.withMiddleware(mux)
}

func (s *HTTPServer) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *HTTPServer) ready(w http.ResponseWriter, r *http.Request) {
	if err := s.service.Ready(r.Context()); err != nil {
		writeAPIError(w, r, apiError{status: http.StatusServiceUnavailable, code: "NOT_READY", message: "Service dependencies are not ready."})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}

func (s *HTTPServer) prometheus(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	_, _ = w.Write([]byte(s.metrics.RenderPrometheus()))
}

func (s *HTTPServer) createGuest(w http.ResponseWriter, r *http.Request) {
	if !s.requireSameOrigin(w, r) {
		return
	}
	token, state, err := s.service.CreateGuest(r.Context())
	if err != nil {
		s.handleError(w, r, err)
		return
	}
	s.setSessionCookie(w, token)
	s.metrics.SetOnlinePlayers(state.Online)
	writeJSON(w, http.StatusCreated, state)
}

func (s *HTTPServer) state(w http.ResponseWriter, r *http.Request) {
	token, err := s.sessionToken(r)
	if err != nil {
		// A read is allowed to create the initial anonymous play-credit session.
		token, state, createErr := s.service.CreateGuest(r.Context())
		if createErr != nil {
			s.handleError(w, r, createErr)
			return
		}
		s.setSessionCookie(w, token)
		s.metrics.SetOnlinePlayers(state.Online)
		writeJSON(w, http.StatusOK, state)
		return
	}
	state, err := s.service.State(r.Context(), token)
	if err != nil {
		s.handleError(w, r, err)
		return
	}
	s.metrics.SetOnlinePlayers(state.Online)
	writeJSON(w, http.StatusOK, state)
}

func (s *HTTPServer) placeBet(w http.ResponseWriter, r *http.Request) {
	if !s.requireSameOrigin(w, r) {
		return
	}
	token, err := s.sessionToken(r)
	if err != nil {
		s.handleError(w, r, apiError{status: 401, code: "UNAUTHENTICATED", message: "Create or refresh a guest session before placing a bet."})
		return
	}
	var request Request
	if err := decodeJSON(w, r, &request); err != nil {
		s.handleError(w, r, err)
		return
	}
	state, err := s.service.PlaceBet(r.Context(), token, r.Header.Get("Idempotency-Key"), request)
	if err != nil {
		s.handleError(w, r, err)
		return
	}
	s.metrics.SetOnlinePlayers(state.Online)
	writeJSON(w, http.StatusCreated, state)
}

func (s *HTTPServer) topUp(w http.ResponseWriter, r *http.Request) {
	if !s.requireSameOrigin(w, r) {
		return
	}
	token, err := s.sessionToken(r)
	if err != nil {
		s.handleError(w, r, apiError{status: 401, code: "UNAUTHENTICATED", message: "Create or refresh a guest session before adding credits."})
		return
	}
	var request struct {
		Amount int
	}
	if err := decodeJSON(w, r, &request); err != nil {
		s.handleError(w, r, err)
		return
	}
	state, err := s.service.TopUp(r.Context(), token, r.Header.Get("Idempotency-Key"), request.Amount)
	if err != nil {
		s.handleError(w, r, err)
		return
	}
	s.metrics.SetOnlinePlayers(state.Online)
	writeJSON(w, http.StatusCreated, state)
}

func (s *HTTPServer) withMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestID := r.Header.Get("X-Request-ID")
		if requestID == "" {
			requestID = randomRequestID()
		}
		w.Header().Set("X-Request-ID", requestID)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Cache-Control", "no-store")
		start := time.Now()
		recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(recorder, r.WithContext(context.WithValue(r.Context(), requestIDKey{}, requestID)))
		duration := time.Since(start)
		s.metrics.ObserveRequest(routePattern(r.URL.Path), r.Method, recorder.status, duration.Seconds())
		s.logger.Info("http request", "request_id", requestID, "method", r.Method, "path", r.URL.Path, "status", recorder.status, "duration_ms", duration.Milliseconds())
	})
}

func (s *HTTPServer) requireSameOrigin(w http.ResponseWriter, r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	expected := "http://" + r.Host
	if r.TLS != nil {
		expected = "https://" + r.Host
	}
	if origin == expected {
		return true
	}
	writeAPIError(w, r, apiError{status: http.StatusForbidden, code: "ORIGIN_NOT_ALLOWED", message: "Cross-origin commands are not allowed."})
	return false
}

func (s *HTTPServer) sessionToken(r *http.Request) (string, error) {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil || cookie.Value == "" {
		return "", errors.New("session cookie missing")
	}
	return cookie.Value, nil
}

func (s *HTTPServer) setSessionCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   s.config.cookieSecure,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   60 * 60 * 24,
	})
}

func (s *HTTPServer) handleError(w http.ResponseWriter, r *http.Request, err error) {
	if apiErr, ok := asAPIError(err); ok {
		writeAPIError(w, r, apiErr)
		return
	}
	s.logger.Error("unhandled request error", "request_id", requestIDFromContext(r.Context()), "error", err)
	writeAPIError(w, r, apiError{status: 500, code: "INTERNAL", message: "The server could not process the request."})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) error {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		return apiError{status: 415, code: "UNSUPPORTED_MEDIA_TYPE", message: "Content-Type must be application/json."}
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return apiError{status: 400, code: "INVALID_REQUEST", message: "Request body must be valid JSON with supported fields."}
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return apiError{status: 400, code: "INVALID_REQUEST", message: "Request body must contain a single JSON object."}
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeAPIError(w http.ResponseWriter, r *http.Request, problem apiError) {
	writeJSON(w, problem.status, map[string]any{"error": map[string]string{
		"code":       problem.code,
		"message":    problem.message,
		"request_id": requestIDFromContext(r.Context()),
	}})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

func (r *statusRecorder) Write(body []byte) (int, error) {
	return r.ResponseWriter.Write(body)
}

type requestIDKey struct{}

func requestIDFromContext(ctx context.Context) string {
	value, _ := ctx.Value(requestIDKey{}).(string)
	return value
}

func randomRequestID() string {
	var value [12]byte
	if _, err := rand.Read(value[:]); err != nil {
		return "request-id-unavailable"
	}
	return hex.EncodeToString(value[:])
}

func routePattern(path string) string {
	switch path {
	case "/api/v1/board-state", "/api/state":
		return "/api/v1/board-state"
	case "/api/v1/bets", "/api/bet":
		return "/api/v1/bets"
	case "/api/v1/wallet/top-ups", "/api/add":
		return "/api/v1/wallet/top-ups"
	default:
		return path
	}
}
