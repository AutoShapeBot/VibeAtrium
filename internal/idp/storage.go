package idp

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	jose "github.com/go-jose/go-jose/v4"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/zitadel/oidc/v3/pkg/oidc"
	"github.com/zitadel/oidc/v3/pkg/op"

	"github.com/AutoShapeBot/VibeAtrium/internal/access"
	"github.com/AutoShapeBot/VibeAtrium/internal/identity"
)

const (
	accessTokenTTL  = 30 * time.Minute
	refreshTokenTTL = 30 * 24 * time.Hour
	authCodeTTL     = 5 * time.Minute
	authRequestTTL  = 10 * time.Minute
)

// Storage implements op.Storage on top of PostgreSQL.
type Storage struct {
	pool     *pgxpool.Pool
	keys     *keySet
	identity *identity.Service
	access   *access.Service
	baseURL  string
}

var _ op.Storage = (*Storage)(nil)

// ---- models implementing zitadel's interfaces ----

type authRequest struct {
	id                  string
	clientID            string
	redirectURI         string
	scope               string
	responseType        string
	responseMode        string
	state               string
	nonce               string
	codeChallenge       string
	codeChallengeMethod string
	prompt              string
	loginHint           string
	userID              string
	authTime            time.Time
	done                bool
	createdAt           time.Time
	expiresAt           time.Time
}

func (a *authRequest) GetID() string                   { return a.id }
func (a *authRequest) GetACR() string                  { return "" }
func (a *authRequest) GetAMR() []string {
	if a.done {
		return []string{"pwd"}
	}
	return nil
}
func (a *authRequest) GetAudience() []string          { return []string{a.clientID} }
func (a *authRequest) GetAuthTime() time.Time         { return a.authTime }
func (a *authRequest) GetClientID() string            { return a.clientID }
func (a *authRequest) GetNonce() string               { return a.nonce }
func (a *authRequest) GetRedirectURI() string         { return a.redirectURI }
func (a *authRequest) GetState() string               { return a.state }
func (a *authRequest) GetSubject() string             { return a.userID }
func (a *authRequest) Done() bool                     { return a.done }
func (a *authRequest) GetScopes() []string            { return strings.Fields(a.scope) }
func (a *authRequest) GetResponseType() oidc.ResponseType { return oidc.ResponseType(a.responseType) }
func (a *authRequest) GetResponseMode() oidc.ResponseMode { return oidc.ResponseMode(a.responseMode) }
func (a *authRequest) GetCodeChallenge() *oidc.CodeChallenge {
	if a.codeChallenge == "" {
		return nil
	}
	return &oidc.CodeChallenge{Challenge: a.codeChallenge, Method: oidc.CodeChallengeMethod(a.codeChallengeMethod)}
}

type refreshRequest struct {
	clientID string
	subject  string
	scopes   []string
	authTime time.Time
	amr      []string
}

func (r *refreshRequest) GetAMR() []string             { return r.amr }
func (r *refreshRequest) GetAudience() []string        { return []string{r.clientID} }
func (r *refreshRequest) GetAuthTime() time.Time       { return r.authTime }
func (r *refreshRequest) GetClientID() string          { return r.clientID }
func (r *refreshRequest) GetScopes() []string          { return r.scopes }
func (r *refreshRequest) GetSubject() string           { return r.subject }
func (r *refreshRequest) SetCurrentScopes(s []string)  { r.scopes = s }

// ---- small helpers ----

func hashToken(v string) string {
	h := sha256.Sum256([]byte(v))
	return hex.EncodeToString(h[:])
}

func randomTokenStr(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

type accessTokenRow struct {
	tokenID   string
	clientID  string
	subject   string
	scope     string
	expiresAt time.Time
	revokedAt *time.Time
}

type clientRow struct {
	clientID   string
	secretHash string
	appID      string
	appStatus  string
	status     string
	redirects  []string
	logouts    []string
}

func (s *Storage) loadClient(ctx context.Context, clientID string) (*clientRow, error) {
	var row clientRow
	var rawR, rawL []byte
	err := s.pool.QueryRow(ctx, `SELECT c.client_id, c.secret_hash, c.app_id::text, a.status, c.status, c.redirect_uris, c.post_logout_redirect_uris
		FROM app_clients c JOIN applications a ON a.app_id=c.app_id WHERE c.client_id=$1`, clientID).
		Scan(&row.clientID, &row.secretHash, &row.appID, &row.appStatus, &row.status, &rawR, &rawL)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("client not found")
		}
		return nil, err
	}
	_ = json.Unmarshal(rawR, &row.redirects)
	_ = json.Unmarshal(rawL, &row.logouts)
	if row.redirects == nil {
		row.redirects = []string{}
	}
	if row.logouts == nil {
		row.logouts = []string{}
	}
	return &row, nil
}

// appUsable reports whether an application in the given status may participate in SSO.
func appUsable(status string) bool {
	return status == "published" || status == "maintenance"
}

// ---- op.OPStorage ----

func (s *Storage) GetClientByClientID(ctx context.Context, clientID string) (op.Client, error) {
	row, err := s.loadClient(ctx, clientID)
	if err != nil {
		return nil, err
	}
	if row.status != "active" || !appUsable(row.appStatus) {
		return nil, fmt.Errorf("client is not active")
	}
	return newClient(row, s.baseURL), nil
}

func (s *Storage) AuthorizeClientIDSecret(ctx context.Context, clientID, clientSecret string) error {
	row, err := s.loadClient(ctx, clientID)
	if err != nil {
		return err
	}
	if row.status != "active" || !appUsable(row.appStatus) {
		return fmt.Errorf("client is not active")
	}
	if subtle.ConstantTimeCompare([]byte(hashToken(clientSecret)), []byte(row.secretHash)) != 1 {
		return fmt.Errorf("invalid client secret")
	}
	return nil
}

func (s *Storage) SetUserinfoFromScopes(ctx context.Context, userinfo *oidc.UserInfo, userID, clientID string, scopes []string) error {
	return nil
}

func (s *Storage) SetUserinfoFromToken(ctx context.Context, userinfo *oidc.UserInfo, tokenID, subject, origin string) error {
	row, err := s.lookupAccessToken(ctx, tokenID, "", subject)
	if err != nil {
		return err
	}
	return s.setUserinfo(ctx, userinfo, row.subject, strings.Fields(row.scope))
}

func (s *Storage) SetIntrospectionFromToken(ctx context.Context, introspection *oidc.IntrospectionResponse, tokenID, subject, clientID string) error {
	row, err := s.lookupAccessToken(ctx, tokenID, clientID, subject)
	if err != nil {
		return err
	}
	introspection.Expiration = oidc.FromTime(row.expiresAt)
	introspection.Scope = strings.Fields(row.scope)
	introspection.ClientID = row.clientID
	ui := new(oidc.UserInfo)
	if err := s.setUserinfo(ctx, ui, row.subject, strings.Fields(row.scope)); err != nil {
		return err
	}
	introspection.SetUserInfo(ui)
	return nil
}

func (s *Storage) GetPrivateClaimsFromScopes(ctx context.Context, userID, clientID string, scopes []string) (map[string]any, error) {
	return nil, nil
}

func (s *Storage) GetKeyByIDAndClientID(ctx context.Context, keyID, clientID string) (*jose.JSONWebKey, error) {
	return nil, fmt.Errorf("private_key_jwt is not supported")
}

func (s *Storage) ValidateJWTProfileScopes(ctx context.Context, userID string, scopes []string) ([]string, error) {
	return nil, fmt.Errorf("jwt profile grant is not supported")
}

func (s *Storage) Health(ctx context.Context) error {
	return s.pool.Ping(ctx)
}

// ---- op.AuthStorage ----

const authReqCols = `request_id::text, client_id, redirect_uri, scope, response_type, response_mode, state, nonce,
	code_challenge, code_challenge_method, prompt, login_hint, COALESCE(user_id::text,''), COALESCE(auth_time, 'epoch'::timestamptz),
	done, created_at, expires_at`

func scanAuthRequest(row pgx.Row) (*authRequest, error) {
	a := &authRequest{}
	err := row.Scan(&a.id, &a.clientID, &a.redirectURI, &a.scope, &a.responseType, &a.responseMode, &a.state, &a.nonce,
		&a.codeChallenge, &a.codeChallengeMethod, &a.prompt, &a.loginHint, &a.userID, &a.authTime, &a.done, &a.createdAt, &a.expiresAt)
	if err != nil {
		return nil, err
	}
	return a, nil
}

func (s *Storage) CreateAuthRequest(ctx context.Context, req *oidc.AuthRequest, userID string) (op.AuthRequest, error) {
	a := &authRequest{
		id:                  uuid.NewString(),
		clientID:            req.ClientID,
		redirectURI:         req.RedirectURI,
		scope:               strings.Join(req.Scopes, " "),
		responseType:        string(req.ResponseType),
		responseMode:        string(req.ResponseMode),
		state:               req.State,
		nonce:               req.Nonce,
		codeChallenge:       req.CodeChallenge,
		codeChallengeMethod: string(req.CodeChallengeMethod),
		prompt:              strings.Join(req.Prompt, " "),
		loginHint:           req.LoginHint,
		createdAt:           time.Now().UTC(),
		expiresAt:           time.Now().UTC().Add(authRequestTTL),
	}
	_, err := s.pool.Exec(ctx, `INSERT INTO oidc_auth_requests(request_id, client_id, redirect_uri, scope, response_type, response_mode, state, nonce,
		code_challenge, code_challenge_method, prompt, login_hint, created_at, expires_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`,
		a.id, a.clientID, a.redirectURI, a.scope, a.responseType, a.responseMode, a.state, a.nonce,
		a.codeChallenge, a.codeChallengeMethod, a.prompt, a.loginHint, a.createdAt, a.expiresAt)
	if err != nil {
		return nil, err
	}
	return a, nil
}

func (s *Storage) authRequest(ctx context.Context, id string) (*authRequest, error) {
	if _, err := uuid.Parse(id); err != nil {
		return nil, oidc.ErrInvalidRequest().WithDescription("authorization request not found or expired")
	}
	a, err := scanAuthRequest(s.pool.QueryRow(ctx, `SELECT `+authReqCols+` FROM oidc_auth_requests WHERE request_id=$1 AND expires_at > now()`, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, oidc.ErrInvalidRequest().WithDescription("authorization request not found or expired")
		}
		return nil, err
	}
	return a, nil
}

func (s *Storage) AuthRequestByID(ctx context.Context, id string) (op.AuthRequest, error) {
	return s.authRequest(ctx, id)
}

func (s *Storage) AuthRequestByCode(ctx context.Context, code string) (op.AuthRequest, error) {
	row := s.pool.QueryRow(ctx, `SELECT r.request_id::text, c.client_id, c.redirect_uri, c.scope, r.response_type, r.response_mode, r.state,
		c.nonce, c.code_challenge, c.code_challenge_method, r.prompt, r.login_hint, c.subject::text, c.auth_time, true, r.created_at, c.expires_at
		FROM oidc_auth_codes c JOIN oidc_auth_requests r ON r.request_id=c.request_id
		WHERE c.code_hash=$1 AND c.consumed_at IS NULL AND c.expires_at > now()`, hashToken(code))
	a, err := scanAuthRequest(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, oidc.ErrInvalidGrant().WithDescription("authorization code is invalid, expired or already used")
		}
		return nil, err
	}
	return a, nil
}

func (s *Storage) SaveAuthCode(ctx context.Context, id string, code string) error {
	tag, err := s.pool.Exec(ctx, `INSERT INTO oidc_auth_codes(code_hash, request_id, client_id, redirect_uri, scope, nonce, code_challenge, code_challenge_method, subject, session_id, auth_time, expires_at)
		SELECT $2, request_id, client_id, redirect_uri, scope, nonce, code_challenge, code_challenge_method, user_id, session_id, COALESCE(auth_time, now()), now() + make_interval(secs => $3)
		FROM oidc_auth_requests WHERE request_id=$1 AND done AND user_id IS NOT NULL`, id, hashToken(code), int(authCodeTTL.Seconds()))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("authorization request not found or not completed")
	}
	return nil
}

func (s *Storage) DeleteAuthRequest(ctx context.Context, id string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM oidc_auth_requests WHERE request_id=$1`, id)
	return err
}

func (s *Storage) CreateAccessToken(ctx context.Context, request op.TokenRequest) (string, time.Time, error) {
	clientID, subject, scopes := tokenRequestParts(request)
	return s.issueAccessToken(ctx, clientID, subject, scopes)
}

func tokenRequestParts(req op.TokenRequest) (clientID, subject string, scopes []string) {
	switch r := req.(type) {
	case *authRequest:
		return r.clientID, r.userID, r.GetScopes()
	case *refreshRequest:
		return r.clientID, r.subject, r.GetScopes()
	default:
		if aud := req.GetAudience(); len(aud) > 0 {
			clientID = aud[0]
		}
		return clientID, req.GetSubject(), req.GetScopes()
	}
}

func (s *Storage) issueAccessToken(ctx context.Context, clientID, subject string, scopes []string) (string, time.Time, error) {
	id := uuid.NewString()
	exp := time.Now().UTC().Add(accessTokenTTL)
	if _, err := s.pool.Exec(ctx, `INSERT INTO oidc_access_tokens(token_id, client_id, subject, scope, expires_at) VALUES ($1,$2,$3,$4,$5)`,
		id, clientID, subject, strings.Join(scopes, " "), exp); err != nil {
		return "", time.Time{}, err
	}
	return id, exp, nil
}

func (s *Storage) CreateAccessAndRefreshTokens(ctx context.Context, request op.TokenRequest, currentRefreshToken string) (string, string, time.Time, error) {
	clientID, subject, scopes := tokenRequestParts(request)
	authTime := time.Now().UTC()
	amr := []string{"pwd"}
	switch r := request.(type) {
	case *authRequest:
		if !r.authTime.IsZero() {
			authTime = r.authTime
		}
	case *refreshRequest:
		if !r.authTime.IsZero() {
			authTime = r.authTime
		}
		if len(r.amr) > 0 {
			amr = r.amr
		}
	}
	familyID := uuid.NewString()
	if currentRefreshToken != "" {
		oldHash := hashToken(currentRefreshToken)
		var ownerFamily, ownerClient, ownerSubject string
		var rotatedAt, revokedAt *time.Time
		var expires time.Time
		err := s.pool.QueryRow(ctx, `SELECT family_id::text, client_id, subject::text, rotated_at, revoked_at, expires_at
			FROM oidc_refresh_tokens WHERE token_hash=$1`, oldHash).
			Scan(&ownerFamily, &ownerClient, &ownerSubject, &rotatedAt, &revokedAt, &expires)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return "", "", time.Time{}, oidc.ErrInvalidGrant().WithDescription("refresh token is invalid")
			}
			return "", "", time.Time{}, err
		}
		if ownerClient != clientID || ownerSubject != subject {
			return "", "", time.Time{}, oidc.ErrInvalidGrant().WithDescription("refresh token was not issued for this client")
		}
		if revokedAt != nil || rotatedAt != nil || !expires.After(time.Now()) {
			// reuse of a rotated or revoked token: revoke the whole family
			_ = s.revokeFamily(ctx, ownerFamily)
			return "", "", time.Time{}, oidc.ErrInvalidGrant().WithDescription("refresh token is no longer valid")
		}
		tag, err := s.pool.Exec(ctx, `UPDATE oidc_refresh_tokens SET rotated_at=now() WHERE token_hash=$1 AND rotated_at IS NULL AND revoked_at IS NULL`, oldHash)
		if err != nil {
			return "", "", time.Time{}, err
		}
		if tag.RowsAffected() != 1 {
			_ = s.revokeFamily(ctx, ownerFamily)
			return "", "", time.Time{}, oidc.ErrInvalidGrant().WithDescription("refresh token is no longer valid")
		}
		familyID = ownerFamily
	}
	accessID, exp, err := s.issueAccessToken(ctx, clientID, subject, scopes)
	if err != nil {
		return "", "", time.Time{}, err
	}
	newRefresh := randomTokenStr(32)
	amrJSON, _ := json.Marshal(amr)
	if _, err := s.pool.Exec(ctx, `INSERT INTO oidc_refresh_tokens(token_hash, family_id, client_id, subject, scope, auth_time, amr, expires_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7::jsonb,$8)`,
		hashToken(newRefresh), familyID, clientID, subject, strings.Join(scopes, " "), authTime, string(amrJSON), time.Now().UTC().Add(refreshTokenTTL)); err != nil {
		return "", "", time.Time{}, err
	}
	return accessID, newRefresh, exp, nil
}

func (s *Storage) TokenRequestByRefreshToken(ctx context.Context, refreshToken string) (op.RefreshTokenRequest, error) {
	h := hashToken(refreshToken)
	r := &refreshRequest{}
	var family, scope string
	var amrRaw []byte
	var expires time.Time
	var rotatedAt, revokedAt *time.Time
	err := s.pool.QueryRow(ctx, `SELECT family_id::text, client_id, subject::text, scope, auth_time, amr, expires_at, rotated_at, revoked_at
		FROM oidc_refresh_tokens WHERE token_hash=$1`, h).
		Scan(&family, &r.clientID, &r.subject, &scope, &r.authTime, &amrRaw, &expires, &rotatedAt, &revokedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, op.ErrInvalidRefreshToken
		}
		return nil, err
	}
	if revokedAt != nil || rotatedAt != nil || !expires.After(time.Now()) {
		_ = s.revokeFamily(ctx, family)
		return nil, op.ErrInvalidRefreshToken
	}
	var userStatus string
	if err := s.pool.QueryRow(ctx, `SELECT status FROM users WHERE user_id=$1`, r.subject).Scan(&userStatus); err != nil || userStatus != "active" {
		_ = s.revokeFamily(ctx, family)
		return nil, op.ErrInvalidRefreshToken
	}
	r.scopes = strings.Fields(scope)
	_ = json.Unmarshal(amrRaw, &r.amr)
	if len(r.amr) == 0 {
		r.amr = []string{"pwd"}
	}
	return r, nil
}

func (s *Storage) revokeFamily(ctx context.Context, familyID string) error {
	_, err := s.pool.Exec(ctx, `UPDATE oidc_refresh_tokens SET revoked_at=now() WHERE family_id=$1 AND revoked_at IS NULL`, familyID)
	return err
}

func (s *Storage) TerminateSession(ctx context.Context, userID string, clientID string) error {
	if _, err := s.pool.Exec(ctx, `UPDATE oidc_refresh_tokens SET revoked_at=now() WHERE subject=$1 AND client_id=$2 AND revoked_at IS NULL`, userID, clientID); err != nil {
		return err
	}
	_, err := s.pool.Exec(ctx, `UPDATE oidc_access_tokens SET revoked_at=now() WHERE subject=$1 AND client_id=$2 AND revoked_at IS NULL`, userID, clientID)
	return err
}

func (s *Storage) RevokeToken(ctx context.Context, tokenOrTokenID string, userID string, clientID string) *oidc.Error {
	if _, err := uuid.Parse(tokenOrTokenID); err == nil {
		var owner string
		err := s.pool.QueryRow(ctx, `SELECT client_id FROM oidc_access_tokens WHERE token_id=$1`, tokenOrTokenID).Scan(&owner)
		if err == nil {
			if owner != clientID {
				return oidc.ErrInvalidClient().WithDescription("token was not issued for this client")
			}
			if _, err := s.pool.Exec(ctx, `UPDATE oidc_access_tokens SET revoked_at=now() WHERE token_id=$1 AND revoked_at IS NULL`, tokenOrTokenID); err != nil {
				return oidc.ErrServerError().WithParent(err)
			}
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return oidc.ErrServerError().WithParent(err)
		}
	}
	var family, owner string
	err := s.pool.QueryRow(ctx, `SELECT family_id::text, client_id FROM oidc_refresh_tokens WHERE token_hash=$1`, tokenOrTokenID).Scan(&family, &owner)
	if err == nil {
		if owner != clientID {
			return oidc.ErrInvalidClient().WithDescription("token was not issued for this client")
		}
		if err := s.revokeFamily(ctx, family); err != nil {
			return oidc.ErrServerError().WithParent(err)
		}
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	return oidc.ErrServerError().WithParent(err)
}

func (s *Storage) GetRefreshTokenInfo(ctx context.Context, clientID string, token string) (userID string, tokenID string, err error) {
	h := hashToken(token)
	var subject, owner string
	err = s.pool.QueryRow(ctx, `SELECT subject::text, client_id FROM oidc_refresh_tokens WHERE token_hash=$1`, h).Scan(&subject, &owner)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", "", op.ErrInvalidRefreshToken
		}
		return "", "", err
	}
	if owner != clientID {
		return "", "", op.ErrInvalidRefreshToken
	}
	return subject, h, nil
}

// ---- signing keys ----

func (s *Storage) SigningKey(ctx context.Context) (op.SigningKey, error) {
	return s.keys.current(ctx)
}

func (s *Storage) SignatureAlgorithms(ctx context.Context) ([]jose.SignatureAlgorithm, error) {
	return []jose.SignatureAlgorithm{jose.RS256}, nil
}

func (s *Storage) KeySet(ctx context.Context) ([]op.Key, error) {
	return s.keys.publicKeys(ctx)
}

// ---- helpers used by the login bridge & userinfo ----

func (s *Storage) MarkAuthRequestDone(ctx context.Context, id, userID string) error {
	tag, err := s.pool.Exec(ctx, `UPDATE oidc_auth_requests SET user_id=$2, auth_time=now(), done=true WHERE request_id=$1 AND done=false AND expires_at > now()`, id, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return oidc.ErrInvalidRequest().WithDescription("authorization request not found, expired or already used")
	}
	return nil
}

func (s *Storage) lookupAccessToken(ctx context.Context, tokenID, clientID, subject string) (*accessTokenRow, error) {
	if _, err := uuid.Parse(tokenID); err != nil {
		return nil, fmt.Errorf("invalid access token")
	}
	row := &accessTokenRow{}
	err := s.pool.QueryRow(ctx, `SELECT token_id::text, client_id, subject::text, scope, expires_at, revoked_at FROM oidc_access_tokens WHERE token_id=$1`, tokenID).
		Scan(&row.tokenID, &row.clientID, &row.subject, &row.scope, &row.expiresAt, &row.revokedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("access token not found")
		}
		return nil, err
	}
	if row.revokedAt != nil || !row.expiresAt.After(time.Now()) {
		return nil, fmt.Errorf("access token expired or revoked")
	}
	if clientID != "" && row.clientID != clientID {
		return nil, fmt.Errorf("access token was issued for another client")
	}
	if subject != "" && row.subject != subject {
		return nil, fmt.Errorf("access token subject mismatch")
	}
	return row, nil
}
