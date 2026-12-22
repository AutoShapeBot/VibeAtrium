package httpapi

import (
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"strings"
	"time"

	"github.com/AutoShapeBot/VibeAtrium/internal/audit"
	"github.com/AutoShapeBot/VibeAtrium/internal/platform"
	"github.com/AutoShapeBot/VibeAtrium/internal/templates"
)

func (s *Server) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	all, err := s.settings.All(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, all)
}

func (s *Server) handlePatchSettings(w http.ResponseWriter, r *http.Request) {
	if !s.requireRoles(w, r, "platform_admin") {
		return
	}
	u := platform.UserFrom(r.Context())
	var in map[string]any
	if err := platform.DecodeJSON(r, &in); err != nil || len(in) == 0 {
		platform.WriteError(w, r, http.StatusBadRequest, "bad_request", "请求格式错误")
		return
	}
	if err := validateSettingsPatch(in); err != nil {
		s.fail(w, r, err)
		return
	}
	if err := s.settings.SetMany(r.Context(), in, u.ID); err != nil {
		s.fail(w, r, err)
		return
	}
	keys := make([]string, 0, len(in))
	for k := range in {
		keys = append(keys, k)
	}
	s.logAudit(r, "settings.updated", "settings", "", map[string]any{"keys": keys})
	all, err := s.settings.All(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, all)
}

func validateSettingsPatch(in map[string]any) error {
	intRanges := map[string][2]int{
		"listed.default_days":    {1, 365},
		"attachment.max_size_mb": {1, 50},
		"attachment.max_count":   {1, 20},
		"login.fail_threshold":   {3, 20},
		"login.lock_minutes":     {1, 120},
	}
	for k, bounds := range intRanges {
		if v, ok := in[k]; ok {
			f, ok := v.(float64)
			if !ok || int(f) < bounds[0] || int(f) > bounds[1] {
				return platform.Validation(fmt.Sprintf("设置项 %s 取值需在 %d-%d 之间", k, bounds[0], bounds[1]))
			}
		}
	}
	return nil
}

func (s *Server) handleDownloadTemplate(w http.ResponseWriter, r *http.Request) {
	version := s.settings.GetString(r.Context(), "template.version")
	if version == "" {
		version = "1.0"
	}
	data := templates.AppForm()
	if p, err := s.storage.Path("templates/appform.docx"); err == nil {
		if b, err := readFileIfExists(p); err == nil && len(b) > 0 {
			data = b
		}
	}
	name := fmt.Sprintf("VibeAtrium应用接入申请表-v%s.docx", version)
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.wordprocessingml.document")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename*=UTF-8''%s`, urlEncode(name)))
	_, _ = w.Write(data)
}

func (s *Server) handleUploadTemplate(w http.ResponseWriter, r *http.Request) {
	if !s.requireRoles(w, r, "platform_admin") {
		return
	}
	u := platform.UserFrom(r.Context())
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		platform.WriteError(w, r, http.StatusBadRequest, "bad_request", "上传内容过大或格式错误")
		return
	}
	file, hdr, err := r.FormFile("file")
	if err != nil {
		platform.WriteError(w, r, http.StatusBadRequest, "bad_request", "缺少文件字段 file")
		return
	}
	defer file.Close()
	if !strings.HasSuffix(strings.ToLower(hdr.Filename), ".docx") {
		platform.WriteError(w, r, http.StatusBadRequest, "bad_request", "模板仅支持 .docx 文件")
		return
	}
	data, err := io.ReadAll(io.LimitReader(file, 20<<20))
	if err != nil || len(data) == 0 {
		platform.WriteError(w, r, http.StatusBadRequest, "bad_request", "读取模板文件失败")
		return
	}
	version := strings.TrimSpace(r.FormValue("version"))
	if version == "" {
		platform.WriteError(w, r, http.StatusBadRequest, "bad_request", "请填写模板版本号")
		return
	}
	if err := s.storage.Save("templates/appform.docx", strings.NewReader(string(data))); err != nil {
		s.fail(w, r, err)
		return
	}
	if err := s.settings.SetMany(r.Context(), map[string]any{"template.version": version}, u.ID); err != nil {
		s.fail(w, r, err)
		return
	}
	s.logAudit(r, "settings.template_updated", "settings", "template", map[string]any{"version": version, "size": len(data)})
	platform.WriteJSON(w, http.StatusOK, map[string]string{"version": version})
}

func readFileIfExists(p string) ([]byte, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, 20<<20))
}

func urlEncode(s string) string {
	var b strings.Builder
	for _, c := range []byte(s) {
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '.' || c == '_' {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

func (s *Server) handleListAudit(w http.ResponseWriter, r *http.Request) {
	if !s.requireRoles(w, r, "platform_admin", "auditor") {
		return
	}
	q := r.URL.Query()
	page, pageSize := platform.ParsePagination(r)
	f := audit.Filter{Action: q.Get("action"), TargetType: q.Get("targetType"), TargetID: q.Get("targetId"), Page: page, PageSize: pageSize}
	parseTime := func(v string, endOfDay bool) *time.Time {
		if v == "" {
			return nil
		}
		if t, err := time.Parse(time.RFC3339, v); err == nil {
			return &t
		}
		if t, err := time.ParseInLocation("2006-01-02", v, time.Local); err == nil {
			if endOfDay {
				t = t.Add(24*time.Hour - time.Second)
			}
			return &t
		}
		return nil
	}
	f.From = parseTime(q.Get("from"), false)
	f.To = parseTime(q.Get("to"), true)
	items, total, err := s.audit.List(r.Context(), f)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "page": map[string]int{"page": page, "pageSize": pageSize, "total": total}})
}

// handleStatic serves the embedded SPA. Unknown non-API paths fall back to index.html.
func (s *Server) handleStatic(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		platform.WriteError(w, r, http.StatusNotFound, "not_found", "接口不存在")
		return
	}
	if s.webFS == nil {
		http.Error(w, "frontend not built", http.StatusServiceUnavailable)
		return
	}
	clean := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if clean == "." || clean == "" {
		clean = "index.html"
	}
	data, err := fs.ReadFile(s.webFS, clean)
	if err != nil {
		// SPA fallback
		data, err = fs.ReadFile(s.webFS, "index.html")
		if err != nil {
			http.NotFound(w, r)
			return
		}
		clean = "index.html"
	}
	switch {
	case strings.HasSuffix(clean, ".js"):
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	case strings.HasSuffix(clean, ".css"):
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
	case strings.HasSuffix(clean, ".svg"):
		w.Header().Set("Content-Type", "image/svg+xml")
	case strings.HasSuffix(clean, ".html"):
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
	}
	_, _ = w.Write(data)
}
