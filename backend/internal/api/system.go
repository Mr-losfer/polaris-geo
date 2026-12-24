package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/Mr-losfer/polaris-geo/backend/internal/store"
	"github.com/Mr-losfer/polaris-geo/backend/internal/updater"
)

func (s *Server) newUpdater() *updater.Updater {
	return updater.New(s.st, s.version)
}

func (s *Server) handleSystemInfo(w http.ResponseWriter, r *http.Request) {
	articles, _ := s.st.CountArticles()
	keywords, _ := s.st.CountKeywords()
	links, _ := s.st.CountLinks()
	visits, _ := s.st.CountVisits()
	up := s.newUpdater()
	mode := up.DetectMode()
	runtimeEnv := "binary"
	if _, err := os.Stat("/.dockerenv"); err == nil || mode == "docker" {
		runtimeEnv = "docker"
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"version":        s.version,
		"commit":         s.commit,
		"build_time":     s.buildTime,
		"go_version":     runtime.Version(),
		"uptime_seconds": int64(time.Since(s.startTime).Seconds()),
		"db_size_bytes":  s.st.DBSizeBytes(),
		"runtime":        runtimeEnv,
		"counts": map[string]int64{
			"articles": articles,
			"keywords": keywords,
			"links":    links,
			"visits":   visits,
		},
		"can_self_update": mode != "manual",
		"update_mode":     mode,
	})
}

func (s *Server) handleUpdatesCheck(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	res := s.newUpdater().Check(ctx)
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleUpdatesApply(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Version string `json:"version"`
	}
	if r.Body != nil {
		dec := json.NewDecoder(r.Body)
		if err := dec.Decode(&req); err != nil && !errors.Is(err, io.EOF) {
			var mbe *http.MaxBytesError
			if errors.As(err, &mbe) {
				writeError(w, http.StatusRequestEntityTooLarge, "请求体过大（上限 1MB）", "payload_too_large")
				return
			}
			writeError(w, http.StatusBadRequest, "请求参数格式错误", "bad_request")
			return
		}
	}
	up := s.newUpdater()
	mode := up.DetectMode()
	if mode == "manual" {
		writeError(w, http.StatusBadRequest, "当前运行环境不支持自动更新，请手动更新", "update_unsupported")
		return
	}
	version := strings.TrimSpace(req.Version)
	if version == "" || version == "latest" {
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		res := up.Check(ctx)
		cancel()
		if res.Error != "" {
			writeError(w, http.StatusBadGateway, "检查更新失败："+res.Error, "update_check_failed")
			return
		}
		if res.LatestVersion == "" {
			writeError(w, http.StatusBadGateway, "未获取到最新版本信息", "update_check_failed")
			return
		}
		version = res.LatestVersion
	}
	payload, _ := json.Marshal(map[string]any{
		"version":      version,
		"from_version": s.version,
		"to_version":   version,
		"mode":         mode,
	})
	jobID, err := s.st.CreateJob("update", "running", "准备更新到 "+version, string(payload))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "创建更新任务失败", "internal_error")
		return
	}
	historyID, err := s.st.AddUpdateHistory(s.version, version, mode, "running", "开始更新到 "+version)
	if err != nil {
		s.logger.Warn("create update history failed", "error", err.Error())
	}
	opts := updater.ApplyOptions{JobID: jobID, HistoryID: historyID, Version: version, Mode: mode}
	go func() {
		defer func() {
			if rec := recover(); rec != nil {
				s.logger.Error("update apply panic", "panic", rec)
			}
		}()
		if err := up.Apply(s.baseCtx, opts); err != nil {
			s.logger.Warn("update apply failed", "error", err.Error())
		}
	}()
	writeJSON(w, http.StatusOK, map[string]any{"job_id": jobID, "mode": mode})
}

type updateJobDTO struct {
	jobDTO
	FromVersion string `json:"from_version"`
	ToVersion   string `json:"to_version"`
	Mode        string `json:"mode"`
}

func (s *Server) handleUpdateJob(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效的任务 ID", "bad_request")
		return
	}
	job, err := s.st.GetJob(id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "任务不存在", "not_found")
			return
		}
		writeError(w, http.StatusInternalServerError, "读取任务失败", "internal_error")
		return
	}
	dto := updateJobDTO{jobDTO: toJobDTO(job)}
	var payload struct {
		FromVersion string `json:"from_version"`
		ToVersion   string `json:"to_version"`
		Version     string `json:"version"`
		Mode        string `json:"mode"`
	}
	if strings.TrimSpace(job.PayloadJSON) != "" {
		_ = json.Unmarshal([]byte(job.PayloadJSON), &payload)
	}
	dto.FromVersion = payload.FromVersion
	dto.ToVersion = payload.ToVersion
	if dto.ToVersion == "" {
		dto.ToVersion = payload.Version
	}
	dto.Mode = payload.Mode
	writeJSON(w, http.StatusOK, dto)
}

type updateHistoryDTO struct {
	ID          int64  `json:"id"`
	FromVersion string `json:"from_version"`
	ToVersion   string `json:"to_version"`
	Mode        string `json:"mode"`
	Status      string `json:"status"`
	Message     string `json:"message"`
	CreatedAt   string `json:"created_at"`
}

func (s *Server) handleUpdateHistory(w http.ResponseWriter, r *http.Request) {
	items, err := s.st.ListUpdateHistory(50)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "读取更新历史失败", "internal_error")
		return
	}
	out := make([]updateHistoryDTO, 0, len(items))
	for _, h := range items {
		out = append(out, updateHistoryDTO{
			ID: h.ID, FromVersion: h.FromVersion, ToVersion: h.ToVersion, Mode: h.Mode,
			Status: h.Status, Message: h.Message, CreatedAt: timeStr(h.CreatedAt),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
}
