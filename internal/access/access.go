package access

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AutoShapeBot/VibeAtrium/internal/catalog"
	"github.com/AutoShapeBot/VibeAtrium/internal/platform"
)

type Service struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

type grantRow struct {
	appID       string
	subjectType string
	subjectID   string
}

// Descendants returns the user's department plus all descendant departments.
func (s *Service) Descendants(ctx context.Context, deptID string) (map[string]bool, error) {
	out := map[string]bool{}
	if deptID == "" {
		return out, nil
	}
	rows, err := s.pool.Query(ctx, `WITH RECURSIVE tree AS (
		SELECT dept_id FROM departments WHERE dept_id=$1
		UNION ALL
		SELECT d.dept_id FROM departments d JOIN tree t ON d.parent_id=t.dept_id
	) SELECT dept_id FROM tree`, deptID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

func (s *Service) grantsFor(ctx context.Context, appIDs []string) ([]grantRow, error) {
	if len(appIDs) == 0 {
		return nil, nil
	}
	rows, err := s.pool.Query(ctx, `SELECT app_id, subject_type, COALESCE(subject_id::text,'') FROM app_grants WHERE app_id = ANY($1)`, appIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []grantRow
	for rows.Next() {
		var g grantRow
		if err := rows.Scan(&g.appID, &g.subjectType, &g.subjectID); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// VisibleApps filters apps down to those the user is allowed to see.
// Admins and auditors see everything. Grants combine with OR semantics.
func (s *Service) VisibleApps(ctx context.Context, user *platform.AuthUser, apps []catalog.Application) ([]catalog.Application, error) {
	if user.IsAdmin() || user.HasRole("auditor") {
		return apps, nil
	}
	if len(apps) == 0 {
		return apps, nil
	}
	desc, err := s.Descendants(ctx, user.DeptID)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(apps))
	for _, a := range apps {
		ids = append(ids, a.ID)
	}
	grants, err := s.grantsFor(ctx, ids)
	if err != nil {
		return nil, err
	}
	allowed := map[string]bool{}
	for _, g := range grants {
		switch g.subjectType {
		case "all":
			allowed[g.appID] = true
		case "department":
			if desc[g.subjectID] {
				allowed[g.appID] = true
			}
		case "user":
			if g.subjectID == user.ID {
				allowed[g.appID] = true
			}
		}
	}
	out := make([]catalog.Application, 0, len(apps))
	for _, a := range apps {
		if allowed[a.ID] {
			out = append(out, a)
		}
	}
	return out, nil
}

// CanView reports whether user can see the given app.
func (s *Service) CanView(ctx context.Context, user *platform.AuthUser, app *catalog.Application) (bool, error) {
	if user.IsAdmin() || user.HasRole("auditor") {
		return true, nil
	}
	desc, err := s.Descendants(ctx, user.DeptID)
	if err != nil {
		return false, err
	}
	grants, err := s.pool.Query(ctx, `SELECT subject_type, COALESCE(subject_id::text,'') FROM app_grants WHERE app_id=$1`, app.ID)
	if err != nil {
		return false, err
	}
	defer grants.Close()
	for grants.Next() {
		var typ, sid string
		if err := grants.Scan(&typ, &sid); err != nil {
			return false, err
		}
		switch typ {
		case "all":
			return true, nil
		case "department":
			if desc[sid] {
				return true, nil
			}
		case "user":
			if sid == user.ID {
				return true, nil
			}
		}
	}
	return false, grants.Err()
}
