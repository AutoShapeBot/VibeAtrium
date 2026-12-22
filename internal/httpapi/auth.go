package httpapi

import (
	"net/http"
	"strings"

	"github.com/AutoShapeBot/VibeAtrium/internal/platform"
)

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := platform.DecodeJSON(r, &in); err != nil {
		platform.WriteError(w, r, http.StatusBadRequest, "bad_request", "请求格式错误")
		return
	}
	in.Username = strings.TrimSpace(in.Username)
	u, err := s.identity.VerifyLogin(r.Context(), in.Username, in.Password, clientIP(r))
	if err != nil {
		_ = s.audit.Log(r.Context(), auditEntry("login.failed", "user", "", map[string]any{"username": in.Username}, r))
		s.fail(w, r, err)
		return
	}
	sid, err := s.identity.CreateSession(r.Context(), u.ID, clientIP(r), r.UserAgent())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.setSessionCookie(w, sid)
	_ = s.audit.Log(r.Context(), auditEntryWithActor("login.succeeded", "user", u.ID, u.ID, map[string]any{"username": u.Username}, r))
	platform.WriteJSON(w, http.StatusOK, u)
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil && c.Value != "" {
		if sid, ok := s.verifySessionValue(c.Value); ok {
			_ = s.identity.DeleteSession(r.Context(), sid)
		}
	}
	if u := platform.UserFrom(r.Context()); u != nil {
		s.logAudit(r, "logout", "user", u.ID, nil)
	}
	s.clearSessionCookie(w)
	platform.WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	u := platform.UserFrom(r.Context())
	user, err := s.identity.GetUser(r.Context(), u.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"user": user, "roles": u.Roles, "isAdmin": u.IsAdmin(), "isAuditor": u.HasRole("auditor")})
}
