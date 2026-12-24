// Package manual is the in-product documentation library.
//
// Articles live as markdown in docs/manual/<slug>.md (embedded via package docs)
// and metadata/role visibility is declared here, so guides can be read by both
// people (through /help) and LLM agents (through /api/v1/manuals).
package manual

import (
	"fmt"
	"io/fs"
	"sort"

	"github.com/AutoShapeBot/VibeAtrium/docs"
)

// Audience roles:
//   "user"           – every logged-in user (all accounts have the baseline user role)
//   "auditor"        – read-only auditors
//   "platform_admin" – platform administrators
//
// Administrators can read every article (see CanAccess).
const (
	RoleUser    = "user"
	RoleAuditor = "auditor"
	RoleAdmin   = "platform_admin"
)

type Article struct {
	Slug     string   `json:"slug"`
	Title    string   `json:"title"`
	Summary  string   `json:"summary"`
	Audience []string `json:"audience"`
	Order    int      `json:"order"`
	Tags     []string `json:"tags"`
	Updated  string   `json:"updated"`
	Body     string   `json:"-"`
}

type spec struct {
	Slug     string
	Title    string
	Summary  string
	Audience []string
	Order    int
	Tags     []string
	Updated  string
}

var catalog = []spec{
	{
		Slug:     "user-guide",
		Title:    "门户使用指南（普通用户）",
		Summary:  "登录与退出、看板与搜索、SSO / 仅登记标识、可见范围、进入应用失败怎么办。",
		Audience: []string{RoleUser},
		Order:    1,
		Tags:     []string{"入门", "看板"},
		Updated:  "2026-12-24",
	},
	{
		Slug:     "app-owner-guide",
		Title:    "应用负责人指引（申请、续期与变更）",
		Summary:  "选择接入方式、填写申请与上传申请表附件、审核状态、续期、升级 SSO、申请变更、处置回调与密钥。",
		Audience: []string{RoleUser},
		Order:    2,
		Tags:     []string{"应用", "审核"},
		Updated:  "2026-12-24",
	},
	{
		Slug:     "admin-guide",
		Title:    "平台管理员手册",
		Summary:  "审核决定、应用状态与可见范围、用户与导入、组织与班级的编辑/停用/删除、系统设置、签名密钥。",
		Audience: []string{RoleAdmin},
		Order:    3,
		Tags:     []string{"管理", "组织"},
		Updated:  "2026-12-24",
	},
	{
		Slug:     "auditor-guide",
		Title:    "审计员手册（只读）",
		Summary:  "审计员可见范围、只读限制、审计日志字段与常用审计动作说明、日常检查建议。",
		Audience: []string{RoleAuditor},
		Order:    4,
		Tags:     []string{"审计", "合规"},
		Updated:  "2026-12-24",
	},
	{
		Slug:     "integration-guide",
		Title:    "应用接入与开发指引（OIDC / API）",
		Summary:  "OIDC 端点、授权码 + PKCE、scope/claims、令牌生命周期、示例代码、排障、开放 API 与机器可读文档入口。",
		Audience: []string{RoleUser},
		Order:    5,
		Tags:     []string{"开发", "OIDC", "API"},
		Updated:  "2026-12-24",
	},
}

// Library holds loaded manual articles.
type Library struct {
	articles []Article
	bySlug   map[string]Article
}

// New loads and validates all embedded articles.
func New() (*Library, error) {
	l := &Library{bySlug: make(map[string]Article, len(catalog))}
	fsys := docs.ManualFS()
	for _, c := range catalog {
		if c.Slug == "" || c.Title == "" {
			return nil, fmt.Errorf("manual metadata incomplete: %+v", c)
		}
		if _, dup := l.bySlug[c.Slug]; dup {
			return nil, fmt.Errorf("duplicate manual slug: %s", c.Slug)
		}
		b, err := fs.ReadFile(fsys, c.Slug+".md")
		if err != nil {
			return nil, fmt.Errorf("manual %s: %w", c.Slug, err)
		}
		a := Article{
			Slug: c.Slug, Title: c.Title, Summary: c.Summary, Audience: c.Audience,
			Order: c.Order, Tags: c.Tags, Updated: c.Updated, Body: string(b),
		}
		l.articles = append(l.articles, a)
		l.bySlug[c.Slug] = a
	}
	sort.SliceStable(l.articles, func(i, j int) bool { return l.articles[i].Order < l.articles[j].Order })
	return l, nil
}

// CanAccess reports whether any of the user's roles may read the article.
// Administrators can always read everything.
func CanAccess(a Article, roles []string) bool {
	for _, r := range roles {
		if r == RoleAdmin {
			return true
		}
	}
	for _, want := range a.Audience {
		for _, r := range roles {
			if r == want {
				return true
			}
		}
	}
	return false
}

// Visible returns the metadata of articles readable by roles, in display order.
func (l *Library) Visible(roles []string) []Article {
	out := make([]Article, 0, len(l.articles))
	for _, a := range l.articles {
		if CanAccess(a, roles) {
			out = append(out, a)
		}
	}
	return out
}

// Get returns an article by slug.
func (l *Library) Get(slug string) (Article, bool) {
	a, ok := l.bySlug[slug]
	return a, ok
}

// All returns every article (used by tests/tools).
func (l *Library) All() []Article {
	out := make([]Article, len(l.articles))
	copy(out, l.articles)
	return out
}
