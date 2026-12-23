package catalog

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/AutoShapeBot/VibeAtrium/internal/platform"
)

// AppChanges is the payload accepted for a "change" review (post-publish metadata edits).
// Pointers are used so that "absent" and "empty string" are distinguishable.
type AppChanges struct {
	Name        *string   `json:"name,omitempty"`
	Summary     *string   `json:"summary,omitempty"`
	Icon        *string   `json:"icon,omitempty"`
	EntryURL    *string   `json:"entryUrl,omitempty"`
	DeptID      *string   `json:"deptId,omitempty"`
	Category    *string   `json:"category,omitempty"`
	Tags        *[]string `json:"tags,omitempty"`
	Environment *string   `json:"environment,omitempty"`
	Contact     *string   `json:"contact,omitempty"`
	Description *string   `json:"description,omitempty"`
}

// FieldDiff is a human-readable old/new pair stored in the review snapshot.
type FieldDiff struct {
	Field string `json:"field"`
	Label string `json:"label"`
	Old   string `json:"old"`
	New   string `json:"new"`
}

var changeFieldLabels = map[string]string{
	"name":        "应用名称",
	"summary":     "一句话简介",
	"icon":        "图标地址",
	"entryUrl":    "入口 URL",
	"deptId":      "归属部门",
	"category":    "分类",
	"tags":        "标签",
	"environment": "环境",
	"contact":     "负责人联系方式",
	"description": "详细说明",
}

func dashIfEmpty(s string) string {
	if strings.TrimSpace(s) == "" {
		return "—"
	}
	return s
}

func envLabel(v string) string {
	if v == "test" {
		return "测试"
	}
	return "生产"
}

// buildChangeDiff validates the proposed changes against the current app and returns
// a cleaned copy containing only fields that actually differ, plus readable diffs.
func (s *Service) buildChangeDiff(ctx context.Context, app *Application, in *AppChanges) (*AppChanges, []FieldDiff, error) {
	if in == nil {
		return nil, nil, platform.Validation("缺少变更内容")
	}
	out := &AppChanges{}
	var diffs []FieldDiff
	addDiff := func(field, oldVal, newVal string) {
		diffs = append(diffs, FieldDiff{Field: field, Label: changeFieldLabels[field], Old: dashIfEmpty(oldVal), New: dashIfEmpty(newVal)})
	}
	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		if name == "" {
			return nil, nil, platform.Validation("应用名称不能为空")
		}
		if name != app.Name {
			out.Name = &name
			addDiff("name", app.Name, name)
		}
	}
	if in.Summary != nil {
		v := strings.TrimSpace(*in.Summary)
		if v != app.Summary {
			out.Summary = &v
			addDiff("summary", app.Summary, v)
		}
	}
	if in.Icon != nil {
		v := strings.TrimSpace(*in.Icon)
		if v != app.Icon {
			out.Icon = &v
			addDiff("icon", app.Icon, v)
		}
	}
	if in.EntryURL != nil {
		v := strings.TrimSpace(*in.EntryURL)
		if err := validateURL(v); err != nil {
			return nil, nil, err
		}
		if v != app.EntryURL {
			out.EntryURL = &v
			addDiff("entryUrl", app.EntryURL, v)
		}
	}
	if in.DeptID != nil {
		v := strings.TrimSpace(*in.DeptID)
		if v != "" && v != app.DeptID {
			var name string
			err := s.pool.QueryRow(ctx, `SELECT name FROM departments WHERE dept_id=$1`, v).Scan(&name)
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, nil, platform.Validation("归属部门不存在")
			}
			if err != nil {
				return nil, nil, err
			}
			out.DeptID = &v
			addDiff("deptId", app.DeptName, name)
		}
	}
	if in.Category != nil {
		v := strings.TrimSpace(*in.Category)
		if v != app.Category {
			out.Category = &v
			addDiff("category", app.Category, v)
		}
	}
	if in.Tags != nil {
		clean := make([]string, 0, len(*in.Tags))
		seen := map[string]bool{}
		for _, t := range *in.Tags {
			t = strings.TrimSpace(t)
			if t == "" || seen[t] {
				continue
			}
			seen[t] = true
			clean = append(clean, t)
		}
		cur := strings.Join(app.Tags, "、")
		next := strings.Join(clean, "、")
		if next != cur {
			out.Tags = &clean
			addDiff("tags", cur, next)
		}
	}
	if in.Environment != nil {
		v := strings.TrimSpace(*in.Environment)
		if v != "prod" && v != "test" {
			return nil, nil, platform.Validation("环境只能是 prod 或 test")
		}
		if v != app.Environment {
			out.Environment = &v
			addDiff("environment", envLabel(app.Environment), envLabel(v))
		}
	}
	if in.Contact != nil {
		v := strings.TrimSpace(*in.Contact)
		if v != app.Contact {
			out.Contact = &v
			addDiff("contact", app.Contact, v)
		}
	}
	if in.Description != nil {
		v := strings.TrimSpace(*in.Description)
		if v != app.Description {
			out.Description = &v
			addDiff("description", app.Description, v)
		}
	}
	if len(diffs) == 0 {
		return nil, nil, platform.Validation("未检测到任何变更内容")
	}
	return out, diffs, nil
}

// applyChangesTx writes the approved change set to the application row.
func (s *Service) applyChangesTx(ctx context.Context, tx pgx.Tx, appID string, c *AppChanges) error {
	if c == nil {
		return platform.Validation("缺少变更内容")
	}
	if c.Name != nil && strings.TrimSpace(*c.Name) == "" {
		return platform.Validation("应用名称不能为空")
	}
	if c.EntryURL != nil {
		if err := validateURL(*c.EntryURL); err != nil {
			return err
		}
	}
	if c.Environment != nil && *c.Environment != "prod" && *c.Environment != "test" {
		return platform.Validation("环境只能是 prod 或 test")
	}
	_, err := tx.Exec(ctx, `UPDATE applications SET
		name        = COALESCE($2, name),
		summary     = COALESCE($3, summary),
		icon        = NULLIF(COALESCE($4, icon, ''), ''),
		entry_url   = COALESCE($5, entry_url),
		dept_id     = COALESCE($6::uuid, dept_id),
		category    = NULLIF(COALESCE($7, category, ''), ''),
		tags        = COALESCE($8, tags),
		environment = COALESCE($9, environment),
		contact     = NULLIF(COALESCE($10, contact, ''), ''),
		description = NULLIF(COALESCE($11, description, ''), ''),
		updated_at  = now()
		WHERE app_id=$1`,
		appID, c.Name, c.Summary, c.Icon, c.EntryURL, c.DeptID, c.Category, c.Tags, c.Environment, c.Contact, c.Description)
	if err != nil {
		var pe *pgconn.PgError
		if errors.As(err, &pe) && pe.Code == "23503" {
			return platform.Validation("归属部门不存在")
		}
		return err
	}
	return nil
}
