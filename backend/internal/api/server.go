// Package api implements HTTP routes, middleware and handlers.
package api

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/Mr-losfer/polaris-geo/backend/internal/config"
	"github.com/Mr-losfer/polaris-geo/backend/internal/store"
)

// Deps holds server dependencies.
type Deps struct {
	Store     *store.Store
	Cfg       config.Config
	Version   string
	Commit    string
	BuildTime string
	StartTime time.Time
	Logger    *slog.Logger
	BaseCtx   context.Context
}

// Server owns all HTTP handlers.
type Server struct {
	st         *store.Store
	cfg        config.Config
	version    string
	commit     string
	buildTime  string
	startTime  time.Time
	logger     *slog.Logger
	baseCtx    context.Context
	loginLimit *loginLimiter
	trackLimit *windowLimiter
	handler    http.Handler
}

// New constructs a Server and builds its router.
func New(d Deps) *Server {
	logger := d.Logger
	if logger == nil {
		logger = slog.Default()
	}
	baseCtx := d.BaseCtx
	if baseCtx == nil {
		baseCtx = context.Background()
	}
	start := d.StartTime
	if start.IsZero() {
		start = time.Now()
	}
	s := &Server{
		st:         d.Store,
		cfg:        d.Cfg,
		version:    d.Version,
		commit:     d.Commit,
		buildTime:  d.BuildTime,
		startTime:  start,
		logger:     logger,
		baseCtx:    baseCtx,
		loginLimit: newLoginLimiter(5, time.Minute),
		trackLimit: newWindowLimiter(120, time.Minute),
	}
	s.handler = s.buildRouter()
	return s
}

// Handler returns the root HTTP handler.
func (s *Server) Handler() http.Handler { return s.handler }
