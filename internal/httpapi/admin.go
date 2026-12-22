package httpapi

import (
	"net/http"
	"strconv"

	"github.com/AutoShapeBot/VibeAtrium/internal/catalog"
	"github.com/AutoShapeBot/VibeAtrium/internal/platform"
)

func (s *Server) requireRoles(w http.ResponseWriter, r *http.Request, roles ...string) bool {
	u := platform.UserFrom(r.Context())
	if u == nil {
		platform.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "请先登录")
		return false
	}
	for _, role := range roles {
		if u.HasRole(role) {
			return true
		}
	}
	platform.WriteError(w, r, http.StatusForbidden, "forbidden", "没有权限执行该操作")
	return false
}

func (s *Server) handleListReviews(w http.ResponseWriter, r *http.Request) {
	if !s.requireRoles(w, r, "platform_admin", "auditor") {
		return
	}
	page, pageSize := platform.ParsePagination(r)
	f := catalog.ReviewFilter{
		Status:   r.URL.Query().Get("status"),
		AppID:    r.URL.Query().Get("appId"),
		Page:     page,
		PageSize: pageSize,
	}
	items, total, err := s.catalog.ListReviews(r.Context(), f)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "page": map[string]int{"page": page, "pageSize": pageSize, "total": total}})
}

func (s *Server) handleGetReview(w http.ResponseWriter, r *http.Request) {
	if !s.requireRoles(w, r, "platform_admin", "auditor") {
		return
	}
	rv, err := s.catalog.GetReview(r.Context(), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, rv)
}

func (s *Server) handleDecision(w http.ResponseWriter, r *http.Request) {
	u := platform.UserFrom(r.Context())
	if !u.IsAdmin() {
		platform.WriteError(w, r, http.StatusForbidden, "forbidden", "只有平台管理员可以审核")
		return
	}
	var in catalog.DecisionInput
	if err := platform.DecodeJSON(r, &in); err != nil {
		platform.WriteError(w, r, http.StatusBadRequest, "bad_request", "请求格式错误")
		return
	}
	res, err := s.catalog.DecideReview(r.Context(), u, r.PathValue("id"), in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, res)
}

func (s *Server) handleAdminListApps(w http.ResponseWriter, r *http.Request) {
	if !s.requireRoles(w, r, "platform_admin", "auditor") {
		return
	}
	q := r.URL.Query()
	page, pageSize := platform.ParsePagination(r)
	f := catalog.AppFilter{
		Status:   q.Get("status"),
		AuthMode: q.Get("authMode"),
		Q:        q.Get("q"),
		Page:     page,
		PageSize: pageSize,
	}
	if d, err := strconv.Atoi(q.Get("expiringDays")); err == nil && d > 0 {
		f.ExpiringDay = d
	}
	apps, total, err := s.catalog.ListApps(r.Context(), f)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"items": apps, "page": map[string]int{"page": page, "pageSize": pageSize, "total": total}})
}

func (s *Server) handleExpiring(w http.ResponseWriter, r *http.Request) {
	if !s.requireRoles(w, r, "platform_admin", "auditor") {
		return
	}
	days, _ := strconv.Atoi(r.URL.Query().Get("days"))
	if days <= 0 {
		days = 14
	}
	items, err := s.catalog.ListExpiring(r.Context(), days)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleSetAppStatus(w http.ResponseWriter, r *http.Request) {
	u := platform.UserFrom(r.Context())
	if !u.IsAdmin() {
		platform.WriteError(w, r, http.StatusForbidden, "forbidden", "只有平台管理员可以变更应用状态")
		return
	}
	var in struct {
		Status string `json:"status"`
		Reason string `json:"reason"`
	}
	if err := platform.DecodeJSON(r, &in); err != nil {
		platform.WriteError(w, r, http.StatusBadRequest, "bad_request", "请求格式错误")
		return
	}
	if err := s.catalog.SetStatus(r.Context(), u, r.PathValue("id"), in.Status, in.Reason); err != nil {
		s.fail(w, r, err)
		return
	}
	app, err := s.catalog.GetApp(r.Context(), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, app)
}

func (s *Server) handleListGrants(w http.ResponseWriter, r *http.Request) {
	if !s.requireRoles(w, r, "platform_admin", "auditor") {
		return
	}
	grants, err := s.catalog.ListGrants(r.Context(), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"items": grants})
}

func (s *Server) handleReplaceGrants(w http.ResponseWriter, r *http.Request) {
	u := platform.UserFrom(r.Context())
	if !u.IsAdmin() {
		platform.WriteError(w, r, http.StatusForbidden, "forbidden", "只有平台管理员可以调整可见范围")
		return
	}
	var in struct {
		Grants []catalog.GrantInput `json:"grants"`
	}
	if err := platform.DecodeJSON(r, &in); err != nil {
		platform.WriteError(w, r, http.StatusBadRequest, "bad_request", "请求格式错误")
		return
	}
	if err := s.catalog.ReplaceGrants(r.Context(), u, r.PathValue("id"), in.Grants); err != nil {
		s.fail(w, r, err)
		return
	}
	grants, err := s.catalog.ListGrants(r.Context(), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"items": grants})
}
