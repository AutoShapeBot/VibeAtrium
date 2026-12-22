package httpapi

import (
	"errors"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/AutoShapeBot/VibeAtrium/internal/catalog"
	"github.com/AutoShapeBot/VibeAtrium/internal/platform"
)

func (s *Server) handleCreateApp(w http.ResponseWriter, r *http.Request) {
	u := platform.UserFrom(r.Context())
	var in catalog.AppInput
	if err := platform.DecodeJSON(r, &in); err != nil {
		platform.WriteError(w, r, http.StatusBadRequest, "bad_request", "请求格式错误")
		return
	}
	app, err := s.catalog.CreateApp(r.Context(), u, in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	platform.WriteJSON(w, http.StatusCreated, app)
}

func (s *Server) handleListApps(w http.ResponseWriter, r *http.Request) {
	u := platform.UserFrom(r.Context())
	q := r.URL.Query()
	page, pageSize := platform.ParsePagination(r)
	f := catalog.AppFilter{
		Status:   q.Get("status"),
		AuthMode: q.Get("authMode"),
		Q:        q.Get("q"),
		Page:     page,
		PageSize: pageSize,
	}
	mine := q.Get("mine") == "1" || q.Get("mine") == "true"
	if !u.IsAdmin() || mine {
		f.OwnerID = u.ID
	}
	apps, total, err := s.catalog.ListApps(r.Context(), f)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"items": apps, "page": map[string]int{"page": page, "pageSize": pageSize, "total": total}})
}

func (s *Server) handleGetApp(w http.ResponseWriter, r *http.Request) {
	app, err := s.catalog.GetApp(r.Context(), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !s.appReadable(app, r) {
		platform.WriteError(w, r, http.StatusNotFound, "not_found", "应用不存在")
		return
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"app": app})
}

func (s *Server) handleUpdateApp(w http.ResponseWriter, r *http.Request) {
	u := platform.UserFrom(r.Context())
	var in catalog.AppUpdate
	if err := platform.DecodeJSON(r, &in); err != nil {
		platform.WriteError(w, r, http.StatusBadRequest, "bad_request", "请求格式错误")
		return
	}
	app, err := s.catalog.UpdateApp(r.Context(), u, r.PathValue("id"), in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, app)
}

func (s *Server) handleSubmitApp(w http.ResponseWriter, r *http.Request) {
	u := platform.UserFrom(r.Context())
	var in catalog.SubmitInput
	if err := platform.DecodeJSON(r, &in); err != nil {
		platform.WriteError(w, r, http.StatusBadRequest, "bad_request", "请求格式错误")
		return
	}
	review, err := s.catalog.SubmitApp(r.Context(), u, r.PathValue("id"), in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, review)
}

func (s *Server) handleUploadAttachment(w http.ResponseWriter, r *http.Request) {
	u := platform.UserFrom(r.Context())
	appID := r.PathValue("id")
	maxUpload := int64(s.settings.GetInt(r.Context(), "attachment.max_size_mb")) << 20
	if maxUpload <= 0 {
		maxUpload = 10 << 20
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxUpload+1<<20)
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
	att, err := s.catalog.UploadAttachment(r.Context(), u, appID, hdr.Filename, hdr.Size, file)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	platform.WriteJSON(w, http.StatusCreated, att)
}

func (s *Server) handleListAttachments(w http.ResponseWriter, r *http.Request) {
	app, err := s.catalog.GetApp(r.Context(), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !s.appReadable(app, r) {
		platform.WriteError(w, r, http.StatusNotFound, "not_found", "应用不存在")
		return
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"items": s.catalog.ListAttachments(r.Context(), app.ID)})
}

func (s *Server) handleDeleteAttachment(w http.ResponseWriter, r *http.Request) {
	u := platform.UserFrom(r.Context())
	if err := s.catalog.DeleteAttachment(r.Context(), u, r.PathValue("id"), r.PathValue("aid")); err != nil {
		s.fail(w, r, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleDownloadAttachment(w http.ResponseWriter, r *http.Request) {
	att, err := s.catalog.GetAttachment(r.Context(), r.PathValue("aid"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	app, err := s.catalog.GetApp(r.Context(), att.AppID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !s.appReadable(app, r) {
		platform.WriteError(w, r, http.StatusNotFound, "not_found", "附件不存在")
		return
	}
	p, err := s.storage.Path(att.StorageKey)
	if err != nil {
		platform.WriteError(w, r, http.StatusNotFound, "not_found", "附件文件不存在")
		return
	}
	if _, err := os.Stat(p); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			platform.WriteError(w, r, http.StatusNotFound, "not_found", "附件文件不存在")
			return
		}
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", att.Mime)
	w.Header().Set("Content-Disposition", `inline; filename="attachment`+strings.ToLower(att.Mime[strings.LastIndex(att.Mime, "/")+1:])+`"`)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeFile(w, r, p)
}

func (s *Server) handleGetCredentials(w http.ResponseWriter, r *http.Request) {
	app, err := s.catalog.GetApp(r.Context(), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !s.appReadable(app, r) {
		platform.WriteError(w, r, http.StatusNotFound, "not_found", "应用不存在")
		return
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"clientId": app.ClientID, "redirectUris": app.RedirectURIs, "hasClient": app.ClientID != ""})
}

func (s *Server) handleResetCredentials(w http.ResponseWriter, r *http.Request) {
	u := platform.UserFrom(r.Context())
	clientID, secret, err := s.catalog.ResetCredentials(r.Context(), u, r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, map[string]string{"clientId": clientID, "clientSecret": secret})
}

func (s *Server) handleUpdateCallbacks(w http.ResponseWriter, r *http.Request) {
	u := platform.UserFrom(r.Context())
	var in struct {
		RedirectURIs []string `json:"redirectUris"`
		LogoutURIs   []string `json:"logoutUris"`
	}
	if err := platform.DecodeJSON(r, &in); err != nil {
		platform.WriteError(w, r, http.StatusBadRequest, "bad_request", "请求格式错误")
		return
	}
	if err := s.catalog.UpdateClientCallbacks(r.Context(), u, r.PathValue("id"), in.RedirectURIs, in.LogoutURIs); err != nil {
		s.fail(w, r, err)
		return
	}
	s.logAudit(r, "app.callbacks_updated", "application", r.PathValue("id"), nil)
	platform.WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

var _ = io.Discard
