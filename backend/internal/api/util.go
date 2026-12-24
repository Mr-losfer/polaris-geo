package api

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
)

func trimFloat(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

func itoa(n int) string { return strconv.Itoa(n) }

var errInvalidID = errors.New("无效的 ID")

type httpErr struct {
	status int
	msg    string
	code   string
}

func (e *httpErr) Error() string { return e.msg }

func (s *Server) writeErr(w http.ResponseWriter, err error) {
	var he *httpErr
	if errors.As(err, &he) {
		writeError(w, he.status, he.msg, he.code)
		return
	}
	s.logger.Error("handler error", "error", err.Error())
	writeError(w, http.StatusInternalServerError, "服务器内部错误", "internal_error")
}

// pathID parses the {id} URL parameter into a positive int64.
func pathID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, errInvalidID
	}
	return id, nil
}
