package settings

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Service reads and writes runtime system settings stored in system_settings.
type Service struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

// Defaults are inserted at startup if missing.
var Defaults = map[string]any{
	"site.name":                "VibeAtrium",
	"site.logo":                "",
	"listed.default_days":      90,
	"attachment.max_size_mb":   10,
	"attachment.max_count":     5,
	"attachment.required.new":  false,
	"attachment.required.renew": false,
	"attachment.required.change": false,
	"attachment.required.to_sso": false,
	"attachment.prompt":        "请先下载申请表完成两级会签，上传签字盖章扫描件后再提交。",
	"template.version":         "1.0",
	"login.fail_threshold":     5,
	"login.lock_minutes":       10,
}

func (s *Service) EnsureDefaults(ctx context.Context) error {
	for k, v := range Defaults {
		b, _ := json.Marshal(v)
		if _, err := s.pool.Exec(ctx, `INSERT INTO system_settings(key, value) VALUES ($1, $2::jsonb) ON CONFLICT (key) DO NOTHING`, k, string(b)); err != nil {
			return err
		}
	}
	return nil
}

// Get returns the raw JSON value for key, or the default / nil.
func (s *Service) Get(ctx context.Context, key string) (json.RawMessage, error) {
	var raw []byte
	err := s.pool.QueryRow(ctx, `SELECT value FROM system_settings WHERE key=$1`, key).Scan(&raw)
	if err != nil {
		if def, ok := Defaults[key]; ok {
			return json.Marshal(def)
		}
		return nil, err
	}
	return raw, nil
}

func (s *Service) GetString(ctx context.Context, key string) string {
	raw, err := s.Get(ctx, key)
	if err != nil {
		return ""
	}
	var v string
	if json.Unmarshal(raw, &v) == nil {
		return v
	}
	return ""
}

func (s *Service) GetInt(ctx context.Context, key string) int {
	raw, err := s.Get(ctx, key)
	if err != nil {
		return 0
	}
	var v int
	if json.Unmarshal(raw, &v) == nil {
		return v
	}
	var f float64
	if json.Unmarshal(raw, &f) == nil {
		return int(f)
	}
	if n, err := strconv.Atoi(string(raw)); err == nil {
		return n
	}
	return 0
}

func (s *Service) GetBool(ctx context.Context, key string) bool {
	raw, err := s.Get(ctx, key)
	if err != nil {
		return false
	}
	var v bool
	_ = json.Unmarshal(raw, &v)
	return v
}

func (s *Service) All(ctx context.Context) (map[string]json.RawMessage, error) {
	rows, err := s.pool.Query(ctx, `SELECT key, value FROM system_settings`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]json.RawMessage{}
	for rows.Next() {
		var k string
		var raw []byte
		if err := rows.Scan(&k, &raw); err != nil {
			return nil, err
		}
		out[k] = raw
	}
	for k, v := range Defaults {
		if _, ok := out[k]; !ok {
			b, _ := json.Marshal(v)
			out[k] = b
		}
	}
	return out, nil
}

// SetMany updates arbitrary keys in one statement batch.
func (s *Service) SetMany(ctx context.Context, values map[string]any, by string) error {
	for k, v := range values {
		if _, known := Defaults[k]; !known {
			return fmt.Errorf("unknown setting: %s", k)
		}
		b, err := json.Marshal(v)
		if err != nil {
			return err
		}
		if _, err := s.pool.Exec(ctx, `INSERT INTO system_settings(key, value, updated_by, updated_at) VALUES ($1, $2::jsonb, $3, now())
			ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value, updated_by=EXCLUDED.updated_by, updated_at=now()`, k, string(b), by); err != nil {
			return err
		}
	}
	return nil
}
