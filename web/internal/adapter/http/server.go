// Package http serves the web UI and browser-facing adapter endpoints.
package http

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/SaaS/YouTube/web/internal/app"
	"github.com/SaaS/YouTube/web/internal/domain/entity"
	"github.com/SaaS/YouTube/web/pkg/contract"
)

// Server is the web adapter HTTP server.
type Server struct {
	service       *app.Service
	staticDir     string
	secureCookies bool
	logger        *slog.Logger
}

// New creates a Server.
func New(service *app.Service, staticDir string, secureCookies bool, logger *slog.Logger) *Server {
	return &Server{service: service, staticDir: staticDir, secureCookies: secureCookies, logger: logger}
}

// Handler returns the HTTP handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc(contract.RouteLogin, s.handleLogin)
	mux.HandleFunc(contract.RouteRefresh, s.handleRefresh)
	mux.HandleFunc(contract.RouteLogout, s.handleLogout)
	mux.HandleFunc(contract.RouteChat, s.handleChat)
	mux.HandleFunc(contract.RouteConfirmation, s.handleConfirmation)
	mux.HandleFunc(contract.RouteStatus, s.handleStatus)
	mux.HandleFunc(contract.RouteStream, s.handleStream)
	mux.HandleFunc(contract.RouteHealth, s.handleHealth)
	mux.Handle("/", s.staticHandler())
	return withSecurityHeaders(mux)
}

func (s *Server) staticHandler() http.Handler {
	fs := http.FileServer(http.Dir(s.staticDir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			writeJSON(w, http.StatusNotFound, entity.ErrorResponse("not_found", "Not found."))
			return
		}
		clean := filepath.Clean(r.URL.Path)
		if clean == "." || clean == "/" {
			http.ServeFile(w, r, filepath.Join(s.staticDir, "index.html"))
			return
		}
		if filepath.Ext(clean) == "" {
			http.ServeFile(w, r, filepath.Join(s.staticDir, "index.html"))
			return
		}
		fs.ServeHTTP(w, r)
	})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w)
		return
	}
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, entity.ErrorResponse("invalid_request", "Invalid request body."))
		return
	}
	resp, sessionID, err := s.service.Login(r.Context(), body.Username, body.Password)
	if err != nil {
		if s.logger != nil { s.logger.Error("login failed", "error", err.Error()) }
		writeJSON(w, http.StatusInternalServerError, entity.ErrorResponse("internal_error", "The request could not be processed."))
		return
	}
	if sessionID != "" {
		http.SetCookie(w, s.cookie(sessionID, 24*time.Hour))
	}
	writeJSON(w, statusFor(resp), resp)
}

func (s *Server) handleRefresh(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w)
		return
	}
	resp, _, _ := s.service.Status(r.Context(), s.sessionID(r))
	// Status endpoint already reports auth state; refresh is handled server-side on workflow calls.
	// Return current status to keep browser state coherent.
	writeJSON(w, statusFor(resp), resp)
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w)
		return
	}
	resp, err := s.service.Logout(r.Context(), s.sessionID(r))
	if err != nil {
		if s.logger != nil { s.logger.Error("logout failed", "error", err.Error()) }
		resp = entity.Response{Status: entity.StatusCompleted, Message: "Signed out."}
	}
	http.SetCookie(w, s.cookie("", -time.Hour))
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleChat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w)
		return
	}
	var body struct {
		Message       string         `json:"message"`
		SeriesID      string         `json:"series_id"`
		EpisodeNumber int            `json:"episode_number"`
		RunID         string         `json:"run_id"`
		Context       map[string]any `json:"context"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, entity.ErrorResponse("invalid_request", "Invalid request body."))
		return
	}
	ctx := body.Context
	if ctx == nil {
		ctx = map[string]any{}
	}
	if body.SeriesID != "" {
		ctx["series_id"] = body.SeriesID
	}
	if body.EpisodeNumber > 0 {
		ctx["episode_number"] = body.EpisodeNumber
	}
	if body.RunID != "" {
		ctx["run_id"] = body.RunID
	}
	resp, err := s.service.Chat(r.Context(), s.sessionID(r), body.Message, ctx)
	if err != nil {
		if s.logger != nil { s.logger.Error("chat failed", "error", err.Error()) }
		writeJSON(w, http.StatusInternalServerError, entity.ErrorResponse("internal_error", "The request could not be processed."))
		return
	}
	if resp.Status == entity.StatusAuthRequired {
		http.SetCookie(w, s.cookie("", -time.Hour))
	}
	writeJSON(w, statusFor(resp), resp)
}

func (s *Server) handleConfirmation(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w)
		return
	}
	var body map[string]any
	if err := decodeJSON(w, r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, entity.ErrorResponse("invalid_request", "Invalid request body."))
		return
	}
	resp, err := s.service.Confirm(r.Context(), s.sessionID(r), body)
	if err != nil {
		if s.logger != nil { s.logger.Error("confirmation failed", "error", err.Error()) }
		writeJSON(w, http.StatusInternalServerError, entity.ErrorResponse("internal_error", "The request could not be processed."))
		return
	}
	if resp.Status == entity.StatusAuthRequired {
		http.SetCookie(w, s.cookie("", -time.Hour))
	}
	writeJSON(w, statusFor(resp), resp)
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w)
		return
	}
	resp, _, _ := s.service.Status(r.Context(), s.sessionID(r))
	if resp.Status == entity.StatusAuthRequired {
		http.SetCookie(w, s.cookie("", -time.Hour))
	}
	writeJSON(w, statusFor(resp), resp)
}

func (s *Server) handleStream(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeJSON(w, http.StatusInternalServerError, entity.ErrorResponse("stream_unsupported", "Streaming is not supported."))
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	send := func() bool {
		resp, _, _ := s.service.Status(r.Context(), s.sessionID(r))
		data, _ := json.Marshal(resp)
		if _, err := w.Write([]byte("event: status\ndata: " + string(data) + "\n\n")); err != nil {
			return false
		}
		flusher.Flush()
		return resp.Status != entity.StatusAuthRequired
	}
	if !send() {
		return
	}
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
			if !send() {
				return
			}
		}
	}
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) sessionID(r *http.Request) string {
	cookie, err := r.Cookie(contract.SessionCookieName)
	if err != nil {
		return ""
	}
	return cookie.Value
}

func (s *Server) cookie(value string, maxAge time.Duration) *http.Cookie {
	c := &http.Cookie{
		Name:     contract.SessionCookieName,
		Value:    value,
		Path:     "/",
		HttpOnly: true,
		Secure:   s.secureCookies,
		SameSite: http.SameSiteStrictMode,
	}
	if maxAge < 0 {
		c.MaxAge = -1
	} else {
		c.MaxAge = int(maxAge / time.Second)
		c.Expires = time.Now().Add(maxAge)
	}
	return c
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}

func writeMethodNotAllowed(w http.ResponseWriter) {
	writeJSON(w, http.StatusMethodNotAllowed, entity.ErrorResponse("method_not_allowed", "Method not allowed."))
}

func statusFor(resp entity.Response) int {
	switch resp.Status {
	case entity.StatusAuthRequired:
		return http.StatusUnauthorized
	case entity.StatusError:
		if resp.ErrorCode == "invalid_request" {
			return http.StatusBadRequest
		}
		return http.StatusBadGateway
	default:
		return http.StatusOK
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func withSecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self'; script-src 'self'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'self'; form-action 'self'")
		next.ServeHTTP(w, r)
	})
}

// Ensure unused imports are intentional in minimal builds.
var _ = context.Background
