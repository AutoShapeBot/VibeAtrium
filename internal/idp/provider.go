package idp

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/zitadel/oidc/v3/pkg/oidc"
	"github.com/zitadel/oidc/v3/pkg/op"
	"golang.org/x/text/language"

	"github.com/AutoShapeBot/VibeAtrium/internal/access"
	"github.com/AutoShapeBot/VibeAtrium/internal/catalog"
	"github.com/AutoShapeBot/VibeAtrium/internal/identity"
	"github.com/AutoShapeBot/VibeAtrium/internal/platform"
)

// Endpoint paths relative to the issuer / public base URL.
const (
	PathAuthorize  = "oauth2/authorize"
	PathToken      = "oauth2/token"
	PathUserinfo   = "oauth2/userinfo"
	PathIntrospect = "oauth2/introspect"
	PathRevoke     = "oauth2/revoke"
	PathLogout     = "oauth2/logout"
	PathKeys       = "oauth2/keys"

	// LoginPath is the bridge between the OIDC authorize endpoint and the platform's own login UI.
	LoginPath = "/oauth2/login"
)

// Service owns the embedded OpenID Provider (thin IdP).
type Service struct {
	provider *op.Provider
	storage  *Storage
	issuer   string
	catalog  *catalog.Service
	access   *access.Service
	keys     *keySet
}

// New creates the OIDC provider, making sure an RS256 signing key exists.
func New(ctx context.Context, cfg platform.Config, pool *pgxpool.Pool, cat *catalog.Service, ac *access.Service, id *identity.Service) (*Service, error) {
	issuer := strings.TrimRight(cfg.PublicBaseURL, "/")
	keys := newKeySet(pool)
	if err := keys.ensure(ctx); err != nil {
		return nil, err
	}
	st := &Storage{pool: pool, keys: keys, identity: id, access: ac, baseURL: issuer}
	cryptoKey := sha256.Sum256([]byte("vibeatrium-oidc-crypto:" + cfg.SessionSecret))
	config := &op.Config{
		CryptoKey:             cryptoKey,
		CryptoKeyId:           "va-oidc-1",
		CodeMethodS256:        true,
		AuthMethodPost:        true,
		GrantTypeRefreshToken: true,
		SupportedScopes:       []string{oidc.ScopeOpenID, oidc.ScopeProfile, oidc.ScopeEmail, oidc.ScopePhone, ScopeDepartment, oidc.ScopeOfflineAccess},
		SupportedUILocales:    []language.Tag{language.Chinese, language.English},
		SupportedClaims: []string{
			"sub", "name", "preferred_username", "email", "email_verified", "phone_number", "phone_number_verified",
			"dept_id", "dept_name", "identity_type", "title", "employee_no", "student_no", "education_level", "grade", "major", "class_name",
		},
	}
	p, err := op.NewProvider(
		config, st, op.StaticIssuer(issuer),
		op.WithAllowInsecure(),
		op.WithCustomEndpoints(
			op.NewEndpoint(PathAuthorize),
			op.NewEndpoint(PathToken),
			op.NewEndpoint(PathUserinfo),
			op.NewEndpoint(PathRevoke),
			op.NewEndpoint(PathLogout),
			op.NewEndpoint(PathKeys),
		),
		op.WithCustomIntrospectionEndpoint(op.NewEndpoint(PathIntrospect)),
	)
	if err != nil {
		return nil, fmt.Errorf("init oidc provider: %w", err)
	}
	return &Service{provider: p, storage: st, issuer: issuer, catalog: cat, access: ac, keys: keys}, nil
}

// Handler returns the http.Handler serving all OIDC/OAuth2 endpoints.
func (s *Service) Handler() http.Handler { return s.provider }

// Issuer returns the OIDC issuer identifier (public base URL, no trailing slash).
func (s *Service) Issuer() string { return s.issuer }

// ---- op.Client ----

type client struct {
	id             string
	appID          string
	redirectURIs   []string
	postLogoutURIs []string
	loginBase      string
}

func newClient(row *clientRow, baseURL string) *client {
	return &client{
		id:             row.clientID,
		appID:          row.appID,
		redirectURIs:   row.redirects,
		postLogoutURIs: row.logouts,
		loginBase:      baseURL,
	}
}

func (c *client) GetID() string                       { return c.id }
func (c *client) RedirectURIs() []string              { return c.redirectURIs }
func (c *client) PostLogoutRedirectURIs() []string    { return c.postLogoutURIs }
func (c *client) ApplicationType() op.ApplicationType { return op.ApplicationTypeWeb }
func (c *client) AuthMethod() oidc.AuthMethod         { return oidc.AuthMethodBasic }
func (c *client) ResponseTypes() []oidc.ResponseType {
	return []oidc.ResponseType{oidc.ResponseTypeCode}
}
func (c *client) GrantTypes() []oidc.GrantType {
	return []oidc.GrantType{oidc.GrantTypeCode, oidc.GrantTypeRefreshToken}
}
func (c *client) LoginURL(id string) string {
	return c.loginBase + LoginPath + "?id=" + url.QueryEscape(id)
}
func (c *client) AccessTokenType() op.AccessTokenType { return op.AccessTokenTypeBearer }
func (c *client) IDTokenLifetime() time.Duration      { return time.Hour }
func (c *client) DevMode() bool                       { return false }
func (c *client) RestrictAdditionalIdTokenScopes() func([]string) []string {
	return func(s []string) []string { return s }
}
func (c *client) RestrictAdditionalAccessTokenScopes() func([]string) []string {
	return func(s []string) []string { return s }
}
func (c *client) IsScopeAllowed(scope string) bool {
	switch scope {
	case oidc.ScopeOpenID, oidc.ScopeProfile, oidc.ScopeEmail, oidc.ScopePhone, ScopeDepartment, oidc.ScopeOfflineAccess:
		return true
	}
	return false
}
func (c *client) IDTokenUserinfoClaimsAssertion() bool { return true }
func (c *client) ClockSkew() time.Duration             { return 0 }

// ---- login bridge ----

// LoginRequest is the view of an authorization request needed by the platform login bridge.
type LoginRequest struct {
	ID       string
	ClientID string
	AppID    string
	AppSlug  string
	AppName  string
	Prompt   []string
	Done     bool
}

// GetLoginRequest loads an authorization request (used to render the login bridge and error pages).
func (s *Service) GetLoginRequest(ctx context.Context, id string) (*LoginRequest, error) {
	a, err := s.storage.authRequest(ctx, id)
	if err != nil {
		return nil, err
	}
	lr := &LoginRequest{ID: a.id, ClientID: a.clientID, Prompt: strings.Fields(a.prompt), Done: a.done}
	if row, err := s.storage.loadClient(ctx, a.clientID); err == nil {
		lr.AppID = row.appID
		if app, err := s.catalog.GetApp(ctx, row.appID); err == nil {
			lr.AppName, lr.AppSlug = app.Name, app.Slug
		}
	}
	return lr, nil
}

// CompleteLogin marks the authorization request as authenticated by the given platform user
// (after checking application status and visibility) and returns the library callback URL.
func (s *Service) CompleteLogin(ctx context.Context, id string, user *platform.AuthUser) (callbackURL string, lr *LoginRequest, err error) {
	a, err := s.storage.authRequest(ctx, id)
	if err != nil {
		return "", nil, err
	}
	lr = &LoginRequest{ID: a.id, ClientID: a.clientID, Prompt: strings.Fields(a.prompt), Done: a.done}
	row, err := s.storage.loadClient(ctx, a.clientID)
	if err != nil {
		return "", lr, platform.NotFound("应用接入凭证不存在或已停用")
	}
	lr.AppID = row.appID
	app, err := s.catalog.GetApp(ctx, row.appID)
	if err != nil {
		return "", lr, platform.NotFound("应用不存在")
	}
	lr.AppName, lr.AppSlug = app.Name, app.Slug
	lr.Done = a.done
	if row.status != "active" || !appUsable(app.Status) {
		return "", lr, platform.Conflict("应用当前未发布或统一登录已停用，暂时无法登录")
	}
	allowed, err := s.access.CanView(ctx, user, app)
	if err != nil {
		return "", lr, err
	}
	if !allowed {
		return "", lr, platform.Forbidden("你没有访问该应用的权限")
	}
	if !a.done {
		if err := s.storage.MarkAuthRequestDone(ctx, id, user.ID); err != nil {
			return "", lr, err
		}
	}
	return s.callbackURL(id), lr, nil
}

func (s *Service) callbackURL(id string) string {
	return s.issuer + "/" + PathAuthorize + "/callback?id=" + url.QueryEscape(id)
}

// RevokeUserTokens revokes all OIDC tokens issued to a user (used when an account is disabled).
func (s *Service) RevokeUserTokens(ctx context.Context, userID string) error {
	if _, err := s.storage.pool.Exec(ctx, `UPDATE oidc_refresh_tokens SET revoked_at=now() WHERE subject=$1 AND revoked_at IS NULL`, userID); err != nil {
		return err
	}
	_, err := s.storage.pool.Exec(ctx, `UPDATE oidc_access_tokens SET revoked_at=now() WHERE subject=$1 AND revoked_at IS NULL`, userID)
	return err
}

// RotateSigningKey creates a new RS256 signing key and retires the previous active keys.
// Retired keys remain published in JWKS until PruneSigningKeys deactivates them.
func (s *Service) RotateSigningKey(ctx context.Context) (string, error) {
	return s.keys.rotate(ctx)
}

// PruneSigningKeys deactivates keys that were retired more than grace ago.
func (s *Service) PruneSigningKeys(ctx context.Context, grace time.Duration) (int64, error) {
	return s.keys.prune(ctx, grace)
}

// ListSigningKeys lists active signing keys with metadata; never exposes private material.
func (s *Service) ListSigningKeys(ctx context.Context) ([]SigningKeyInfo, error) {
	return s.keys.list(ctx)
}
