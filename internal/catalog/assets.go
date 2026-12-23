package catalog

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/AutoShapeBot/VibeAtrium/internal/audit"
	"github.com/AutoShapeBot/VibeAtrium/internal/platform"
)
var allowedMimes = map[string]string{
	"application/pdf": ".pdf",
	"image/jpeg":      ".jpg",
	"image/png":       ".png",
}

// UploadAttachment validates and stores an application evidence attachment.
func (s *Service) UploadAttachment(ctx context.Context, actor *platform.AuthUser, appID, fileName string, size int64, r io.Reader) (*Attachment, error) {
	app, err := s.GetApp(ctx, appID)
	if err != nil {
		return nil, err
	}
	if !actor.IsAdmin() && !app.hasOwner(actor.ID) {
		return nil, platform.Forbidden("只能为自己负责的应用上传附件")
	}
	maxMB := s.settings.GetInt(ctx, "attachment.max_size_mb")
	if maxMB <= 0 {
		maxMB = 10
	}
	if size > int64(maxMB)<<20 {
		return nil, platform.Validation("附件超过大小限制")
	}
	data, err := io.ReadAll(io.LimitReader(r, int64(maxMB)<<20+1))
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, platform.Validation("附件为空")
	}
	if len(data) > int(maxMB)<<20 {
		return nil, platform.Validation("附件超过大小限制")
	}
	sniffed := http.DetectContentType(data)
	if i := strings.Index(sniffed, ";"); i >= 0 {
		sniffed = sniffed[:i]
	}
	ext, ok := allowedMimes[sniffed]
	if !ok {
		return nil, platform.Validation("仅支持 PDF、JPG、PNG 格式的附件")
	}
	maxCount := s.settings.GetInt(ctx, "attachment.max_count")
	if maxCount <= 0 {
		maxCount = 5
	}
	var count int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM app_attachments WHERE app_id=$1 AND review_id IS NULL`, appID).Scan(&count); err != nil {
		return nil, err
	}
	if count >= maxCount {
		return nil, platform.Validation("待提交的附件数量已达上限，请删除或先提交已有附件")
	}
	sum := sha256.Sum256(data)
	key := "apps/" + appID + "/" + randomHex(12) + ext
	if err := s.storage.Save(key, bytes.NewReader(data)); err != nil {
		return nil, err
	}
	base := filepath.Base(fileName)
	if base == "." || base == "/" || base == "" {
		base = "attachment" + ext
	}
	var id string
	err = s.pool.QueryRow(ctx, `INSERT INTO app_attachments(app_id, file_name, mime, size_bytes, sha256, storage_key, uploaded_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING attachment_id`,
		appID, base, sniffed, len(data), hex.EncodeToString(sum[:]), key, actor.ID).Scan(&id)
	if err != nil {
		if derr := s.storage.Delete(key); derr != nil {
			slog.Warn("delete orphan attachment file failed", "err", derr, "key", key)
		}
		return nil, err
	}
	_ = s.audit.Log(ctx, audit.Entry{ActorID: actor.ID, Action: "app.attachment_uploaded", TargetType: "application", TargetID: appID, Detail: map[string]any{"attachmentId": id, "fileName": base, "size": len(data)}})
	return s.GetAttachment(ctx, id)
}

// DeleteAttachment removes an attachment that has not yet been submitted with a review.
func (s *Service) DeleteAttachment(ctx context.Context, actor *platform.AuthUser, appID, attachmentID string) error {
	app, err := s.GetApp(ctx, appID)
	if err != nil {
		return err
	}
	if !actor.IsAdmin() && !app.hasOwner(actor.ID) {
		return platform.Forbidden("只能管理自己负责的应用附件")
	}
	var key string
	var reviewID *string
	err = s.pool.QueryRow(ctx, `SELECT storage_key, review_id FROM app_attachments WHERE attachment_id=$1 AND app_id=$2`, attachmentID, appID).Scan(&key, &reviewID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return platform.NotFound("附件不存在")
		}
		return err
	}
	if reviewID != nil && !actor.IsAdmin() {
		return platform.Conflict("已提交审核的附件不能删除")
	}
	if _, err := s.pool.Exec(ctx, `DELETE FROM app_attachments WHERE attachment_id=$1`, attachmentID); err != nil {
		return err
	}
	// Remove the physical file after the row is gone; a failure here leaves an orphan
	// file but never breaks the delete request.
	if err := s.storage.Delete(key); err != nil {
		slog.Warn("delete attachment file failed", "err", err, "key", key, "attachment", attachmentID)
	}
	_ = s.audit.Log(ctx, audit.Entry{ActorID: actor.ID, Action: "app.attachment_deleted", TargetType: "application", TargetID: appID,
		Detail: map[string]any{"attachmentId": attachmentID}})
	return nil
}

type Grant struct {
	ID          string  `json:"id"`
	SubjectType string  `json:"subjectType"`
	SubjectID   *string `json:"subjectId"`
	SubjectName string  `json:"subjectName"`
}

type GrantInput struct {
	SubjectType string  `json:"subjectType"`
	SubjectID   *string `json:"subjectId"`
}

func (s *Service) ListGrants(ctx context.Context, appID string) ([]Grant, error) {
	rows, err := s.pool.Query(ctx, `SELECT g.grant_id, g.subject_type, g.subject_id,
		CASE g.subject_type WHEN 'department' THEN COALESCE(d.name,'') WHEN 'user' THEN COALESCE(u.display_name,'') ELSE '全员' END
		FROM app_grants g
		LEFT JOIN departments d ON g.subject_type='department' AND d.dept_id=g.subject_id
		LEFT JOIN users u ON g.subject_type='user' AND u.user_id=g.subject_id
		WHERE g.app_id=$1 ORDER BY g.subject_type, 3`, appID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Grant{}
	for rows.Next() {
		var g Grant
		if err := rows.Scan(&g.ID, &g.SubjectType, &g.SubjectID, &g.SubjectName); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// ReplaceGrants replaces the full visibility grant set for an app.
func (s *Service) ReplaceGrants(ctx context.Context, actor *platform.AuthUser, appID string, grants []GrantInput) error {
	if !actor.IsAdmin() {
		return platform.Forbidden("只有管理员可以调整应用可见范围")
	}
	if _, err := s.GetApp(ctx, appID); err != nil {
		return err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `DELETE FROM app_grants WHERE app_id=$1`, appID); err != nil {
		return err
	}
	seen := map[string]bool{}
	hasAll := false
	for _, g := range grants {
		key := g.SubjectType
		var sid *string
		switch g.SubjectType {
		case "all":
			hasAll = true
		case "department":
			if g.SubjectID == nil || *g.SubjectID == "" {
				return platform.Validation("部门授权缺少部门 ID")
			}
			var exists bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM departments WHERE dept_id=$1)`, *g.SubjectID).Scan(&exists); err != nil {
				return err
			}
			if !exists {
				return platform.Validation("授权部门不存在")
			}
			sid = g.SubjectID
			key += ":" + *sid
		case "user":
			if g.SubjectID == nil || *g.SubjectID == "" {
				return platform.Validation("用户授权缺少用户 ID")
			}
			var exists bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE user_id=$1)`, *g.SubjectID).Scan(&exists); err != nil {
				return err
			}
			if !exists {
				return platform.Validation("授权用户不存在")
			}
			sid = g.SubjectID
			key += ":" + *sid
		default:
			return platform.Validation("不支持的授权对象类型")
		}
		if hasAll && g.SubjectType != "all" {
			continue
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		if _, err := tx.Exec(ctx, `INSERT INTO app_grants(app_id, subject_type, subject_id, created_by) VALUES ($1,$2,$3,$4)`, appID, g.SubjectType, sid, actor.ID); err != nil {
			return err
		}
	}
	if len(seen) == 0 {
		// default to all if nothing remains
		if _, err := tx.Exec(ctx, `INSERT INTO app_grants(app_id, subject_type, subject_id, created_by) VALUES ($1,'all',NULL,$2)`, appID, actor.ID); err != nil {
			return err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	_ = s.audit.Log(ctx, audit.Entry{ActorID: actor.ID, Action: "app.grants_updated", TargetType: "application", TargetID: appID, Detail: map[string]any{"count": len(grants)}})
	return nil
}
