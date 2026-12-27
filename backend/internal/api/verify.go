package api

import (
	"errors"
	"net/http"
	"regexp"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/Mr-losfer/polaris-geo/backend/internal/store"
)

// VerifyMeta 是解析后的站长验证 meta 标签。
type VerifyMeta struct {
	Name    string `json:"name"`
	Content string `json:"content"`
}

var (
	verifyMetaNameRe = regexp.MustCompile(`^[a-zA-Z0-9._:-]{1,64}$`)
	verifyFileNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)
	verifyMetaForbid = map[string]bool{"http-equiv": true, "charset": true, "property": true}
)

func isMetaSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == '\f'
}

func validMetaAttrName(name string) bool {
	if name == "" {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == ':' || c == '_' || c == '-' {
			continue
		}
		return false
	}
	return true
}

func validVerifyMetaContent(s string) bool {
	rs := []rune(s)
	if len(rs) == 0 || len(rs) > 512 {
		return false
	}
	for _, c := range rs {
		if c < 0x21 || c > 0x7e {
			return false
		}
		switch c {
		case '<', '>', '"', '\'':
			return false
		}
	}
	return true
}

// parseMetaTagAttrs 解析 `<meta ...>` 标签内部的属性列表，支持无序、单双引号。
func parseMetaTagAttrs(inner string) (map[string]string, bool) {
	attrs := make(map[string]string)
	i, n := 0, len(inner)
	for i < n {
		for i < n && isMetaSpace(inner[i]) {
			i++
		}
		if i >= n {
			break
		}
		if inner[i] == '/' {
			i++
			continue
		}
		start := i
		for i < n && !isMetaSpace(inner[i]) && inner[i] != '=' && inner[i] != '/' {
			i++
		}
		if i == start {
			return nil, false
		}
		key := strings.ToLower(inner[start:i])
		if !validMetaAttrName(key) {
			return nil, false
		}
		for i < n && isMetaSpace(inner[i]) {
			i++
		}
		val := ""
		if i < n && inner[i] == '=' {
			i++
			for i < n && isMetaSpace(inner[i]) {
				i++
			}
			if i >= n {
				return nil, false
			}
			if inner[i] == '"' || inner[i] == '\'' {
				quote := inner[i]
				i++
				vstart := i
				for i < n && inner[i] != quote {
					i++
				}
				if i >= n {
					return nil, false
				}
				val = inner[vstart:i]
				i++
			} else {
				vstart := i
				for i < n && !isMetaSpace(inner[i]) && inner[i] != '/' {
					i++
				}
				if i == vstart {
					return nil, false
				}
				val = inner[vstart:i]
			}
		}
		attrs[key] = val
	}
	return attrs, true
}

// scanMetaTags 从任意文本中提取 <meta ...> 标签（大小写不敏感，跳过引号内的 '>'）。
// 支持一行多个标签、跨行属性以及粘贴整段 <head> 片段。
func scanMetaTags(raw string) []string {
	tags := make([]string, 0)
	lower := strings.ToLower(raw)
	for i := 0; i < len(raw); {
		idx := strings.Index(lower[i:], "<meta")
		if idx < 0 {
			break
		}
		start := i + idx
		j := start + len("<meta")
		if j >= len(raw) {
			break
		}
		// The character after "meta" must be a delimiter, not part of another word.
		switch raw[j] {
		case ' ', '\t', '\n', '\r', '\f', '/', '>':
		default:
			i = j
			continue
		}
		k := j
		var quote byte
		for k < len(raw) {
			ch := raw[k]
			if quote != 0 {
				if ch == quote {
					quote = 0
				}
			} else if ch == '"' || ch == '\'' {
				quote = ch
			} else if ch == '>' {
				break
			}
			k++
		}
		if k >= len(raw) {
			// Unterminated tag: stop scanning.
			break
		}
		tags = append(tags, raw[start:k+1])
		i = k + 1
	}
	return tags
}

// ParseVerifyMetas 按契约解析站长验证 meta 标签，结果幂等且只输出标准重建后的 name/content。
func ParseVerifyMetas(raw string) []VerifyMeta {
	out := make([]VerifyMeta, 0)
	if strings.TrimSpace(raw) == "" {
		return out
	}
	positions := make(map[string]int)
	for _, tag := range scanMetaTags(raw) {
		inner := strings.TrimSpace(tag[len("<meta") : len(tag)-1])
		inner = strings.TrimSpace(strings.TrimSuffix(inner, "/"))
		attrs, ok := parseMetaTagAttrs(inner)
		if !ok {
			continue
		}
		forbidden := false
		for k := range attrs {
			if verifyMetaForbid[k] {
				forbidden = true
				break
			}
		}
		if forbidden {
			continue
		}
		name, hasName := attrs["name"]
		content, hasContent := attrs["content"]
		if !hasName || !hasContent {
			continue
		}
		if !verifyMetaNameRe.MatchString(name) {
			continue
		}
		lname := strings.ToLower(name)
		if !strings.Contains(lname, "verif") && !strings.Contains(lname, "validat") {
			continue
		}
		if !validVerifyMetaContent(content) {
			continue
		}
		if pos, exists := positions[name]; exists {
			out[pos].Content = content
			continue
		}
		if len(out) >= 20 {
			continue
		}
		positions[name] = len(out)
		out = append(out, VerifyMeta{Name: name, Content: content})
	}
	return out
}

func verifyFileExt(name string) string {
	idx := strings.LastIndex(name, ".")
	if idx <= 0 || idx == len(name)-1 {
		return ""
	}
	return strings.ToLower(name[idx+1:])
}

// validVerifyFileName 校验验证文件名与扩展名白名单。
func validVerifyFileName(name string) bool {
	if !verifyFileNameRe.MatchString(name) || strings.Contains(name, "..") {
		return false
	}
	switch verifyFileExt(name) {
	case "html", "htm", "xml", "txt":
		return true
	}
	return false
}

func verifyFileContentType(name string) string {
	switch verifyFileExt(name) {
	case "html", "htm":
		return "text/html; charset=utf-8"
	case "xml":
		return "application/xml; charset=utf-8"
	case "txt":
		return "text/plain; charset=utf-8"
	}
	return "application/octet-stream"
}

type verifyFileItem struct {
	Name        string `json:"name"`
	Size        int    `json:"size"`
	ContentType string `json:"content_type"`
	URL         string `json:"url"`
	UpdatedAt   string `json:"updated_at"`
}

func verifyFileURL(site siteSettings, name string) string {
	base := strings.TrimRight(strings.TrimSpace(site.SiteURL), "/")
	if base == "" {
		return "/" + name
	}
	return base + "/" + name
}

func (s *Server) toVerifyFileItem(f *store.VerifyFile, site siteSettings) verifyFileItem {
	return verifyFileItem{
		Name:        f.Name,
		Size:        f.Size,
		ContentType: f.ContentType,
		URL:         verifyFileURL(site, f.Name),
		UpdatedAt:   timeStr(f.UpdatedAt),
	}
}

func (s *Server) handleListVerifyFiles(w http.ResponseWriter, r *http.Request) {
	files, err := s.st.ListVerifyFiles()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "查询验证文件失败", "internal_error")
		return
	}
	site := s.loadSiteSettings()
	items := make([]verifyFileItem, 0, len(files))
	for _, f := range files {
		items = append(items, s.toVerifyFileItem(f, site))
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

type verifyFileCreateReq struct {
	Name    string `json:"name"`
	Content string `json:"content"`
}

func (s *Server) handleCreateVerifyFile(w http.ResponseWriter, r *http.Request) {
	var req verifyFileCreateReq
	if !decodeJSON(w, r, &req) {
		return
	}
	if !validVerifyFileName(req.Name) {
		writeError(w, http.StatusBadRequest,
			"文件名不合法：需以字母或数字开头，仅含字母、数字、点、下划线、连字符（最长 128 字符），且扩展名仅支持 html/htm/xml/txt",
			"invalid_filename")
		return
	}
	if len(req.Content) == 0 || len(req.Content) > 65536 {
		writeError(w, http.StatusBadRequest, "验证文件内容不能为空且不能超过 65536 字节", "invalid_content")
		return
	}
	ct := verifyFileContentType(req.Name)
	created, err := s.st.UpsertVerifyFile(req.Name, []byte(req.Content), ct)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "保存验证文件失败", "internal_error")
		return
	}
	f, err := s.st.GetVerifyFile(req.Name)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "读取验证文件失败", "internal_error")
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	writeJSON(w, status, map[string]any{"item": s.toVerifyFileItem(f, s.loadSiteSettings())})
}

func (s *Server) handleDeleteVerifyFile(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	deleted, err := s.st.DeleteVerifyFile(name)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "删除验证文件失败", "internal_error")
		return
	}
	if !deleted {
		writeError(w, http.StatusNotFound, "验证文件不存在", "not_found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleRootFile 统一处理根路径单段文件：验证文件 > IndexNow key > 404 HTML。
func (s *Server) handleRootFile(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "file")
	if validVerifyFileName(name) {
		if f, err := s.st.GetVerifyFile(name); err == nil {
			w.Header().Set("Content-Type", f.ContentType)
			w.Header().Set("Cache-Control", "public, max-age=300")
			w.WriteHeader(http.StatusOK)
			if r.Method != http.MethodHead {
				_, _ = w.Write(f.Content)
			}
			return
		} else if !errors.Is(err, store.ErrNotFound) {
			s.logger.Error("verify file load failed", "name", name, "error", err.Error())
		}
	}
	key := strings.TrimSpace(s.st.StringSetting("submit.indexnow_key", ""))
	if key != "" && name == key+".txt" {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		w.WriteHeader(http.StatusOK)
		if r.Method != http.MethodHead {
			_, _ = w.Write([]byte(key))
		}
		return
	}
	s.writeNotFoundHTML(w, r)
}
