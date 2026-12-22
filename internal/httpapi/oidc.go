package httpapi

import (
	"html"
	"net/http"
	"net/url"
	"strings"

	"github.com/AutoShapeBot/VibeAtrium/internal/platform"
)

// handleOIDCLogin is the login bridge used by the OIDC provider: the authorize endpoint redirects
// the browser here with the auth request id; we make sure the user is authenticated on the platform,
// check visibility of the target application, then hand control back to the provider's callback.
func (s *Server) handleOIDCLogin(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if id == "" {
		s.renderOIDCError(w, r, http.StatusBadRequest, "缺少授权请求参数")
		return
	}
	req, err := s.idp.GetLoginRequest(r.Context(), id)
	if err != nil {
		s.renderOIDCError(w, r, http.StatusBadRequest, "授权请求不存在或已过期，请回到看板重新进入该应用")
		return
	}
	u := platform.UserFrom(r.Context())
	if u == nil {
		if hasPrompt(req.Prompt, "none") {
			s.renderOIDCError(w, r, http.StatusUnauthorized, "需要先登录平台账号后才能进入该应用")
			return
		}
		next := r.URL.RequestURI()
		http.Redirect(w, r, "/login?next="+url.QueryEscape(next), http.StatusFound)
		return
	}
	callback, lr, err := s.idp.CompleteLogin(r.Context(), id, u)
	if err != nil {
		status := http.StatusForbidden
		msg := "暂时无法进入该应用"
		if pe, ok := platform.AsError(err); ok {
			status = pe.Status
			msg = pe.Message
		}
		s.logAudit(r, "oidc.authorize_denied", "application", req.AppID, map[string]any{
			"clientId": req.ClientID, "appName": req.AppName, "reason": msg,
		})
		s.renderOIDCError(w, r, status, msg)
		return
	}
	s.logAudit(r, "oidc.authorize", "application", lr.AppID, map[string]any{
		"clientId": lr.ClientID, "appName": lr.AppName,
	})
	http.Redirect(w, r, callback, http.StatusFound)
}

func hasPrompt(prompts []string, want string) bool {
	for _, p := range prompts {
		if p == want {
			return true
		}
	}
	return false
}

// renderOIDCError writes a minimal self-contained HTML error page (no external assets; works offline).
func (s *Server) renderOIDCError(w http.ResponseWriter, r *http.Request, status int, msg string) {
	site := s.settings.GetString(r.Context(), "site.name")
	if site == "" {
		site = "VibeAtrium"
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(`<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>无法进入应用 · ` +
		html.EscapeString(site) + `</title><style>body{margin:0;min-height:100vh;display:flex;align-items:center;justify-content:center;background:#f4f6fa;font-family:-apple-system,"Segoe UI","Microsoft YaHei",sans-serif;color:#1f2937}main{max-width:440px;padding:32px;background:#fff;border-radius:12px;box-shadow:0 6px 24px rgba(15,23,42,.08);text-align:center}h1{font-size:18px;margin:0 0 12px}p{margin:0 0 20px;line-height:1.7;color:#4b5563;font-size:14px}a{display:inline-block;padding:9px 20px;border-radius:8px;background:#2563eb;color:#fff;text-decoration:none;font-size:14px}</style></head><body><main><h1>无法进入应用</h1><p>` +
		html.EscapeString(msg) + `</p><a href="/">返回看板</a></main></body></html>`))
}
