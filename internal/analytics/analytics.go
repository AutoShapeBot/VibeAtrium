package analytics

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Service struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

// Record appends a portal access event. Errors are intentionally returned; callers may ignore them.
func (s *Service) Record(ctx context.Context, appID, userID, deptID, result string) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO usage_events(app_id, user_id, dept_id, result, source) VALUES ($1,$2,$3,$4,'portal')`,
		appID, userID, nullIfEmpty(deptID), result)
	return err
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}
