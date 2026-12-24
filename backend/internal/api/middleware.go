package api

import (
	"context"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"github.com/Mr-losfer/polaris-geo/backend/internal/store"
	"github.com/Mr-losfer/polaris-geo/backend/internal/tracker"
)

const maxBodyBytes = 1 << 20 // 1MB

type ctxKey string

const (
	ctxKeyUser ctxKey = "polaris_user"
	ctxKeyIP   ctxKey = "polaris_ip"
)

type statusRecorder struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (r *statusRecorder) WriteHeader(code int) {
	if r.status == 0 {
		r.status = code
		r.ResponseWriter.WriteHeader(code)
	}
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	n, err := r.ResponseWriter.Write(b)
	r.bytes += n
	return n, err
}

func (r *statusRecorder) Flush() {
	if f, ok := r.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

func clientIPOf(r *http.Request, trustProxy bool) string {
	headers := map[string]string{
		"X-Forwarded-For": r.Header.Get("X-Forwarded-For"),
		"X-Real-IP":       r.Header.Get("X-Real-IP"),
	}
	return tracker.ExtractIP(r.RemoteAddr, headers, trustProxy)
}

func (s *Server) clientIP(r *http.Request) string {
	if ip, ok := r.Context().Value(ctxKeyIP).(string); ok && ip != "" {
		return ip
	}
	return clientIPOf(r, s.cfg.TrustProxy)
}

func (s *Server) mwRecoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				s.logger.Error("panic recovered", "panic", rec, "path", r.URL.Path, "stack", string(debug.Stack()))
				writeError(w, http.StatusInternalServerError, "服务器内部错误", "internal_error")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func (s *Server) mwIP(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip := clientIPOf(r, s.cfg.TrustProxy)
		ctx := context.WithValue(r.Context(), ctxKeyIP, ip)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (s *Server) mwLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w}
		next.ServeHTTP(rec, r)
		status := rec.status
		if status == 0 {
			status = http.StatusOK
		}
		attrs := []any{
			"method", r.Method,
			"path", r.URL.Path,
			"status", status,
			"duration_ms", time.Since(start).Milliseconds(),
			"ip", s.clientIP(r),
		}
		quiet := strings.HasPrefix(r.URL.Path, "/api/v1/track") || r.URL.Path == "/t.js"
		if quiet {
			s.logger.Debug("request", attrs...)
		} else {
			s.logger.Info("request", attrs...)
		}
	})
}

func (s *Server) mwSecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "SAMEORIGIN")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=()")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) mwBodyLimit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.ContentLength > maxBodyBytes {
			writeError(w, http.StatusRequestEntityTooLarge, "请求体过大（上限 1MB）", "payload_too_large")
			return
		}
		if r.Body != nil {
			r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) originAllowed(origin string) bool {
	origin = strings.TrimRight(strings.TrimSpace(origin), "/")
	for _, allowed := range s.cfg.CORSOrigins {
		if origin == strings.TrimRight(allowed, "/") {
			return true
		}
	}
	return false
}

func (s *Server) mwCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" && s.originAllowed(origin) {
			h := w.Header()
			h.Set("Access-Control-Allow-Origin", origin)
			h.Add("Vary", "Origin")
			h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
			h.Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
			h.Set("Access-Control-Max-Age", "600")
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) mwAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := strings.TrimSpace(r.Header.Get("Authorization"))
		if len(header) < 7 || !strings.EqualFold(header[:7], "Bearer ") {
			writeError(w, http.StatusUnauthorized, "未登录或登录已过期", "unauthorized")
			return
		}
		token := strings.TrimSpace(header[7:])
		payload, err := verifyToken(s.cfg.Secret, token, time.Now())
		if err != nil {
			writeError(w, http.StatusUnauthorized, "未登录或登录已过期", "unauthorized")
			return
		}
		user, err := s.st.GetUserByID(payload.UID)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "账号不存在或已被删除", "unauthorized")
			return
		}
		ctx := context.WithValue(r.Context(), ctxKeyUser, user)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func currentUser(r *http.Request) *store.User {
	u, _ := r.Context().Value(ctxKeyUser).(*store.User)
	return u
}

func (s *Server) audit(userID int64, action, detail string, r *http.Request) {
	if err := s.st.InsertAuditLog(userID, action, detail, s.clientIP(r)); err != nil {
		s.logger.Warn("audit log failed", slog.String("action", action), slog.String("error", err.Error()))
	}
}
