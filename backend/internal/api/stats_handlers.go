package api

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/Mr-losfer/polaris-geo/backend/internal/stats"
)

func (s *Server) statsService() *stats.Service {
	return &stats.Service{Store: s.st}
}

func (s *Server) parseStatsRange(w http.ResponseWriter, r *http.Request) (*stats.RangeParams, bool) {
	q := r.URL.Query()
	rp, err := s.statsService().ParseRange(q.Get("range"), q.Get("from"), q.Get("to"))
	if err != nil {
		var bre *stats.BadRequestError
		if errors.As(err, &bre) {
			writeError(w, http.StatusBadRequest, bre.Msg, "bad_request")
			return nil, false
		}
		writeError(w, http.StatusInternalServerError, "解析时间范围失败", "internal_error")
		return nil, false
	}
	return rp, true
}

func (s *Server) handleOverview(w http.ResponseWriter, r *http.Request) {
	rp, ok := s.parseStatsRange(w, r)
	if !ok {
		return
	}
	ov, err := s.statsService().Overview(r.Context(), rp)
	if err != nil {
		s.logger.Error("overview query failed", "error", err.Error())
		writeError(w, http.StatusInternalServerError, "查询统计概览失败", "internal_error")
		return
	}
	writeJSON(w, http.StatusOK, ov)
}

func (s *Server) handleAnalyticsSources(w http.ResponseWriter, r *http.Request) {
	rp, ok := s.parseStatsRange(w, r)
	if !ok {
		return
	}
	resp, err := s.statsService().Sources(r.Context(), rp)
	if err != nil {
		s.logger.Error("analytics sources query failed", "error", err.Error())
		writeError(w, http.StatusInternalServerError, "查询来源分析失败", "internal_error")
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleAnalyticsVisits(w http.ResponseWriter, r *http.Request) {
	rp, ok := s.parseStatsRange(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	pageSize, _ := strconv.Atoi(q.Get("page_size"))
	page, pageSize = parsePage(page, pageSize)
	resp, err := s.statsService().Visits(r.Context(), &stats.VisitsQuery{
		Range:    rp,
		Source:   q.Get("source"),
		Engine:   q.Get("engine"),
		Event:    q.Get("event"),
		Page:     page,
		PageSize: pageSize,
	})
	if err != nil {
		var bre *stats.BadRequestError
		if errors.As(err, &bre) {
			writeError(w, http.StatusBadRequest, bre.Msg, "bad_request")
			return
		}
		s.logger.Error("analytics visits query failed", "error", err.Error())
		writeError(w, http.StatusInternalServerError, "查询访问明细失败", "internal_error")
		return
	}
	writeJSON(w, http.StatusOK, resp)
}
