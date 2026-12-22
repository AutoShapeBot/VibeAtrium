package portal

import (
	"context"
	"log/slog"
	"sort"

	"github.com/AutoShapeBot/VibeAtrium/internal/access"
	"github.com/AutoShapeBot/VibeAtrium/internal/analytics"
	"github.com/AutoShapeBot/VibeAtrium/internal/catalog"
	"github.com/AutoShapeBot/VibeAtrium/internal/platform"
)

type Service struct {
	catalog   *catalog.Service
	access    *access.Service
	analytics *analytics.Service
}

func New(cat *catalog.Service, ac *access.Service, an *analytics.Service) *Service {
	return &Service{catalog: cat, access: ac, analytics: an}
}

type Board struct {
	SSO    []catalog.Application `json:"sso"`
	Listed []catalog.Application `json:"listed"`
	Total  int                   `json:"total"`
}

// Board returns published/maintenance apps visible to the user, split by auth mode.
func (s *Service) Board(ctx context.Context, user *platform.AuthUser, q, category string) (*Board, error) {
	published, _, err := s.catalog.ListApps(ctx, catalog.AppFilter{Status: "published", Q: q, Page: 1, PageSize: 500})
	if err != nil {
		return nil, err
	}
	maintenance, _, err := s.catalog.ListApps(ctx, catalog.AppFilter{Status: "maintenance", Q: q, Page: 1, PageSize: 500})
	if err != nil {
		return nil, err
	}
	all := append(published, maintenance...)
	visible, err := s.access.VisibleApps(ctx, user, all)
	if err != nil {
		return nil, err
	}
	b := &Board{SSO: []catalog.Application{}, Listed: []catalog.Application{}}
	for _, a := range visible {
		if category != "" && a.Category != category {
			continue
		}
		if a.AuthMode == "sso" {
			b.SSO = append(b.SSO, a)
		} else {
			b.Listed = append(b.Listed, a)
		}
	}
	sort.SliceStable(b.SSO, func(i, j int) bool { return b.SSO[i].Name < b.SSO[j].Name })
	sort.SliceStable(b.Listed, func(i, j int) bool { return b.Listed[i].Name < b.Listed[j].Name })
	b.Total = len(b.SSO) + len(b.Listed)
	return b, nil
}

// GetVisibleApp returns an app detail if it is launched and visible to the user.
func (s *Service) GetVisibleApp(ctx context.Context, user *platform.AuthUser, id string) (*catalog.Application, error) {
	app, err := s.catalog.GetApp(ctx, id)
	if err != nil {
		return nil, err
	}
	if app.Status != "published" && app.Status != "maintenance" {
		return nil, platform.NotFound("应用不存在或暂不可用")
	}
	ok, err := s.access.CanView(ctx, user, app)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, platform.NotFound("应用不存在或暂不可用")
	}
	return app, nil
}

// Launch validates visibility/status, records a usage event and returns the entry URL.
func (s *Service) Launch(ctx context.Context, user *platform.AuthUser, appID string) (string, error) {
	app, err := s.catalog.GetApp(ctx, appID)
	if err != nil {
		return "", err
	}
	deny := func(status int, code, msg string) error {
		_ = s.analytics.Record(ctx, app.ID, user.ID, user.DeptID, "denied")
		return &platform.Error{Status: status, Code: code, Message: msg}
	}
	switch app.Status {
	case "published", "maintenance":
	case "expired":
		return "", deny(409, "app_expired", "临时入口已过期，请联系负责人续期")
	case "offline", "archived":
		return "", deny(410, "app_offline", "该应用已下线")
	case "draft", "pending", "rejected":
		return "", deny(404, "not_found", "应用不存在或暂不可用")
	default:
		return "", deny(404, "not_found", "应用不存在或暂不可用")
	}
	ok, err := s.access.CanView(ctx, user, app)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", deny(403, "forbidden", "无权访问该应用")
	}
	if err := s.analytics.Record(ctx, app.ID, user.ID, user.DeptID, "success"); err != nil {
		slog.Warn("record usage failed", "err", err)
	}
	return app.EntryURL, nil
}
