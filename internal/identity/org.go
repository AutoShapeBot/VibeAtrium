package identity

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/AutoShapeBot/VibeAtrium/internal/platform"
)

type Department struct {
	ID       string  `json:"id"`
	ParentID *string `json:"parentId"`
	Name     string  `json:"name"`
	Code     string  `json:"code"`
	Sort     int     `json:"sort"`
	Status   string  `json:"status"`
}

type DepartmentInput struct {
	ParentID *string `json:"parentId"`
	Name     string  `json:"name"`
	Code     string  `json:"code"`
	Sort     int     `json:"sort"`
	Status   string  `json:"status"`
}

func (s *Service) ListDepartments(ctx context.Context) ([]Department, error) {
	rows, err := s.pool.Query(ctx, `SELECT dept_id, parent_id, name, COALESCE(code,''), sort, status FROM departments ORDER BY sort, name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Department{}
	for rows.Next() {
		var d Department
		if err := rows.Scan(&d.ID, &d.ParentID, &d.Name, &d.Code, &d.Sort, &d.Status); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Service) GetDepartment(ctx context.Context, id string) (*Department, error) {
	var d Department
	err := s.pool.QueryRow(ctx, `SELECT dept_id, parent_id, name, COALESCE(code,''), sort, status FROM departments WHERE dept_id=$1`, id).
		Scan(&d.ID, &d.ParentID, &d.Name, &d.Code, &d.Sort, &d.Status)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, platform.NotFound("部门不存在")
		}
		return nil, err
	}
	return &d, nil
}

func (s *Service) CreateDepartment(ctx context.Context, in DepartmentInput) (*Department, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return nil, platform.Validation("部门名称不能为空")
	}
	if in.ParentID != nil && *in.ParentID == "" {
		in.ParentID = nil
	}
	var id string
	err := s.pool.QueryRow(ctx, `INSERT INTO departments(parent_id, name, code, sort, status)
		VALUES ($1, $2, NULLIF($3,''), $4, COALESCE(NULLIF($5,''),'active')) RETURNING dept_id`,
		in.ParentID, in.Name, in.Code, in.Sort, in.Status).Scan(&id)
	if err != nil {
		return nil, mapUniqueErr(err, "部门编码已存在")
	}
	return s.GetDepartment(ctx, id)
}

func (s *Service) UpdateDepartment(ctx context.Context, id string, in DepartmentInput) (*Department, error) {
	cur, err := s.GetDepartment(ctx, id)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.Name) != "" {
		cur.Name = strings.TrimSpace(in.Name)
	}
	cur.Code = in.Code
	cur.Sort = in.Sort
	if in.Status != "" {
		if in.Status != "active" && in.Status != "disabled" {
			return nil, platform.Validation("无效的部门状态")
		}
		cur.Status = in.Status
	}
	if in.ParentID != nil {
		p := *in.ParentID
		if p == id {
			return nil, platform.Validation("部门不能作为自己的上级")
		}
		if p == "" {
			cur.ParentID = nil
		} else {
			cur.ParentID = &p
		}
	}
	_, err = s.pool.Exec(ctx, `UPDATE departments SET parent_id=$2, name=$3, code=NULLIF($4,''), sort=$5, status=$6, updated_at=now() WHERE dept_id=$1`,
		id, cur.ParentID, cur.Name, cur.Code, cur.Sort, cur.Status)
	if err != nil {
		return nil, mapUniqueErr(err, "部门编码已存在")
	}
	return s.GetDepartment(ctx, id)
}

type ClassGroup struct {
	ID             string `json:"id"`
	CollegeDeptID  string `json:"collegeDeptId"`
	CollegeName    string `json:"collegeName"`
	Major          string `json:"major"`
	Grade          string `json:"grade"`
	Name           string `json:"name"`
	EducationLevel string `json:"educationLevel"`
}

type ClassGroupInput struct {
	CollegeDeptID  string `json:"collegeDeptId"`
	Major          string `json:"major"`
	Grade          string `json:"grade"`
	Name           string `json:"name"`
	EducationLevel string `json:"educationLevel"`
}

func (s *Service) ListClassGroups(ctx context.Context, collegeDeptID string) ([]ClassGroup, error) {
	q := `SELECT c.class_id, c.college_dept_id, d.name, c.major, c.grade, c.name, c.education_level
		FROM class_groups c JOIN departments d ON d.dept_id=c.college_dept_id WHERE 1=1`
	args := []any{}
	if collegeDeptID != "" {
		args = append(args, collegeDeptID)
		q += ` AND c.college_dept_id=$1`
	}
	q += ` ORDER BY c.grade DESC, c.major, c.name`
	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ClassGroup{}
	for rows.Next() {
		var c ClassGroup
		if err := rows.Scan(&c.ID, &c.CollegeDeptID, &c.CollegeName, &c.Major, &c.Grade, &c.Name, &c.EducationLevel); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Service) CreateClassGroup(ctx context.Context, in ClassGroupInput) (*ClassGroup, error) {
	id, err := s.EnsureClassGroup(ctx, in)
	if err != nil {
		return nil, err
	}
	return s.GetClassGroup(ctx, id)
}

func (s *Service) EnsureClassGroup(ctx context.Context, in ClassGroupInput) (string, error) {
	in.Major = strings.TrimSpace(in.Major)
	in.Grade = strings.TrimSpace(in.Grade)
	in.Name = strings.TrimSpace(in.Name)
	if in.CollegeDeptID == "" || in.Major == "" || in.Grade == "" || in.Name == "" {
		return "", platform.Validation("班级需填写学院、专业、年级与班名")
	}
	if in.EducationLevel == "" {
		in.EducationLevel = "undergrad"
	}
	var id string
	err := s.pool.QueryRow(ctx, `INSERT INTO class_groups(college_dept_id, major, grade, name, education_level)
		VALUES ($1,$2,$3,$4,$5)
		ON CONFLICT (college_dept_id, major, grade, name, education_level)
		DO UPDATE SET updated_at=now() RETURNING class_id`,
		in.CollegeDeptID, in.Major, in.Grade, in.Name, in.EducationLevel).Scan(&id)
	if err != nil {
		var pe *pgconn.PgError
		if errors.As(err, &pe) && pe.Code == "23503" {
			return "", platform.Validation("学院不存在")
		}
		return "", err
	}
	return id, nil
}

func (s *Service) GetClassGroup(ctx context.Context, id string) (*ClassGroup, error) {
	var c ClassGroup
	err := s.pool.QueryRow(ctx, `SELECT c.class_id, c.college_dept_id, d.name, c.major, c.grade, c.name, c.education_level
		FROM class_groups c JOIN departments d ON d.dept_id=c.college_dept_id WHERE c.class_id=$1`, id).
		Scan(&c.ID, &c.CollegeDeptID, &c.CollegeName, &c.Major, &c.Grade, &c.Name, &c.EducationLevel)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, platform.NotFound("班级不存在")
		}
		return nil, err
	}
	return &c, nil
}

func (s *Service) UpdateClassGroup(ctx context.Context, id string, in ClassGroupInput) (*ClassGroup, error) {
	cur, err := s.GetClassGroup(ctx, id)
	if err != nil {
		return nil, err
	}
	if in.CollegeDeptID != "" {
		cur.CollegeDeptID = in.CollegeDeptID
	}
	if in.Major != "" {
		cur.Major = in.Major
	}
	if in.Grade != "" {
		cur.Grade = in.Grade
	}
	if in.Name != "" {
		cur.Name = in.Name
	}
	if in.EducationLevel != "" {
		cur.EducationLevel = in.EducationLevel
	}
	_, err = s.pool.Exec(ctx, `UPDATE class_groups SET college_dept_id=$2, major=$3, grade=$4, name=$5, education_level=$6, updated_at=now() WHERE class_id=$1`,
		id, cur.CollegeDeptID, cur.Major, cur.Grade, cur.Name, cur.EducationLevel)
	if err != nil {
		return nil, mapUniqueErr(err, "同学院、专业、年级下已有同名班级")
	}
	return s.GetClassGroup(ctx, id)
}

// FindDeptByNameOrCode finds an active department by exact name or code.
func (s *Service) FindDeptByNameOrCode(ctx context.Context, key string) (string, error) {
	var id string
	err := s.pool.QueryRow(ctx, `SELECT dept_id FROM departments WHERE (name=$1 OR code=$1) AND status='active' ORDER BY sort LIMIT 1`, key).Scan(&id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", platform.NotFound("部门不存在: " + key)
		}
		return "", err
	}
	return id, nil
}
