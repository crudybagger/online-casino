package main

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"mime"
	"net/http"
	"strings"
	"time"
)

//go:embed web
var web embed.FS

const (
	sessionCookie = "room"
	maxBodyBytes  = 1024
)

type HTTPServer struct {
	service  BoardAPI
	metrics  Metrics
	logger   *slog.Logger
	config   Config
	dbs      databases
	accounts *accounts
	payments *payments
}

func NewHTTPServer(service BoardAPI, metrics Metrics, logger *slog.Logger, config Config) *HTTPServer {
	return &HTTPServer{service: service, metrics: metrics, logger: logger, config: config}
}

func (s *HTTPServer) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("GET /readyz", s.ready)
	mux.HandleFunc("GET /metrics", s.prometheus)
	mux.HandleFunc("GET /api/v1/mode", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]bool{"accounts": s.accounts != nil})
	})
	if s.accounts == nil {
		mux.HandleFunc("POST /api/v1/sessions/guest", s.createGuest)
	} else {
		s.accounts.routes(mux)
		s.payments.routes(mux)
		mux.HandleFunc("GET /api/v1/report.csv", s.report)
	}
	mux.HandleFunc("GET /api/v1/board-state", s.state)
	mux.HandleFunc("POST /api/v1/bets", s.placeBet)
	mux.HandleFunc("POST /api/v1/wallet/top-ups", s.topUp)
	// Legacy aliases keep the original standalone browser working during its API migration.
	mux.HandleFunc("GET /api/state", s.state)
	mux.HandleFunc("POST /api/bet", s.placeBet)
	mux.HandleFunc("POST /api/add", s.topUp)
	mux.HandleFunc("GET /api/", func(w http.ResponseWriter, r *http.Request) {
		writeAPIError(w, r, apiError{404, "NOT_FOUND", "Unknown endpoint."})
	})
	assets, err := fs.Sub(web, "web")
	if err != nil {
		panic(err)
	}
	mux.Handle("GET /", http.FileServerFS(assets))
	return s.withMiddleware(mux)
}

func (s *HTTPServer) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *HTTPServer) ready(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	for _, db := range s.dbs {
		if err := db.PingContext(ctx); err != nil {
			writeAPIError(w, r, apiError{503, "NOT_READY", "Storage unavailable."})
			return
		}
	}
	if err := s.service.Ready(ctx); err != nil {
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
		if s.accounts != nil {
			s.handleError(w, r, err)
			return
		}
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
	token, err := s.sessionToken(r)
	if err != nil {
		s.handleError(w, r, err)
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
	token, err := s.sessionToken(r)
	if err != nil {
		s.handleError(w, r, err)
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
		if requestID == "" || len(requestID) > 100 {
			requestID = randomRequestID()
		}
		w.Header().Set("X-Request-ID", requestID)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; base-uri 'none'; object-src 'none'; form-action 'self'")
		if s.config.cookieSecure {
			w.Header().Set("Strict-Transport-Security", "max-age=31536000")
		}
		start := time.Now()
		recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
		defer cancel()
		r = r.WithContext(context.WithValue(ctx, requestIDKey{}, requestID))
		if r.Method != http.MethodPost || r.URL.Path == "/api/v1/stripe/webhook" || s.requireSameOrigin(recorder, r) {
			next.ServeHTTP(recorder, r)
		}
		duration := time.Since(start)
		// Use registered patterns only. Raw paths and methods create unbounded labels.
		_, route, _ := strings.Cut(r.Pattern, " ")
		if route == "" {
			route = "unmatched"
		}
		method := r.Method
		switch method {
		case "GET", "HEAD", "POST":
		default:
			method = "OTHER"
		}
		s.metrics.ObserveRequest(routePattern(route), method, recorder.status, duration.Seconds())
		s.logger.Info("http request", "request_id", requestID, "method", r.Method, "route", route, "status", recorder.status, "duration_ms", duration.Milliseconds())
	})
}

func (s *HTTPServer) requireSameOrigin(w http.ResponseWriter, r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" && s.accounts == nil {
		return true
	}
	expected := "http://" + r.Host
	if r.TLS != nil {
		expected = "https://" + r.Host
	}
	if s.config.origin != "" {
		expected = s.config.origin
	}
	if origin == expected && r.Header.Get("Sec-Fetch-Site") != "cross-site" {
		return true
	}
	writeAPIError(w, r, apiError{status: http.StatusForbidden, code: "ORIGIN_NOT_ALLOWED", message: "Cross-origin commands are not allowed."})
	return false
}

func (s *HTTPServer) sessionToken(r *http.Request) (string, error) {
	if s.accounts != nil {
		user, err := s.accounts.userID(r)
		if err != nil {
			return "", apiError{503, "AUTH_UNAVAILABLE", "Account service unavailable."}
		}
		if user == "" {
			return "", signInRequired()
		}
		return user, nil
	}
	cookie, err := r.Cookie(sessionCookie)
	if err != nil || cookie.Value == "" {
		return "", apiError{401, "UNAUTHENTICATED", "Guest session missing."}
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
	s.logger.Error("unhandled request error", "request_id", requestIDFromContext(r.Context()), "error_type", fmt.Sprintf("%T", err))
	writeAPIError(w, r, apiError{status: 500, code: "INTERNAL", message: "The server could not process the request."})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) error {
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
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
