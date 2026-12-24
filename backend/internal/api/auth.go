package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/Mr-losfer/polaris-geo/backend/internal/store"
)

func (s *Server) handleSystemStatus(w http.ResponseWriter, r *http.Request) {
	count, err := s.st.CountUsers()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "读取系统状态失败", "internal_error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"initialized": count > 0,
		"version":     s.version,
		"site_name":   s.st.StringSetting("site.name", "Polaris GEO"),
		"brand_name":  s.st.StringSetting("site.brand_name", ""),
	})
}

type credentialsReq struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func (s *Server) handleSetup(w http.ResponseWriter, r *http.Request) {
	count, err := s.st.CountUsers()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "检查初始化状态失败", "internal_error")
		return
	}
	if count > 0 {
		writeError(w, http.StatusConflict, "系统已初始化，请直接登录", "already_initialized")
		return
	}
	var req credentialsReq
	if !decodeJSON(w, r, &req) {
		return
	}
	username := strings.TrimSpace(req.Username)
	if len(username) < 1 || len(username) > 64 {
		writeError(w, http.StatusBadRequest, "用户名长度需为 1–64 个字符", "invalid_username")
		return
	}
	if len(req.Password) < 6 || len(req.Password) > 128 {
		writeError(w, http.StatusBadRequest, "密码长度需为 6–128 个字符", "weak_password")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "密码加密失败", "internal_error")
		return
	}
	id, err := s.st.CreateUser(username, string(hash), "admin")
	if err != nil {
		if errors.Is(err, store.ErrConflict) {
			writeError(w, http.StatusConflict, "系统已初始化，请直接登录", "already_initialized")
			return
		}
		writeError(w, http.StatusInternalServerError, "创建管理员失败", "internal_error")
		return
	}
	user, err := s.st.GetUserByID(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "读取用户失败", "internal_error")
		return
	}
	_ = s.st.TouchLastLogin(id)
	token := signToken(s.cfg.Secret, user.ID, user.Username, time.Now())
	s.audit(user.ID, "setup", "初始化管理员账号", r)
	writeJSON(w, http.StatusOK, map[string]any{"token": token, "user": toUserDTO(user)})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	ip := s.clientIP(r)
	if blocked, retry := s.loginLimit.Blocked(ip); blocked {
		w.Header().Set("Retry-After", strconv.Itoa(int(retry.Seconds())+1))
		writeError(w, http.StatusTooManyRequests, "登录失败次数过多，请稍后再试", "rate_limited")
		return
	}
	var req credentialsReq
	if !decodeJSON(w, r, &req) {
		return
	}
	username := strings.TrimSpace(req.Username)
	user, err := s.st.GetUserByUsername(username)
	if err != nil || bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)) != nil {
		s.loginLimit.Fail(ip)
		writeError(w, http.StatusUnauthorized, "用户名或密码错误", "invalid_credentials")
		return
	}
	s.loginLimit.Reset(ip)
	_ = s.st.TouchLastLogin(user.ID)
	token := signToken(s.cfg.Secret, user.ID, user.Username, time.Now())
	s.audit(user.ID, "login", "登录成功", r)
	writeJSON(w, http.StatusOK, map[string]any{"token": token, "user": toUserDTO(user)})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	if user == nil {
		writeError(w, http.StatusUnauthorized, "未登录或登录已过期", "unauthorized")
		return
	}
	dto := toUserDTO(user)
	// Return the user fields at top level and under "user" for client compatibility.
	writeJSON(w, http.StatusOK, map[string]any{
		"id":         dto.ID,
		"username":   dto.Username,
		"role":       dto.Role,
		"created_at": dto.CreatedAt,
		"user":       dto,
	})
}

type changePasswordReq struct {
	OldPassword string `json:"old_password"`
	NewPassword string `json:"new_password"`
}

func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	if user == nil {
		writeError(w, http.StatusUnauthorized, "未登录或登录已过期", "unauthorized")
		return
	}
	var req changePasswordReq
	if !decodeJSON(w, r, &req) {
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.OldPassword)) != nil {
		writeError(w, http.StatusBadRequest, "原密码不正确", "invalid_password")
		return
	}
	if len(req.NewPassword) < 6 || len(req.NewPassword) > 128 {
		writeError(w, http.StatusBadRequest, "新密码长度需为 6–128 个字符", "weak_password")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "密码加密失败", "internal_error")
		return
	}
	if err := s.st.UpdateUserPassword(user.ID, string(hash)); err != nil {
		writeError(w, http.StatusInternalServerError, "更新密码失败", "internal_error")
		return
	}
	s.audit(user.ID, "change_password", "修改密码", r)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
