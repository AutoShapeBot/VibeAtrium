package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AutoShapeBot/VibeAtrium/internal/audit"
	"github.com/AutoShapeBot/VibeAtrium/internal/platform"
	"github.com/AutoShapeBot/VibeAtrium/internal/settings"
)

var slugRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,40}$`)

type Service struct {
	pool     *pgxpool.Pool
	storage  *platform.LocalStorage
	settings *settings.Service
	audit    *audit.Service
}

func New(pool *pgxpool.Pool, storage *platform.LocalStorage, st *settings.Service, au *audit.Service) *Service {
	return &Service{pool: pool, storage: storage, settings: st, audit: au}
}

type Owner struct {
	UserID      string `json:"userId"`
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
	IsPrimary   bool   `json:"isPrimary"`
}

type Application struct {
	ID              string     `json:"id"`
	Slug            string     `json:"slug"`
	Name            string     `json:"name"`
	Summary         string     `json:"summary"`
	Icon            string     `json:"icon"`
	EntryURL        string     `json:"entryUrl"`
	DeptID          string     `json:"deptId"`
	DeptName        string     `json:"deptName"`
	AuthMode        string     `json:"authMode"`
	Status          string     `json:"status"`
	Category        string     `json:"category"`
	Tags            []string   `json:"tags"`
	Environment     string     `json:"environment"`
	ListedExpiresAt *time.Time `json:"listedExpiresAt"`
	PublishedAt     *time.Time `json:"publishedAt"`
	OfflineAt       *time.Time `json:"offlineAt"`
	ArchivedAt      *time.Time `json:"archivedAt"`
	Contact         string     `json:"contact"`
	Description     string     `json:"description"`
	CreatedBy       string     `json:"createdBy"`
	CreatedAt       time.Time  `json:"createdAt"`
	UpdatedAt       time.Time  `json:"updatedAt"`
	Owners          []Owner    `json:"owners"`
	ClientID        string     `json:"clientId"`
	RedirectURIs    []string   `json:"redirectUris"`
	RemainingDays   *int       `json:"remainingDays"`
	PendingReviewID string     `json:"pendingReviewId"`
}

type AppInput struct {
	Slug        string   `json:"slug"`
	Name        string   `json:"name"`
	Summary     string   `json:"summary"`
	Icon        string   `json:"icon"`
	EntryURL    string   `json:"entryUrl"`
	DeptID      string   `json:"deptId"`
	AuthMode    string   `json:"authMode"`
	Category    string   `json:"category"`
	Tags        []string `json:"tags"`
	Environment string   `json:"environment"`
	Contact     string   `json:"contact"`
	Description string   `json:"description"`
}

func validateURL(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return platform.Validation("入口 URL 不能为空")
	}
	u, err := parseURL(raw)
	if err != nil {
		return platform.Validation("入口 URL 不是合法地址")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return platform.Validation("入口 URL 仅支持 http/https")
	}
	if u.Host == "" {
		return platform.Validation("入口 URL 缺少主机名")
	}
	if u.User != nil {
		return platform.Validation("入口 URL 不允许包含用户名密码")
	}
	host := strings.ToLower(u.Hostname())
	if host == "169.254.169.254" || host == "metadata.google.internal" {
		return platform.Validation("入口 URL 不允许指向元数据地址")
	}
	return nil
}

func (s *Service) CreateApp(ctx context.Context, actor *platform.AuthUser, in AppInput) (*Application, error) {
	in.Slug = strings.ToLower(strings.TrimSpace(in.Slug))
	in.Name = strings.TrimSpace(in.Name)
	if !slugRe.MatchString(in.Slug) {
		return nil, platform.Validation("slug 需为 2-41 位小写字母、数字或中划线，且以字母数字开头")
	}
	if in.Name == "" {
		return nil, platform.Validation("应用名称不能为空")
	}
	if err := validateURL(in.EntryURL); err != nil {
		return nil, err
	}
	if in.AuthMode == "" {
		in.AuthMode = "listed"
	}
	if in.AuthMode != "listed" && in.AuthMode != "sso" {
		return nil, platform.Validation("接入方式只能是 listed 或 sso")
	}
	if in.DeptID == "" {
		return nil, platform.Validation("归属部门不能为空")
	}
	if in.Environment == "" {
		in.Environment = "prod"
	}
	if in.Tags == nil {
		in.Tags = []string{}
	}
	var appID string
	err := s.pool.QueryRow(ctx, `INSERT INTO applications(slug, name, summary, icon, entry_url, dept_id, auth_mode, status, category, tags, environment, contact, description, created_by)
		VALUES ($1,$2,$3,NULLIF($4,''),$5,$6,$7,'draft',NULLIF($8,''),$9,$10,NULLIF($11,''),NULLIF($12,''),$13) RETURNING app_id`,
		in.Slug, in.Name, in.Summary, in.Icon, in.EntryURL, in.DeptID, in.AuthMode, in.Category, in.Tags, in.Environment, in.Contact, in.Description, actor.ID).Scan(&appID)
	if err != nil {
		var pe *pgconn.PgError
		if errors.As(err, &pe) && pe.Code == "23505" {
			return nil, platform.Conflict("slug 已被占用")
		}
		if errors.As(err, &pe) && pe.Code == "23503" {
			return nil, platform.Validation("归属部门不存在")
		}
		return nil, err
	}
	if _, err := s.pool.Exec(ctx, `INSERT INTO app_owners(app_id, user_id, is_primary) VALUES ($1,$2,true) ON CONFLICT DO NOTHING`, appID, actor.ID); err != nil {
		return nil, err
	}
	if _, err := s.pool.Exec(ctx, `INSERT INTO app_grants(app_id, subject_type, subject_id, created_by) VALUES ($1,'all',NULL,$2)`, appID, actor.ID); err != nil {
		return nil, err
	}
	_ = s.audit.Log(ctx, audit.Entry{ActorID: actor.ID, Action: "app.created", TargetType: "application", TargetID: appID, Detail: map[string]any{"slug": in.Slug, "authMode": in.AuthMode}})
	return s.GetApp(ctx, appID)
}

type AppUpdate struct {
	Name        *string  `json:"name"`
	Summary     *string  `json:"summary"`
	Icon        *string  `json:"icon"`
	EntryURL    *string  `json:"entryUrl"`
	DeptID      *string  `json:"deptId"`
	AuthMode    *string  `json:"authMode"`
	Category    *string  `json:"category"`
	Tags        []string `json:"tags"`
	Environment *string  `json:"environment"`
	Contact     *string  `json:"contact"`
	Description *string  `json:"description"`
}

func (s *Service) UpdateApp(ctx context.Context, actor *platform.AuthUser, id string, in AppUpdate) (*Application, error) {
	app, err := s.GetApp(ctx, id)
	if err != nil {
		return nil, err
	}
	if !actor.IsAdmin() && !app.hasOwner(actor.ID) {
		return nil, platform.Forbidden("只能修改自己负责的应用")
	}
	if app.Status != "draft" && app.Status != "rejected" {
		return nil, platform.Conflict("已提交或已发布的应用不能直接修改；续期或升级 SSO 请重新提交申请")
	}
	if in.Name != nil {
		app.Name = strings.TrimSpace(*in.Name)
	}
	if in.Summary != nil {
		app.Summary = *in.Summary
	}
	if in.Icon != nil {
		app.Icon = *in.Icon
	}
	if in.EntryURL != nil {
		if err := validateURL(*in.EntryURL); err != nil {
			return nil, err
		}
		app.EntryURL = strings.TrimSpace(*in.EntryURL)
	}
	if in.DeptID != nil && *in.DeptID != "" {
		app.DeptID = *in.DeptID
	}
	if in.AuthMode != nil && *in.AuthMode != "" {
		if *in.AuthMode != "listed" && *in.AuthMode != "sso" {
			return nil, platform.Validation("接入方式只能是 listed 或 sso")
		}
		app.AuthMode = *in.AuthMode
	}
	if in.Category != nil {
		app.Category = *in.Category
	}
	if in.Tags != nil {
		app.Tags = in.Tags
	}
	if in.Environment != nil && *in.Environment != "" {
		app.Environment = *in.Environment
	}
	if in.Contact != nil {
		app.Contact = *in.Contact
	}
	if in.Description != nil {
		app.Description = *in.Description
	}
	if app.Name == "" {
		return nil, platform.Validation("应用名称不能为空")
	}
	_, err = s.pool.Exec(ctx, `UPDATE applications SET name=$2, summary=$3, icon=NULLIF($4,''), entry_url=$5, dept_id=$6, auth_mode=$7,
		category=NULLIF($8,''), tags=$9, environment=$10, contact=NULLIF($11,''), description=NULLIF($12,''), updated_at=now() WHERE app_id=$1`,
		id, app.Name, app.Summary, app.Icon, app.EntryURL, app.DeptID, app.AuthMode, app.Category, app.Tags, app.Environment, app.Contact, app.Description)
	if err != nil {
		return nil, err
	}
	return s.GetApp(ctx, id)
}

func (a *Application) hasOwner(userID string) bool {
	for _, o := range a.Owners {
		if o.UserID == userID {
			return true
		}
	}
	return false
}

const appSelect = `SELECT a.app_id, a.slug, a.name, a.summary, COALESCE(a.icon,''), a.entry_url, a.dept_id, d.name,
	a.auth_mode, a.status, COALESCE(a.category,''), a.tags, a.environment, a.listed_expires_at,
	a.published_at, a.offline_at, a.archived_at, COALESCE(a.contact,''), COALESCE(a.description,''),
	a.created_by, a.created_at, a.updated_at
	FROM applications a JOIN departments d ON d.dept_id=a.dept_id`

func (s *Service) scanApp(row pgx.Row) (*Application, error) {
	var a Application
	err := row.Scan(&a.ID, &a.Slug, &a.Name, &a.Summary, &a.Icon, &a.EntryURL, &a.DeptID, &a.DeptName,
		&a.AuthMode, &a.Status, &a.Category, &a.Tags, &a.Environment, &a.ListedExpiresAt,
		&a.PublishedAt, &a.OfflineAt, &a.ArchivedAt, &a.Contact, &a.Description,
		&a.CreatedBy, &a.CreatedAt, &a.UpdatedAt)
	if err != nil {
		return nil, err
	}
	if a.Tags == nil {
		a.Tags = []string{}
	}
	a.Owners = []Owner{}
	a.RedirectURIs = []string{}
	return &a, nil
}

func (s *Service) GetApp(ctx context.Context, id string) (*Application, error) {
	a, err := s.scanApp(s.pool.QueryRow(ctx, appSelect+` WHERE a.app_id=$1`, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, platform.NotFound("应用不存在")
		}
		return nil, err
	}
	s.hydrate(ctx, a)
	return a, nil
}

func (s *Service) hydrate(ctx context.Context, a *Application) {
	rows, _ := s.pool.Query(ctx, `SELECT o.user_id, u.username, u.display_name, o.is_primary FROM app_owners o JOIN users u ON u.user_id=o.user_id WHERE o.app_id=$1 ORDER BY o.is_primary DESC`, a.ID)
	if rows != nil {
		defer rows.Close()
		for rows.Next() {
			var o Owner
			if rows.Scan(&o.UserID, &o.Username, &o.DisplayName, &o.IsPrimary) == nil {
				a.Owners = append(a.Owners, o)
			}
		}
	}
	var redirects, logouts []byte
	err := s.pool.QueryRow(ctx, `SELECT client_id, redirect_uris, post_logout_redirect_uris FROM app_clients WHERE app_id=$1`, a.ID).Scan(&a.ClientID, &redirects, &logouts)
	if err == nil {
		_ = json.Unmarshal(redirects, &a.RedirectURIs)
	}
	if a.ListedExpiresAt != nil {
		days := int(time.Until(*a.ListedExpiresAt).Hours() / 24)
		a.RemainingDays = &days
	}
	_ = s.pool.QueryRow(ctx, `SELECT review_id FROM app_reviews WHERE app_id=$1 AND status='pending' ORDER BY submitted_at DESC LIMIT 1`, a.ID).Scan(&a.PendingReviewID)
}

type AppFilter struct {
	OwnerID     string
	Status      string
	AuthMode    string
	Q           string
	ExpiringDay int // only for listed published apps expiring within N days
	Page        int
	PageSize    int
}

func (s *Service) ListApps(ctx context.Context, f AppFilter) ([]Application, int, error) {
	if f.Page < 1 {
		f.Page = 1
	}
	if f.PageSize < 1 {
		f.PageSize = 20
	}
	where := ` WHERE 1=1`
	args := []any{}
	add := func(cond string, v any) {
		args = append(args, v)
		where += " AND " + cond + " $" + itoa(len(args))
	}
	if f.OwnerID != "" {
		add(`EXISTS (SELECT 1 FROM app_owners o WHERE o.app_id=a.app_id AND o.user_id=`, f.OwnerID)
		where += ")"
	}
	if f.Status != "" {
		add("a.status =", f.Status)
	}
	if f.AuthMode != "" {
		add("a.auth_mode =", f.AuthMode)
	}
	if f.Q != "" {
		args = append(args, f.Q)
		n := "$" + itoa(len(args))
		where += ` AND (a.name ILIKE '%'||` + n + `::text||'%' OR a.slug ILIKE '%'||` + n + `::text||'%' OR a.summary ILIKE '%'||` + n + `::text||'%')`
	}
	if f.ExpiringDay > 0 {
		args = append(args, f.ExpiringDay)
		where += ` AND a.status='published' AND a.auth_mode='listed' AND a.listed_expires_at IS NOT NULL AND a.listed_expires_at <= now() + make_interval(days => $` + itoa(len(args)) + `)`
	}
	var total int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM applications a `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args = append(args, f.PageSize, (f.Page-1)*f.PageSize)
	rows, err := s.pool.Query(ctx, appSelect+where+` ORDER BY a.updated_at DESC LIMIT $`+itoa(len(args)-1)+` OFFSET $`+itoa(len(args)), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []Application{}
	for rows.Next() {
		a, err := s.scanApp(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *a)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	for i := range out {
		s.hydrate(ctx, &out[i])
	}
	return out, total, nil
}

func (s *Service) ListExpiring(ctx context.Context, days int) ([]Application, error) {
	apps, _, err := s.ListApps(ctx, AppFilter{ExpiringDay: days, Page: 1, PageSize: 100})
	return apps, err
}

func (s *Service) CanManage(actor *platform.AuthUser, app *Application) bool {
	return actor.IsAdmin() || actor.HasRole("auditor") || app.hasOwner(actor.ID)
}

func itoa(n int) string { return fmt.Sprintf("%d", n) }
