package httpapi

import (
	"net/http"
	"strings"

	"github.com/AutoShapeBot/VibeAtrium/api"
	"github.com/AutoShapeBot/VibeAtrium/internal/manual"
	"github.com/AutoShapeBot/VibeAtrium/internal/platform"
)

func manualMeta(a manual.Article) map[string]any {
	return map[string]any{
		"slug":     a.Slug,
		"title":    a.Title,
		"summary":  a.Summary,
		"audience": a.Audience,
		"order":    a.Order,
		"tags":     a.Tags,
		"updated":  a.Updated,
		"url":      "/api/v1/manuals/" + a.Slug,
	}
}

// handleListManuals lists manuals readable by the current user's roles.
func (s *Server) handleListManuals(w http.ResponseWriter, r *http.Request) {
	u := platform.UserFrom(r.Context())
	items := s.manuals.Visible(u.Roles)
	out := make([]map[string]any, 0, len(items))
	for _, a := range items {
		out = append(out, manualMeta(a))
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"items": out})
}

// handleGetManual returns one manual as JSON, or raw markdown with ?format=markdown.
func (s *Server) handleGetManual(w http.ResponseWriter, r *http.Request) {
	u := platform.UserFrom(r.Context())
	a, ok := s.manuals.Get(r.PathValue("slug"))
	if !ok {
		platform.WriteError(w, r, http.StatusNotFound, "not_found", "手册不存在")
		return
	}
	if !manual.CanAccess(a, u.Roles) {
		platform.WriteError(w, r, http.StatusForbidden, "forbidden", "当前账号角色无权查看该手册")
		return
	}
	if strings.EqualFold(r.URL.Query().Get("format"), "markdown") {
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		w.Header().Set("Content-Disposition", `inline; filename="`+a.Slug+`.md"`)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(a.Body))
		return
	}
	dto := manualMeta(a)
	dto["markdown"] = a.Body
	dto["rawUrl"] = "/api/v1/manuals/" + a.Slug + "?format=markdown"
	platform.WriteJSON(w, http.StatusOK, dto)
}

// handleOpenAPISpec serves the embedded OpenAPI contract for authenticated clients / agents.
func (s *Server) handleOpenAPISpec(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
	w.Header().Set("Content-Disposition", `inline; filename="vibeatrium-openapi.yaml"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(api.OpenAPISpec)
}
