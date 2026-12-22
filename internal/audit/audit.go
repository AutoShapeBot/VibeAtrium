package audit

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Entry struct {
	ActorType  string
	ActorID    string
	Action     string
	TargetType string
	TargetID   string
	Detail     map[string]any
	IP         string
	TraceID    string
}

type Log struct {
	ID         int64           `json:"id"`
	TS         time.Time       `json:"ts"`
	ActorType  string          `json:"actorType"`
	ActorID    string          `json:"actorId"`
	Action     string          `json:"action"`
	TargetType string          `json:"targetType"`
	TargetID   string          `json:"targetId"`
	Detail     json.RawMessage `json:"detail"`
	IP         string          `json:"ip"`
	TraceID    string          `json:"traceId"`
}

type Filter struct {
	Action     string
	TargetType string
	TargetID   string
	From, To   *time.Time
	Page       int
	PageSize   int
}

type Service struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

// Log appends an audit record. Audit rows are append-only.
func (s *Service) Log(ctx context.Context, e Entry) error {
	if e.ActorType == "" {
		e.ActorType = "user"
	}
	if e.Detail == nil {
		e.Detail = map[string]any{}
	}
	b, _ := json.Marshal(e.Detail)
	_, err := s.pool.Exec(ctx, `INSERT INTO audit_logs(actor_type, actor_id, action, target_type, target_id, detail, ip, trace_id)
		VALUES ($1,$2,$3,$4,$5,$6::jsonb,$7,$8)`,
		e.ActorType, nullEmpty(e.ActorID), e.Action, nullEmpty(e.TargetType), nullEmpty(e.TargetID), string(b), nullEmpty(e.IP), nullEmpty(e.TraceID))
	return err
}

func nullEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func (s *Service) List(ctx context.Context, f Filter) ([]Log, int, error) {
	if f.Page < 1 {
		f.Page = 1
	}
	if f.PageSize < 1 {
		f.PageSize = 20
	}
	where := "WHERE 1=1"
	args := []any{}
	add := func(cond string, v any) {
		args = append(args, v)
		where += " AND " + cond + "$" + itoa(len(args))
	}
	if f.Action != "" {
		add("action = ", f.Action)
	}
	if f.TargetType != "" {
		add("target_type = ", f.TargetType)
	}
	if f.TargetID != "" {
		add("target_id = ", f.TargetID)
	}
	if f.From != nil {
		add("ts >= ", *f.From)
	}
	if f.To != nil {
		add("ts <= ", *f.To)
	}
	var total int
	if err := s.pool.QueryRow(ctx, "SELECT count(*) FROM audit_logs "+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args = append(args, f.PageSize, (f.Page-1)*f.PageSize)
	rows, err := s.pool.Query(ctx, `SELECT log_id, ts, actor_type, COALESCE(actor_id::text,''), action, COALESCE(target_type,''), COALESCE(target_id,''), detail, COALESCE(ip,''), COALESCE(trace_id,'')
		FROM audit_logs `+where+` ORDER BY ts DESC, log_id DESC LIMIT $`+itoa(len(args)-1)+` OFFSET $`+itoa(len(args)), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []Log{}
	for rows.Next() {
		var l Log
		var detail []byte
		if err := rows.Scan(&l.ID, &l.TS, &l.ActorType, &l.ActorID, &l.Action, &l.TargetType, &l.TargetID, &detail, &l.IP, &l.TraceID); err != nil {
			return nil, 0, err
		}
		l.Detail = detail
		out = append(out, l)
	}
	return out, total, rows.Err()
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
