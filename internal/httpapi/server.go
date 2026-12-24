package httpapi

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AutoShapeBot/VibeAtrium/internal/access"
	"github.com/AutoShapeBot/VibeAtrium/internal/analytics"
	"github.com/AutoShapeBot/VibeAtrium/internal/audit"
	"github.com/AutoShapeBot/VibeAtrium/internal/catalog"
	"github.com/AutoShapeBot/VibeAtrium/internal/identity"
	"github.com/AutoShapeBot/VibeAtrium/internal/idp"
	"github.com/AutoShapeBot/VibeAtrium/internal/manual"
	"github.com/AutoShapeBot/VibeAtrium/internal/platform"
	"github.com/AutoShapeBot/VibeAtrium/internal/portal"
	"github.com/AutoShapeBot/VibeAtrium/internal/settings"
)

const (
	sessionCookie = "va_session"
	csrfCookie    = "va_csrf"
	csrfHeader    = "X-CSRF-Token"
)

type Server struct {
	cfg       platform.Config
	pool      *pgxpool.Pool
	storage   *platform.LocalStorage
	identity  *identity.Service
	idp       *idp.Service
	catalog   *catalog.Service
	access    *access.Service
	portal    *portal.Service
	analytics *analytics.Service
	audit     *audit.Service
	settings  *settings.Service
	manuals   *manual.Library
	mux       *http.ServeMux
	webFS     fs.FS
}

func New(ctx context.Context, cfg platform.Config, pool *pgxpool.Pool, storage *platform.LocalStorage, webFS fs.FS) (*Server, error) {
	s := &Server{
		cfg:       cfg,
		pool:      pool,
		storage:   storage,
		identity:  identity.New(pool),
		audit:     audit.New(pool),
		settings:  settings.New(pool),
		analytics: analytics.New(pool),
		access:    access.New(pool),
		webFS:     webFS,
	}
	s.catalog = catalog.New(pool, storage, s.settings, s.audit)
	s.portal = portal.New(s.catalog, s.access, s.analytics)
	idpSvc, err := idp.New(ctx, cfg, pool, s.catalog, s.access, s.identity)
	if err != nil {
		return nil, err
	}
	s.idp = idpSvc
	manuals, err := manual.New()
	if err != nil {
		return nil, err
	}
	s.manuals = manuals
	s.mux = http.NewServeMux()
	s.routes()
	return s, nil
}

func (s *Server) Handler() http.Handler {
	var h http.Handler = s.mux
	h = s.sessionMiddleware(h)
	h = platform.Logging(h)
	h = platform.WithMiddleware(h)
	return h
}

func (s *Server) routes() {
	m := s.mux

	// public
	m.HandleFunc("GET /healthz", s.handleHealth)
	m.HandleFunc("GET /readyz", s.handleHealth)
	m.HandleFunc("GET /api/v1/public/site", s.handlePublicSite)
	m.HandleFunc("POST /api/v1/auth/login", s.handleLogin)
	m.HandleFunc("POST /api/v1/auth/logout", s.handleLogout)
	m.HandleFunc("GET /api/v1/me", s.handleMe)

	// portal
	m.HandleFunc("GET /api/v1/portal/apps", s.handleBoard)
	m.HandleFunc("GET /api/v1/portal/apps/{id}", s.handlePortalApp)
	m.HandleFunc("GET /api/v1/portal/apps/{id}/launch", s.handleLaunch)

	// applications (owner)
	m.HandleFunc("POST /api/v1/apps", s.handleCreateApp)
	m.HandleFunc("GET /api/v1/apps", s.handleListApps)
	m.HandleFunc("GET /api/v1/apps/{id}", s.handleGetApp)
	m.HandleFunc("PATCH /api/v1/apps/{id}", s.handleUpdateApp)
	m.HandleFunc("POST /api/v1/apps/{id}/submit", s.handleSubmitApp)
	m.HandleFunc("POST /api/v1/apps/{id}/attachments", s.handleUploadAttachment)
	m.HandleFunc("GET /api/v1/apps/{id}/attachments", s.handleListAttachments)
	m.HandleFunc("DELETE /api/v1/apps/{id}/attachments/{aid}", s.handleDeleteAttachment)
	m.HandleFunc("GET /api/v1/attachments/{aid}/download", s.handleDownloadAttachment)
	m.HandleFunc("GET /api/v1/apps/{id}/credentials", s.handleGetCredentials)
	m.HandleFunc("POST /api/v1/apps/{id}/credentials/reset", s.handleResetCredentials)
	m.HandleFunc("PUT /api/v1/apps/{id}/callbacks", s.handleUpdateCallbacks)

	// admin reviews & apps
	m.HandleFunc("GET /api/v1/admin/reviews", s.handleListReviews)
	m.HandleFunc("GET /api/v1/admin/reviews/{id}", s.handleGetReview)
	m.HandleFunc("POST /api/v1/admin/reviews/{id}/decision", s.handleDecision)
	m.HandleFunc("GET /api/v1/admin/apps", s.handleAdminListApps)
	m.HandleFunc("POST /api/v1/admin/apps/{id}/status", s.handleSetAppStatus)
	m.HandleFunc("GET /api/v1/admin/apps/{id}/grants", s.handleListGrants)
	m.HandleFunc("PUT /api/v1/admin/apps/{id}/grants", s.handleReplaceGrants)
	m.HandleFunc("GET /api/v1/admin/expiring", s.handleExpiring)

	// identity / org
	m.HandleFunc("GET /api/v1/roles", s.handleListRoles)
	m.HandleFunc("GET /api/v1/departments", s.handleListDepartments)
	m.HandleFunc("POST /api/v1/departments", s.handleCreateDepartment)
	m.HandleFunc("PATCH /api/v1/departments/{id}", s.handleUpdateDepartment)
	m.HandleFunc("DELETE /api/v1/departments/{id}", s.handleDeleteDepartment)
	m.HandleFunc("GET /api/v1/class-groups", s.handleListClassGroups)
	m.HandleFunc("POST /api/v1/class-groups", s.handleCreateClassGroup)
	m.HandleFunc("PATCH /api/v1/class-groups/{id}", s.handleUpdateClassGroup)
	m.HandleFunc("DELETE /api/v1/class-groups/{id}", s.handleDeleteClassGroup)
	m.HandleFunc("GET /api/v1/users", s.handleListUsers)
	m.HandleFunc("POST /api/v1/users", s.handleCreateUser)
	m.HandleFunc("POST /api/v1/users/import", s.handleImportUsers)
	m.HandleFunc("GET /api/v1/users/import-template", s.handleImportTemplate)
	m.HandleFunc("PATCH /api/v1/users/{id}", s.handleUpdateUser)
	m.HandleFunc("POST /api/v1/users/{id}/status", s.handleSetUserStatus)
	m.HandleFunc("POST /api/v1/users/{id}/password", s.handleResetPassword)
	m.HandleFunc("PUT /api/v1/users/{id}/roles", s.handleSetRoles)

	// settings
	m.HandleFunc("GET /api/v1/settings", s.handleGetSettings)
	m.HandleFunc("PATCH /api/v1/settings", s.handlePatchSettings)
	m.HandleFunc("GET /api/v1/settings/template", s.handleDownloadTemplate)
	m.HandleFunc("POST /api/v1/settings/template", s.handleUploadTemplate)

	// audit
	m.HandleFunc("GET /api/v1/audit-logs", s.handleListAudit)

	// manuals & machine-readable contract (authenticated; filtered by role)
	m.HandleFunc("GET /api/v1/manuals", s.handleListManuals)
	m.HandleFunc("GET /api/v1/manuals/{slug}", s.handleGetManual)
	m.HandleFunc("GET /api/v1/openapi.yaml", s.handleOpenAPISpec)

	// OIDC signing key management
	m.HandleFunc("GET /api/v1/admin/oidc/keys", s.handleListOIDCKeys)
	m.HandleFunc("POST /api/v1/admin/oidc/keys/rotate", s.handleRotateOIDCKey)
	m.HandleFunc("POST /api/v1/admin/oidc/keys/prune", s.handlePruneOIDCKeys)

	// OAuth2 / OIDC provider (thin IdP)
	m.HandleFunc("GET /.well-known/openid-configuration", s.idp.Handler().ServeHTTP)
	m.HandleFunc("GET /oauth2/login", s.handleOIDCLogin)
	m.Handle("/oauth2/", s.idp.Handler())

	// SPA static (must be last)
	m.HandleFunc("/", s.handleStatic)
}

// ---- middleware ----

func (s *Server) sessionMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// ensure CSRF cookie exists
		if c, err := r.Cookie(csrfCookie); err != nil || c.Value == "" {
			tok := randomHex(16)
			http.SetCookie(w, &http.Cookie{Name: csrfCookie, Value: tok, Path: "/", SameSite: http.SameSiteLaxMode, Secure: s.secureCookies(), MaxAge: 7 * 86400})
			r.AddCookie(&http.Cookie{Name: csrfCookie, Value: tok})
		}
		if c, err := r.Cookie(sessionCookie); err == nil && c.Value != "" {
			if sid, ok := s.verifySessionValue(c.Value); ok {
				if u, err := s.identity.UserBySession(r.Context(), sid); err == nil {
					au := &platform.AuthUser{ID: u.ID, Username: u.Username, DisplayName: u.DisplayName, IdentityType: u.IdentityType, DeptID: u.DeptID, Roles: u.Roles}
					r = r.WithContext(platform.WithUser(r.Context(), au))
				}
			}
		}
		path := r.URL.Path
		if strings.HasPrefix(path, "/api/v1/") {
			if platform.UserFrom(r.Context()) == nil && path != "/api/v1/auth/login" && path != "/api/v1/public/site" {
				platform.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "请先登录")
				return
			}
			if r.Method == http.MethodPost || r.Method == http.MethodPut || r.Method == http.MethodPatch || r.Method == http.MethodDelete {
				cc, err := r.Cookie(csrfCookie)
				hdr := r.Header.Get(csrfHeader)
				if err != nil || hdr == "" || subtle.ConstantTimeCompare([]byte(cc.Value), []byte(hdr)) != 1 {
					platform.WriteError(w, r, http.StatusForbidden, "csrf_failed", "CSRF 校验失败，请刷新页面后重试")
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) secureCookies() bool {
	return strings.HasPrefix(s.cfg.PublicBaseURL, "https://")
}

func (s *Server) signSession(sid string) string {
	mac := hmac.New(sha256.New, []byte(s.cfg.SessionSecret))
	mac.Write([]byte(sid))
	return sid + "." + hex.EncodeToString(mac.Sum(nil))[:32]
}

func (s *Server) verifySessionValue(v string) (string, bool) {
	i := strings.LastIndex(v, ".")
	if i <= 0 {
		return "", false
	}
	sid, sig := v[:i], v[i+1:]
	mac := hmac.New(sha256.New, []byte(s.cfg.SessionSecret))
	mac.Write([]byte(sid))
	want := hex.EncodeToString(mac.Sum(nil))[:32]
	if subtle.ConstantTimeCompare([]byte(sig), []byte(want)) != 1 {
		return "", false
	}
	return sid, true
}

func (s *Server) setSessionCookie(w http.ResponseWriter, sid string) {
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: s.signSession(sid), Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: s.secureCookies(), MaxAge: 86400})
}

func (s *Server) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: s.secureCookies(), MaxAge: -1})
}

// ---- helpers ----

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
}

func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error) {
	if pe, ok := platform.AsError(err); ok {
		platform.WriteError(w, r, pe.Status, pe.Code, pe.Message)
		return
	}
	if errors.Is(err, context.Canceled) {
		return
	}
	slog.Error("handler error", "err", err, "trace_id", platform.TraceID(r.Context()))
	platform.WriteError(w, r, http.StatusInternalServerError, "internal_error", "服务器内部错误")
}

func (s *Server) logAudit(r *http.Request, action, targetType, targetID string, detail map[string]any) {
	u := platform.UserFrom(r.Context())
	actorID := ""
	actorType := "user"
	if u != nil {
		actorID = u.ID
	} else {
		actorType = "anonymous"
	}
	if err := s.audit.Log(r.Context(), audit.Entry{ActorType: actorType, ActorID: actorID, Action: action, TargetType: targetType, TargetID: targetID, Detail: detail, IP: clientIP(r), TraceID: platform.TraceID(r.Context())}); err != nil {
		slog.Warn("audit log failed", "err", err)
	}
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.pool.Ping(ctx); err != nil {
		platform.WriteJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unhealthy"})
		return
	}
	platform.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handlePublicSite(w http.ResponseWriter, r *http.Request) {
	siteName := s.settings.GetString(r.Context(), "site.name")
	logo := s.settings.GetString(r.Context(), "site.logo")
	platform.WriteJSON(w, http.StatusOK, map[string]any{"siteName": siteName, "logo": logo})
}
