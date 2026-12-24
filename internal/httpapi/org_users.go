package httpapi

import (
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/AutoShapeBot/VibeAtrium/internal/identity"
	"github.com/AutoShapeBot/VibeAtrium/internal/platform"
)

func (s *Server) handleListRoles(w http.ResponseWriter, r *http.Request) {
	roles, err := s.identity.ListRoles(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"items": roles})
}

func (s *Server) handleListDepartments(w http.ResponseWriter, r *http.Request) {
	list, err := s.identity.ListDepartments(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"items": list})
}

func (s *Server) handleCreateDepartment(w http.ResponseWriter, r *http.Request) {
	if !s.requireRoles(w, r, "platform_admin") {
		return
	}
	var in identity.DepartmentInput
	if err := platform.DecodeJSON(r, &in); err != nil {
		platform.WriteError(w, r, http.StatusBadRequest, "bad_request", "请求格式错误")
		return
	}
	d, err := s.identity.CreateDepartment(r.Context(), in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.logAudit(r, "department.created", "department", d.ID, map[string]any{"name": d.Name})
	platform.WriteJSON(w, http.StatusCreated, d)
}

func (s *Server) handleUpdateDepartment(w http.ResponseWriter, r *http.Request) {
	if !s.requireRoles(w, r, "platform_admin") {
		return
	}
	var in identity.DepartmentInput
	if err := platform.DecodeJSON(r, &in); err != nil {
		platform.WriteError(w, r, http.StatusBadRequest, "bad_request", "请求格式错误")
		return
	}
	d, err := s.identity.UpdateDepartment(r.Context(), r.PathValue("id"), in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.logAudit(r, "department.updated", "department", d.ID, map[string]any{
		"name": d.Name, "code": d.Code, "sort": d.Sort, "status": d.Status, "parentId": d.ParentID,
	})
	platform.WriteJSON(w, http.StatusOK, d)
}

func (s *Server) handleDeleteDepartment(w http.ResponseWriter, r *http.Request) {
	if !s.requireRoles(w, r, "platform_admin") {
		return
	}
	id := r.PathValue("id")
	d, err := s.identity.GetDepartment(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if err := s.identity.DeleteDepartment(r.Context(), id); err != nil {
		s.fail(w, r, err)
		return
	}
	s.logAudit(r, "department.deleted", "department", id, map[string]any{"name": d.Name, "code": d.Code})
	platform.WriteJSON(w, http.StatusOK, map[string]any{"ok": true, "id": id})
}

func (s *Server) handleListClassGroups(w http.ResponseWriter, r *http.Request) {
	list, err := s.identity.ListClassGroups(r.Context(), r.URL.Query().Get("collegeDeptId"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"items": list})
}

func (s *Server) handleCreateClassGroup(w http.ResponseWriter, r *http.Request) {
	if !s.requireRoles(w, r, "platform_admin") {
		return
	}
	var in identity.ClassGroupInput
	if err := platform.DecodeJSON(r, &in); err != nil {
		platform.WriteError(w, r, http.StatusBadRequest, "bad_request", "请求格式错误")
		return
	}
	c, err := s.identity.CreateClassGroup(r.Context(), in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.logAudit(r, "class_group.created", "class_group", c.ID, map[string]any{"name": c.Name})
	platform.WriteJSON(w, http.StatusCreated, c)
}

func (s *Server) handleUpdateClassGroup(w http.ResponseWriter, r *http.Request) {
	if !s.requireRoles(w, r, "platform_admin") {
		return
	}
	var in identity.ClassGroupInput
	if err := platform.DecodeJSON(r, &in); err != nil {
		platform.WriteError(w, r, http.StatusBadRequest, "bad_request", "请求格式错误")
		return
	}
	c, err := s.identity.UpdateClassGroup(r.Context(), r.PathValue("id"), in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.logAudit(r, "class_group.updated", "class_group", c.ID, map[string]any{
		"collegeDeptId": c.CollegeDeptID, "grade": c.Grade, "major": c.Major, "name": c.Name, "educationLevel": c.EducationLevel,
	})
	platform.WriteJSON(w, http.StatusOK, c)
}

func (s *Server) handleDeleteClassGroup(w http.ResponseWriter, r *http.Request) {
	if !s.requireRoles(w, r, "platform_admin") {
		return
	}
	id := r.PathValue("id")
	c, err := s.identity.GetClassGroup(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if err := s.identity.DeleteClassGroup(r.Context(), id); err != nil {
		s.fail(w, r, err)
		return
	}
	s.logAudit(r, "class_group.deleted", "class_group", id, map[string]any{
		"collegeDeptId": c.CollegeDeptID, "grade": c.Grade, "major": c.Major, "name": c.Name,
	})
	platform.WriteJSON(w, http.StatusOK, map[string]any{"ok": true, "id": id})
}

func (s *Server) handleListUsers(w http.ResponseWriter, r *http.Request) {
	if !s.requireRoles(w, r, "platform_admin", "auditor") {
		return
	}
	q := r.URL.Query()
	page, pageSize := platform.ParsePagination(r)
	items, total, err := s.identity.ListUsers(r.Context(), identity.UserFilter{
		Q: q.Get("q"), DeptID: q.Get("deptId"), ClassID: q.Get("classId"),
		IdentityType: q.Get("identityType"), Status: q.Get("status"), Page: page, PageSize: pageSize,
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "page": map[string]int{"page": page, "pageSize": pageSize, "total": total}})
}

func (s *Server) handleCreateUser(w http.ResponseWriter, r *http.Request) {
	if !s.requireRoles(w, r, "platform_admin") {
		return
	}
	var in identity.UserInput
	if err := platform.DecodeJSON(r, &in); err != nil {
		platform.WriteError(w, r, http.StatusBadRequest, "bad_request", "请求格式错误")
		return
	}
	u, err := s.identity.CreateUser(r.Context(), in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.logAudit(r, "user.created", "user", u.ID, map[string]any{"username": u.Username, "identityType": u.IdentityType})
	platform.WriteJSON(w, http.StatusCreated, u)
}

func (s *Server) handleUpdateUser(w http.ResponseWriter, r *http.Request) {
	if !s.requireRoles(w, r, "platform_admin") {
		return
	}
	var in identity.UserUpdate
	if err := platform.DecodeJSON(r, &in); err != nil {
		platform.WriteError(w, r, http.StatusBadRequest, "bad_request", "请求格式错误")
		return
	}
	u, err := s.identity.UpdateUser(r.Context(), r.PathValue("id"), in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.logAudit(r, "user.updated", "user", u.ID, map[string]any{"username": u.Username})
	platform.WriteJSON(w, http.StatusOK, u)
}

func (s *Server) handleSetUserStatus(w http.ResponseWriter, r *http.Request) {
	if !s.requireRoles(w, r, "platform_admin") {
		return
	}
	actor := platform.UserFrom(r.Context())
	id := r.PathValue("id")
	if actor.ID == id {
		platform.WriteError(w, r, http.StatusConflict, "conflict", "不能禁用当前登录的自己")
		return
	}
	var in struct {
		Status string `json:"status"`
	}
	if err := platform.DecodeJSON(r, &in); err != nil {
		platform.WriteError(w, r, http.StatusBadRequest, "bad_request", "请求格式错误")
		return
	}
	if err := s.identity.SetUserStatus(r.Context(), id, in.Status); err != nil {
		s.fail(w, r, err)
		return
	}
	if in.Status != "active" {
		if err := s.idp.RevokeUserTokens(r.Context(), id); err != nil {
			slog.Warn("revoke oidc tokens failed", "err", err, "user", id)
		}
	}
	s.logAudit(r, "user.status_changed", "user", id, map[string]any{"status": in.Status})
	u, err := s.identity.GetUser(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, u)
}

func (s *Server) handleResetPassword(w http.ResponseWriter, r *http.Request) {
	if !s.requireRoles(w, r, "platform_admin") {
		return
	}
	var in struct {
		Password string `json:"password"`
	}
	if err := platform.DecodeJSON(r, &in); err != nil {
		platform.WriteError(w, r, http.StatusBadRequest, "bad_request", "请求格式错误")
		return
	}
	if err := s.identity.ResetPassword(r.Context(), r.PathValue("id"), in.Password); err != nil {
		s.fail(w, r, err)
		return
	}
	s.logAudit(r, "user.password_reset", "user", r.PathValue("id"), nil)
	platform.WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleSetRoles(w http.ResponseWriter, r *http.Request) {
	if !s.requireRoles(w, r, "platform_admin") {
		return
	}
	actor := platform.UserFrom(r.Context())
	id := r.PathValue("id")
	var in struct {
		Roles []string `json:"roles"`
	}
	if err := platform.DecodeJSON(r, &in); err != nil {
		platform.WriteError(w, r, http.StatusBadRequest, "bad_request", "请求格式错误")
		return
	}
	if id == actor.ID {
		hasAdmin := false
		for _, role := range in.Roles {
			if role == "platform_admin" {
				hasAdmin = true
			}
		}
		if !hasAdmin {
			platform.WriteError(w, r, http.StatusConflict, "conflict", "不能移除自己的管理员角色")
			return
		}
	}
	if err := s.identity.SetRoles(r.Context(), id, in.Roles); err != nil {
		s.fail(w, r, err)
		return
	}
	s.logAudit(r, "user.roles_updated", "user", id, map[string]any{"roles": in.Roles})
	u, err := s.identity.GetUser(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, u)
}

func (s *Server) handleImportUsers(w http.ResponseWriter, r *http.Request) {
	if !s.requireRoles(w, r, "platform_admin") {
		return
	}
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		r.Body = http.MaxBytesReader(w, r.Body, identity.MaxImportBytes+1<<20)
		if err := r.ParseMultipartForm(identity.MaxImportBytes + 1<<20); err != nil {
			platform.WriteError(w, r, http.StatusBadRequest, "bad_request", "上传内容过大或格式错误")
			return
		}
		file, hdr, err := r.FormFile("file")
		if err != nil {
			platform.WriteError(w, r, http.StatusBadRequest, "bad_request", "缺少文件字段 file")
			return
		}
		defer file.Close()
		res, err := s.identity.ImportUsers(r.Context(), hdr.Filename, file)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		s.logAudit(r, "users.imported", "user", "", map[string]any{"total": res.Total, "created": res.Created, "failed": len(res.Failed), "file": hdr.Filename})
		platform.WriteJSON(w, http.StatusOK, res)
		return
	}
	res, err := s.identity.ImportUsers(r.Context(), "upload.csv", r.Body)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.logAudit(r, "users.imported", "user", "", map[string]any{"total": res.Total, "created": res.Created, "failed": len(res.Failed)})
	platform.WriteJSON(w, http.StatusOK, res)
}

func (s *Server) handleImportTemplate(w http.ResponseWriter, r *http.Request) {
	if !s.requireRoles(w, r, "platform_admin") {
		return
	}
	kind := r.URL.Query().Get("type")
	content := identity.StaffImportTemplate
	if kind == "student" {
		content = identity.StudentImportTemplate
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="template-%s.csv"`, kind))
	_, _ = w.Write([]byte("\ufeff" + content))
}
