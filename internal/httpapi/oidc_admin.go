package httpapi

import (
	"net/http"
	"time"

	"github.com/AutoShapeBot/VibeAtrium/internal/platform"
)

// OIDC signing key management (rotation / pruning). Protocol details stay in internal/idp.

func (s *Server) handleListOIDCKeys(w http.ResponseWriter, r *http.Request) {
	if !s.requireRoles(w, r, "platform_admin", "auditor") {
		return
	}
	keys, err := s.idp.ListSigningKeys(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"items": keys, "jwksUri": s.idp.Issuer() + "/oauth2/keys"})
}

func (s *Server) handleRotateOIDCKey(w http.ResponseWriter, r *http.Request) {
	if !s.requireRoles(w, r, "platform_admin") {
		return
	}
	kid, err := s.idp.RotateSigningKey(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.logAudit(r, "oidc.signing_key_rotated", "oidc_key", kid, map[string]any{"kid": kid})
	keys, err := s.idp.ListSigningKeys(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"kid": kid, "items": keys})
}

func (s *Server) handlePruneOIDCKeys(w http.ResponseWriter, r *http.Request) {
	if !s.requireRoles(w, r, "platform_admin") {
		return
	}
	var in struct {
		GraceDays int `json:"graceDays"`
	}
	if err := platform.DecodeJSON(r, &in); err != nil {
		platform.WriteError(w, r, http.StatusBadRequest, "bad_request", "请求格式错误")
		return
	}
	if in.GraceDays < 0 || in.GraceDays > 3650 {
		platform.WriteError(w, r, http.StatusBadRequest, "bad_request", "宽限天数需在 0-3650 之间")
		return
	}
	removed, err := s.idp.PruneSigningKeys(r.Context(), time.Duration(in.GraceDays)*24*time.Hour)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.logAudit(r, "oidc.signing_keys_pruned", "oidc_key", "", map[string]any{"graceDays": in.GraceDays, "removed": removed})
	keys, err := s.idp.ListSigningKeys(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"removed": removed, "items": keys})
}
