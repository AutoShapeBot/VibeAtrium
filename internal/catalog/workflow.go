package catalog

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/AutoShapeBot/VibeAtrium/internal/audit"
	"github.com/AutoShapeBot/VibeAtrium/internal/platform"
)

func parseURL(raw string) (*url.URL, error) { return url.Parse(raw) }

type Attachment struct {
	ID             string    `json:"id"`
	AppID          string    `json:"appId"`
	ReviewID       *string   `json:"reviewId"`
	FileName       string    `json:"fileName"`
	Mime           string    `json:"mime"`
	SizeBytes      int64     `json:"sizeBytes"`
	Sha256         string    `json:"sha256"`
	StorageKey     string    `json:"-"`
	UploadedBy     string    `json:"uploadedBy"`
	UploadedByName string    `json:"uploadedByName"`
	CreatedAt      time.Time `json:"createdAt"`
}

type Review struct {
	ID                   string       `json:"id"`
	AppID                string       `json:"appId"`
	AppName              string       `json:"appName"`
	AppSlug              string       `json:"appSlug"`
	ActionType           string       `json:"actionType"`
	StepNo               int          `json:"stepNo"`
	TotalSteps           int          `json:"totalSteps"`
	Status               string       `json:"status"`
	SubmittedBy          string       `json:"submittedBy"`
	SubmittedByName      string       `json:"submittedByName"`
	SubmittedAt          time.Time    `json:"submittedAt"`
	Snapshot             json.RawMessage `json:"snapshot"`
	ReviewerID           *string      `json:"reviewerId"`
	ReviewerName         *string      `json:"reviewerName"`
	DecisionComment      *string      `json:"decisionComment"`
	ListedExpiresAtAfter *time.Time   `json:"listedExpiresAtAfter"`
	TemplateVersion      string       `json:"templateVersion"`
	DecidedAt            *time.Time   `json:"decidedAt"`
	Attachments          []Attachment `json:"attachments"`
}

type SubmitInput struct {
	ActionType         string      `json:"actionType"`
	ListedAcknowledged bool        `json:"listedAcknowledged"`
	RedirectURIs       []string    `json:"redirectUris"`
	LogoutURIs         []string    `json:"logoutUris"`
	TemplateVersion    string      `json:"templateVersion"`
	Changes            *AppChanges `json:"changes"`
}

func (s *Service) SubmitApp(ctx context.Context, actor *platform.AuthUser, appID string, in SubmitInput) (*Review, error) {
	app, err := s.GetApp(ctx, appID)
	if err != nil {
		return nil, err
	}
	if !actor.IsAdmin() && !app.hasOwner(actor.ID) {
		return nil, platform.Forbidden("只能提交自己负责的应用")
	}
	var pending int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM app_reviews WHERE app_id=$1 AND status='pending'`, appID).Scan(&pending); err != nil {
		return nil, err
	}
	if pending > 0 {
		return nil, platform.Conflict("该应用已有待审核的申请，请等待处理后再提交")
	}
	switch in.ActionType {
	case "new":
		if app.Status != "draft" && app.Status != "rejected" {
			return nil, platform.Conflict("当前状态不能提交新申请")
		}
	case "renew":
		if app.AuthMode != "listed" || (app.Status != "published" && app.Status != "expired") {
			return nil, platform.Conflict("只有已发布或已过期的仅登记应用可以申请续期")
		}
	case "to_sso":
		if app.AuthMode != "listed" || (app.Status != "published" && app.Status != "expired" && app.Status != "maintenance") {
			return nil, platform.Conflict("只有仅登记应用可以申请升级为 SSO")
		}
	case "change":
		if app.Status != "published" && app.Status != "maintenance" {
			return nil, platform.Conflict("只有已发布或维护中的应用可以提交变更申请")
		}
	default:
		return nil, platform.Validation("不支持的申请类型")
	}

	if in.ActionType == "new" && app.AuthMode == "listed" && !in.ListedAcknowledged {
		return nil, platform.Validation("请先阅读并勾选已知悉「仅登记」临时入口说明后再提交")
	}
	if (in.ActionType == "new" && app.AuthMode == "sso") || in.ActionType == "to_sso" {
		clean, err := cleanRedirectURIs(in.RedirectURIs)
		if err != nil {
			return nil, err
		}
		if len(clean) == 0 {
			return nil, platform.Validation("SSO 接入至少需要一个登录回调地址")
		}
		in.RedirectURIs = clean
		in.LogoutURIs, _ = cleanGenericURIs(in.LogoutURIs)
	}

	if s.settings.GetBool(ctx, "attachment.required."+in.ActionType) {
		var count int
		if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM app_attachments WHERE app_id=$1`, appID).Scan(&count); err != nil {
			return nil, err
		}
		if count == 0 {
			prompt := s.settings.GetString(ctx, "attachment.prompt")
			if prompt == "" {
				prompt = "请先上传申请凭据附件后再提交"
			}
			return nil, platform.Validation(prompt)
		}
	}
	if in.TemplateVersion == "" {
		in.TemplateVersion = s.settings.GetString(ctx, "template.version")
	}

	var cleanedChanges *AppChanges
	var diffs []FieldDiff
	if in.ActionType == "change" {
		var cerr error
		cleanedChanges, diffs, cerr = s.buildChangeDiff(ctx, app, in.Changes)
		if cerr != nil {
			return nil, cerr
		}
	}

	snap := map[string]any{
		"app":                app,
		"redirectUris":       in.RedirectURIs,
		"logoutUris":         in.LogoutURIs,
		"listedAcknowledged": in.ListedAcknowledged,
	}
	if in.ActionType == "change" {
		snap["changes"] = cleanedChanges
		snap["diffs"] = diffs
	}
	snapshot, _ := json.Marshal(snap)

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var reviewID string
	err = tx.QueryRow(ctx, `INSERT INTO app_reviews(app_id, action_type, status, submitted_by, snapshot, template_version)
		VALUES ($1,$2,'pending',$3,$4::jsonb,$5) RETURNING review_id`,
		appID, in.ActionType, actor.ID, string(snapshot), in.TemplateVersion).Scan(&reviewID)
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE app_attachments SET review_id=$1 WHERE app_id=$2 AND review_id IS NULL`, reviewID, appID); err != nil {
		return nil, err
	}
	if in.ActionType == "new" {
		if _, err := tx.Exec(ctx, `UPDATE applications SET status='pending', updated_at=now() WHERE app_id=$1`, appID); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	_ = s.audit.Log(ctx, audit.Entry{ActorID: actor.ID, Action: "app.submitted", TargetType: "application", TargetID: appID, Detail: map[string]any{"reviewId": reviewID, "actionType": in.ActionType}})
	return s.GetReview(ctx, reviewID)
}

func cleanRedirectURIs(in []string) ([]string, error) {
	out := []string{}
	for _, raw := range in {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		u, err := url.Parse(raw)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return nil, platform.Validation("回调地址不合法: " + raw)
		}
		out = append(out, raw)
	}
	return out, nil
}

func cleanGenericURIs(in []string) ([]string, error) { return cleanRedirectURIs(in) }

const reviewSelect = `SELECT r.review_id, r.app_id, a.name, a.slug, r.action_type, r.step_no, r.total_steps, r.status,
	r.submitted_by, su.display_name, r.submitted_at, r.snapshot, r.reviewer_id, ru.display_name, r.decision_comment,
	r.listed_expires_at_after, COALESCE(r.template_version,''), r.decided_at
	FROM app_reviews r JOIN applications a ON a.app_id=r.app_id
	JOIN users su ON su.user_id=r.submitted_by LEFT JOIN users ru ON ru.user_id=r.reviewer_id`

func (s *Service) scanReview(row pgx.Row) (*Review, error) {
	var r Review
	var snap []byte
	err := row.Scan(&r.ID, &r.AppID, &r.AppName, &r.AppSlug, &r.ActionType, &r.StepNo, &r.TotalSteps, &r.Status,
		&r.SubmittedBy, &r.SubmittedByName, &r.SubmittedAt, &snap, &r.ReviewerID, &r.ReviewerName, &r.DecisionComment,
		&r.ListedExpiresAtAfter, &r.TemplateVersion, &r.DecidedAt)
	if err != nil {
		return nil, err
	}
	r.Snapshot = snap
	r.Attachments = []Attachment{}
	return &r, nil
}

func (s *Service) GetReview(ctx context.Context, id string) (*Review, error) {
	r, err := s.scanReview(s.pool.QueryRow(ctx, reviewSelect+` WHERE r.review_id=$1`, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, platform.NotFound("审核记录不存在")
		}
		return nil, err
	}
	r.Attachments = s.attachmentsBy(ctx, `WHERE review_id=$1`, id)
	return r, nil
}

type ReviewFilter struct {
	Status   string
	AppID    string
	Page     int
	PageSize int
}

func (s *Service) ListReviews(ctx context.Context, f ReviewFilter) ([]Review, int, error) {
	if f.Page < 1 {
		f.Page = 1
	}
	if f.PageSize < 1 {
		f.PageSize = 20
	}
	where := ` WHERE 1=1`
	args := []any{}
	if f.Status != "" {
		args = append(args, f.Status)
		where += ` AND r.status=$` + itoa(len(args))
	}
	if f.AppID != "" {
		args = append(args, f.AppID)
		where += ` AND r.app_id=$` + itoa(len(args))
	}
	var total int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM app_reviews r `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args = append(args, f.PageSize, (f.Page-1)*f.PageSize)
	rows, err := s.pool.Query(ctx, reviewSelect+where+` ORDER BY r.submitted_at DESC LIMIT $`+itoa(len(args)-1)+` OFFSET $`+itoa(len(args)), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []Review{}
	for rows.Next() {
		r, err := s.scanReview(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *r)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	for i := range out {
		out[i].Attachments = s.attachmentsBy(ctx, `WHERE review_id=$1`, out[i].ID)
	}
	return out, total, nil
}

func (s *Service) attachmentsBy(ctx context.Context, where string, arg any) []Attachment {
	rows, err := s.pool.Query(ctx, `SELECT t.attachment_id, t.app_id, t.review_id, t.file_name, t.mime, t.size_bytes, t.sha256, t.storage_key, t.uploaded_by, u.display_name, t.created_at
		FROM app_attachments t JOIN users u ON u.user_id=t.uploaded_by `+where+` ORDER BY t.created_at DESC`, arg)
	if err != nil {
		return []Attachment{}
	}
	defer rows.Close()
	out := []Attachment{}
	for rows.Next() {
		var a Attachment
		if rows.Scan(&a.ID, &a.AppID, &a.ReviewID, &a.FileName, &a.Mime, &a.SizeBytes, &a.Sha256, &a.StorageKey, &a.UploadedBy, &a.UploadedByName, &a.CreatedAt) == nil {
			out = append(out, a)
		}
	}
	return out
}

func (s *Service) ListAttachments(ctx context.Context, appID string) []Attachment {
	return s.attachmentsBy(ctx, `WHERE t.app_id=$1`, appID)
}

func (s *Service) GetAttachment(ctx context.Context, id string) (*Attachment, error) {
	var a Attachment
	err := s.pool.QueryRow(ctx, `SELECT t.attachment_id, t.app_id, t.review_id, t.file_name, t.mime, t.size_bytes, t.sha256, t.storage_key, t.uploaded_by, u.display_name, t.created_at
		FROM app_attachments t JOIN users u ON u.user_id=t.uploaded_by WHERE t.attachment_id=$1`, id).
		Scan(&a.ID, &a.AppID, &a.ReviewID, &a.FileName, &a.Mime, &a.SizeBytes, &a.Sha256, &a.StorageKey, &a.UploadedBy, &a.UploadedByName, &a.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, platform.NotFound("附件不存在")
		}
		return nil, err
	}
	return &a, nil
}

type DecisionInput struct {
	Decision        string     `json:"decision"`
	Comment         string     `json:"comment"`
	ListedExpiresAt *time.Time `json:"listedExpiresAt"`
}

type DecisionResult struct {
	Review         *Review `json:"review"`
	ClientID       string  `json:"clientId,omitempty"`
	ClientSecret   string  `json:"clientSecret,omitempty"`
	GeneratedClient bool   `json:"generatedClient,omitempty"`
}

func (s *Service) DecideReview(ctx context.Context, actor *platform.AuthUser, reviewID string, in DecisionInput) (*DecisionResult, error) {
	if in.Decision != "approve" && in.Decision != "reject" {
		return nil, platform.Validation("审核决定只能是 approve 或 reject")
	}
	if in.Decision == "reject" && strings.TrimSpace(in.Comment) == "" {
		return nil, platform.Validation("驳回必须填写原因")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var appID, actionType, status string
	var snapshotRaw []byte
	err = tx.QueryRow(ctx, `SELECT app_id, action_type, status, snapshot FROM app_reviews WHERE review_id=$1 FOR UPDATE`, reviewID).
		Scan(&appID, &actionType, &status, &snapshotRaw)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, platform.NotFound("审核记录不存在")
		}
		return nil, err
	}
	if status != "pending" {
		return nil, platform.Conflict("该申请已处理，请刷新后重试")
	}
	var appStatus, appName, appAuthMode string
	var appSlug string
	if err := tx.QueryRow(ctx, `SELECT status, name, auth_mode, slug FROM applications WHERE app_id=$1 FOR UPDATE`, appID).Scan(&appStatus, &appName, &appAuthMode, &appSlug); err != nil {
		return nil, err
	}

	res := &DecisionResult{}
	if in.Decision == "reject" {
		if _, err := tx.Exec(ctx, `UPDATE app_reviews SET status='rejected', reviewer_id=$2, decision_comment=$3, decided_at=now() WHERE review_id=$1`,
			reviewID, actor.ID, in.Comment); err != nil {
			return nil, err
		}
		if appStatus == "pending" {
			if _, err := tx.Exec(ctx, `UPDATE applications SET status='rejected', updated_at=now() WHERE app_id=$1`, appID); err != nil {
				return nil, err
			}
		}
	} else {
		var expiresAt *time.Time
		switch actionType {
		case "new":
			if appAuthMode == "listed" {
				t := listedExpiry(s.settings.GetInt(ctx, "listed.default_days"), in.ListedExpiresAt)
				expiresAt = &t
			}
			if _, err := tx.Exec(ctx, `UPDATE applications SET status='published', published_at=now(), listed_expires_at=$2, updated_at=now() WHERE app_id=$1`, appID, expiresAt); err != nil {
				return nil, err
			}
			if appAuthMode == "sso" {
				clientID, secret, created, err := s.ensureClientTx(ctx, tx, appID, appName, snapshotRaw)
				if err != nil {
					return nil, err
				}
				res.ClientID, res.ClientSecret, res.GeneratedClient = clientID, secret, created
			}
		case "renew":
			if appAuthMode != "listed" {
				return nil, platform.Conflict("应用已不是仅登记模式")
			}
			t := listedExpiry(s.settings.GetInt(ctx, "listed.default_days"), in.ListedExpiresAt)
			expiresAt = &t
			if _, err := tx.Exec(ctx, `UPDATE applications SET status='published', listed_expires_at=$2, updated_at=now() WHERE app_id=$1`, appID, expiresAt); err != nil {
				return nil, err
			}
		case "to_sso":
			if _, err := tx.Exec(ctx, `UPDATE applications SET auth_mode='sso', status='published', listed_expires_at=NULL, updated_at=now() WHERE app_id=$1`, appID); err != nil {
				return nil, err
			}
			clientID, secret, created, err := s.ensureClientTx(ctx, tx, appID, appName, snapshotRaw)
			if err != nil {
				return nil, err
			}
			res.ClientID, res.ClientSecret, res.GeneratedClient = clientID, secret, created
		case "change":
			if appStatus != "published" && appStatus != "maintenance" {
				return nil, platform.Conflict("应用当前状态不允许应用变更")
			}
			var snap struct {
				Changes *AppChanges `json:"changes"`
			}
			if err := json.Unmarshal(snapshotRaw, &snap); err != nil || snap.Changes == nil {
				return nil, platform.Validation("变更申请快照无效")
			}
			if err := s.applyChangesTx(ctx, tx, appID, snap.Changes); err != nil {
				return nil, err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE app_reviews SET status='approved', reviewer_id=$2, decision_comment=$3, listed_expires_at_after=$4, decided_at=now() WHERE review_id=$1`,
			reviewID, actor.ID, nullIfEmpty(in.Comment), expiresAt); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	action := "app.review_" + in.Decision
	_ = s.audit.Log(ctx, audit.Entry{ActorID: actor.ID, Action: action, TargetType: "application", TargetID: appID,
		Detail: map[string]any{"reviewId": reviewID, "actionType": actionType, "comment": in.Comment}})
	r, err := s.GetReview(ctx, reviewID)
	if err != nil {
		return nil, err
	}
	res.Review = r
	return res, nil
}

func nullIfEmpty(s string) *string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return &s
}

func listedExpiry(defaultDays int, override *time.Time) time.Time {
	if override != nil {
		return override.UTC()
	}
	if defaultDays <= 0 {
		defaultDays = 90
	}
	return time.Now().UTC().AddDate(0, 0, defaultDays)
}

func hashSecret(secret string) string {
	h := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(h[:])
}

func randomToken(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// ensureClientTx creates or updates the OAuth client for an SSO app.
// It returns the plaintext secret only when a new client was created.
func (s *Service) ensureClientTx(ctx context.Context, tx pgx.Tx, appID, appName string, snapshotRaw []byte) (clientID, secret string, created bool, err error) {
	var snap struct {
		RedirectURIs []string `json:"redirectUris"`
		LogoutURIs   []string `json:"logoutUris"`
	}
	_ = json.Unmarshal(snapshotRaw, &snap)
	if snap.RedirectURIs == nil {
		snap.RedirectURIs = []string{}
	}
	if snap.LogoutURIs == nil {
		snap.LogoutURIs = []string{}
	}
	redirects, _ := json.Marshal(snap.RedirectURIs)
	logouts, _ := json.Marshal(snap.LogoutURIs)
	err = tx.QueryRow(ctx, `SELECT client_id FROM app_clients WHERE app_id=$1 FOR UPDATE`, appID).Scan(&clientID)
	if err == nil {
		if _, err := tx.Exec(ctx, `UPDATE app_clients SET redirect_uris=$2::jsonb, post_logout_redirect_uris=$3::jsonb, updated_at=now() WHERE client_id=$1`,
			clientID, string(redirects), string(logouts)); err != nil {
			return "", "", false, err
		}
		return clientID, "", false, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", "", false, err
	}
	clientID = "va_" + randomHex(10)
	secret = randomToken(32)
	_, err = tx.Exec(ctx, `INSERT INTO app_clients(client_id, app_id, secret_hash, redirect_uris, post_logout_redirect_uris)
		VALUES ($1,$2,$3,$4::jsonb,$5::jsonb)`, clientID, appID, hashSecret(secret), string(redirects), string(logouts))
	if err != nil {
		var pe *pgconn.PgError
		if errors.As(err, &pe) && pe.Code == "23505" {
			return "", "", false, platform.Conflict("该应用已存在凭证配置")
		}
		return "", "", false, err
	}
	return clientID, secret, true, nil
}

// ResetCredentials regenerates the client secret for an SSO app, creating the client if needed.
func (s *Service) ResetCredentials(ctx context.Context, actor *platform.AuthUser, appID string) (clientID, secret string, err error) {
	app, err := s.GetApp(ctx, appID)
	if err != nil {
		return "", "", err
	}
	if !actor.IsAdmin() && !app.hasOwner(actor.ID) {
		return "", "", platform.Forbidden("只能管理自己负责的应用凭证")
	}
	if app.AuthMode != "sso" {
		return "", "", platform.Conflict("只有 SSO 接入的应用才有客户端凭证")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", "", err
	}
	defer tx.Rollback(ctx)
	secret = randomToken(32)
	err = tx.QueryRow(ctx, `SELECT client_id FROM app_clients WHERE app_id=$1 FOR UPDATE`, appID).Scan(&clientID)
	if errors.Is(err, pgx.ErrNoRows) {
		clientID = "va_" + randomHex(10)
		_, err = tx.Exec(ctx, `INSERT INTO app_clients(client_id, app_id, secret_hash) VALUES ($1,$2,$3)`, clientID, appID, hashSecret(secret))
	} else if err == nil {
		_, err = tx.Exec(ctx, `UPDATE app_clients SET secret_hash=$2, status='active', updated_at=now() WHERE client_id=$1`, clientID, hashSecret(secret))
	}
	if err != nil {
		return "", "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", "", err
	}
	_ = s.audit.Log(ctx, audit.Entry{ActorID: actor.ID, Action: "app.credentials_reset", TargetType: "application", TargetID: appID, Detail: map[string]any{"clientId": clientID}})
	return clientID, secret, nil
}

// UpdateClientCallbacks updates redirect/logout whitelists for an SSO app.
func (s *Service) UpdateClientCallbacks(ctx context.Context, actor *platform.AuthUser, appID string, redirects, logouts []string) error {
	app, err := s.GetApp(ctx, appID)
	if err != nil {
		return err
	}
	if !actor.IsAdmin() && !app.hasOwner(actor.ID) {
		return platform.Forbidden("只能管理自己负责的应用")
	}
	clean, err := cleanRedirectURIs(redirects)
	if err != nil {
		return err
	}
	if len(clean) == 0 {
		return platform.Validation("至少需要一个登录回调地址")
	}
	logoutsClean, err := cleanGenericURIs(logouts)
	if err != nil {
		return err
	}
	rj, _ := json.Marshal(clean)
	lj, _ := json.Marshal(logoutsClean)
	_, err = s.pool.Exec(ctx, `UPDATE app_clients SET redirect_uris=$2::jsonb, post_logout_redirect_uris=$3::jsonb, updated_at=now() WHERE app_id=$1`, appID, string(rj), string(lj))
	return err
}

// SetStatus performs an admin lifecycle transition.
func (s *Service) SetStatus(ctx context.Context, actor *platform.AuthUser, appID, target, reason string) error {
	if !actor.IsAdmin() {
		return platform.Forbidden("只有管理员可以变更应用状态")
	}
	app, err := s.GetApp(ctx, appID)
	if err != nil {
		return err
	}
	allowed := map[string]map[string]bool{
		"published":   {"maintenance": true, "offline": true, "archived": true},
		"maintenance": {"published": true, "offline": true, "archived": true},
		"offline":     {"archived": true, "published": true},
		"expired":     {"archived": true},
		"rejected":    {"archived": true},
		"draft":       {"archived": true},
		"pending":     {},
		"archived":    {},
	}
	if !allowed[app.Status][target] {
		return platform.Conflict(fmt.Sprintf("不能从「%s」变更为「%s」", statusLabel(app.Status), statusLabel(target)))
	}
	_, err = s.pool.Exec(ctx, `UPDATE applications SET status=$2,
		offline_at = CASE WHEN $2 IN ('offline','archived') THEN now() ELSE offline_at END,
		archived_at = CASE WHEN $2='archived' THEN now() ELSE archived_at END,
		published_at = CASE WHEN $2='published' AND published_at IS NULL THEN now() ELSE published_at END,
		updated_at=now() WHERE app_id=$1`, appID, target)
	if err != nil {
		return err
	}
	_ = s.audit.Log(ctx, audit.Entry{ActorID: actor.ID, Action: "app.status_changed", TargetType: "application", TargetID: appID,
		Detail: map[string]any{"from": app.Status, "to": target, "reason": reason}})
	return nil
}

func statusLabel(s string) string {
	switch s {
	case "draft":
		return "草稿"
	case "pending":
		return "待审核"
	case "rejected":
		return "已驳回"
	case "published":
		return "已发布"
	case "maintenance":
		return "维护中"
	case "offline":
		return "已下线"
	case "expired":
		return "已过期"
	case "archived":
		return "已归档"
	}
	return s
}

// ExpireListed moves published listed apps past their expiry to expired and returns their names.
func (s *Service) ExpireListed(ctx context.Context) ([]string, error) {
	rows, err := s.pool.Query(ctx, `UPDATE applications SET status='expired', updated_at=now()
		WHERE status='published' AND auth_mode='listed' AND listed_expires_at IS NOT NULL AND listed_expires_at <= now()
		RETURNING app_id, name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var id, name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		names = append(names, name)
		_ = s.audit.Log(ctx, audit.Entry{ActorType: "system", Action: "app.listed_expired", TargetType: "application", TargetID: id, Detail: map[string]any{"name": name}})
	}
	return names, rows.Err()
}
