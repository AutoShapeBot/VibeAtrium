package identity

import (
	"context"
	"errors"
	"fmt"
	"regexp"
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
	Code     *string `json:"code"`
	Sort     *int    `json:"sort"`
	Status   string  `json:"status"`
}

var deptCodePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,39}$`)

// normalizeDeptCode validates the optional department code. The code is reserved
// for stable machine references and future LLM-assisted suggestions.
func normalizeDeptCode(raw string) (string, error) {
	code := strings.TrimSpace(raw)
	if code == "" {
		return "", nil
	}
	if !deptCodePattern.MatchString(code) {
		return "", platform.Validation("部门编码需为 1–40 位字母、数字、点、下划线或中划线，且以字母或数字开头")
	}
	return code, nil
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
	if len([]rune(in.Name)) > 80 {
		return nil, platform.Validation("部门名称不能超过 80 个字符")
	}
	codeRaw := ""
	if in.Code != nil {
		codeRaw = *in.Code
	}
	code, err := normalizeDeptCode(codeRaw)
	if err != nil {
		return nil, err
	}
	sort := 0
	if in.Sort != nil {
		sort = *in.Sort
	}
	if in.ParentID != nil {
		p := strings.TrimSpace(*in.ParentID)
		if p == "" {
			in.ParentID = nil
		} else {
			var status string
			err := s.pool.QueryRow(ctx, `SELECT status FROM departments WHERE dept_id=$1`, p).Scan(&status)
			if err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return nil, platform.Validation("上级部门不存在")
				}
				return nil, err
			}
			if status != "active" {
				return nil, platform.Validation("上级部门已停用，不能在其下新增部门")
			}
			in.ParentID = &p
		}
	}
	var id string
	err = s.pool.QueryRow(ctx, `INSERT INTO departments(parent_id, name, code, sort, status)
		VALUES ($1, $2, NULLIF($3,''), $4, COALESCE(NULLIF($5,''),'active')) RETURNING dept_id`,
		in.ParentID, in.Name, code, sort, in.Status).Scan(&id)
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
		name := strings.TrimSpace(in.Name)
		if len([]rune(name)) > 80 {
			return nil, platform.Validation("部门名称不能超过 80 个字符")
		}
		cur.Name = name
	}
	if in.Code != nil {
		code, err := normalizeDeptCode(*in.Code)
		if err != nil {
			return nil, err
		}
		cur.Code = code
	}
	if in.Sort != nil {
		cur.Sort = *in.Sort
	}
	if in.Status != "" {
		if in.Status != "active" && in.Status != "disabled" {
			return nil, platform.Validation("无效的部门状态")
		}
		cur.Status = in.Status
	}
	if in.ParentID != nil {
		p := strings.TrimSpace(*in.ParentID)
		if p == "" {
			cur.ParentID = nil
		} else {
			if p == id {
				return nil, platform.Validation("部门不能作为自己的上级")
			}
			var exists bool
			if err := s.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM departments WHERE dept_id=$1)`, p).Scan(&exists); err != nil {
				return nil, err
			}
			if !exists {
				return nil, platform.Validation("上级部门不存在")
			}
			// Walk up from the candidate parent; meeting this department means a cycle.
			var cycle bool
			if err := s.pool.QueryRow(ctx, `WITH RECURSIVE up AS (
				SELECT dept_id, parent_id FROM departments WHERE dept_id=$1
				UNION ALL
				SELECT d.dept_id, d.parent_id FROM departments d JOIN up ON d.dept_id = up.parent_id
			) SELECT EXISTS(SELECT 1 FROM up WHERE dept_id=$2)`, p, id).Scan(&cycle); err != nil {
				return nil, err
			}
			if cycle {
				return nil, platform.Validation("不能将部门移动到其下级部门之下")
			}
			var parentStatus string
			if err := s.pool.QueryRow(ctx, `SELECT status FROM departments WHERE dept_id=$1`, p).Scan(&parentStatus); err != nil {
				return nil, err
			}
			sameParent := cur.ParentID != nil && *cur.ParentID == p
			if parentStatus != "active" && !sameParent {
				return nil, platform.Validation("上级部门已停用，不能将部门移入其下")
			}
			cur.ParentID = &p
		}
	}
	if cur.Status == "disabled" {
		var activeChildren int
		if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM departments WHERE parent_id=$1 AND status='active'`, id).Scan(&activeChildren); err != nil {
			return nil, err
		}
		if activeChildren > 0 {
			return nil, platform.Conflict(fmt.Sprintf("该部门下仍有 %d 个启用的下级部门，请先停用或调整它们", activeChildren))
		}
	}
	_, err = s.pool.Exec(ctx, `UPDATE departments SET parent_id=$2, name=$3, code=NULLIF($4,''), sort=$5, status=$6, updated_at=now() WHERE dept_id=$1`,
		id, cur.ParentID, cur.Name, cur.Code, cur.Sort, cur.Status)
	if err != nil {
		return nil, mapUniqueErr(err, "部门编码已存在")
	}
	return s.GetDepartment(ctx, id)
}

// DeleteDepartment removes an unreferenced department. Departments with history
// (children, users, apps, classes, grants) must be disabled instead of deleted.
func (s *Service) DeleteDepartment(ctx context.Context, id string) error {
	if _, err := s.GetDepartment(ctx, id); err != nil {
		return err
	}
	var children, users, apps, classes, grants int
	err := s.pool.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM departments WHERE parent_id=$1),
		(SELECT count(*) FROM users WHERE dept_id=$1),
		(SELECT count(*) FROM applications WHERE dept_id=$1),
		(SELECT count(*) FROM class_groups WHERE college_dept_id=$1),
		(SELECT count(*) FROM app_grants WHERE subject_type='department' AND subject_id=$1)`, id).
		Scan(&children, &users, &apps, &classes, &grants)
	if err != nil {
		return err
	}
	if children+users+apps+classes+grants > 0 {
		return platform.Conflict(fmt.Sprintf(
			"该部门仍被引用（下级部门 %d、用户 %d、应用 %d、班级 %d、可见范围授权 %d），请先迁移或清理；如需保留历史归属请改用「停用」",
			children, users, apps, classes, grants))
	}
	_, err = s.pool.Exec(ctx, `DELETE FROM departments WHERE dept_id=$1`, id)
	return err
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

func normalizeEducationLevel(v string) (string, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return "undergrad", nil
	}
	if v != "undergrad" && v != "postgrad" {
		return "", platform.Validation("培养层次只能是本科（undergrad）或研究生（postgrad）")
	}
	return v, nil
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
	level, err := normalizeEducationLevel(in.EducationLevel)
	if err != nil {
		return "", err
	}
	in.EducationLevel = level
	var status string
	err = s.pool.QueryRow(ctx, `SELECT status FROM departments WHERE dept_id=$1`, in.CollegeDeptID).Scan(&status)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", platform.Validation("学院不存在")
		}
		return "", err
	}
	if status != "active" {
		return "", platform.Validation("所属学院已停用，不能在其下新建班级")
	}
	var id string
	err = s.pool.QueryRow(ctx, `INSERT INTO class_groups(college_dept_id, major, grade, name, education_level)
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
	if v := strings.TrimSpace(in.CollegeDeptID); v != "" && v != cur.CollegeDeptID {
		var status string
		if err := s.pool.QueryRow(ctx, `SELECT status FROM departments WHERE dept_id=$1`, v).Scan(&status); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, platform.Validation("学院不存在")
			}
			return nil, err
		}
		if status != "active" {
			return nil, platform.Validation("目标学院已停用，不能将班级迁入")
		}
		cur.CollegeDeptID = v
	}
	if v := strings.TrimSpace(in.Major); v != "" {
		cur.Major = v
	}
	if v := strings.TrimSpace(in.Grade); v != "" {
		cur.Grade = v
	}
	if v := strings.TrimSpace(in.Name); v != "" {
		cur.Name = v
	}
	if v := strings.TrimSpace(in.EducationLevel); v != "" {
		level, err := normalizeEducationLevel(v)
		if err != nil {
			return nil, err
		}
		cur.EducationLevel = level
	}
	_, err = s.pool.Exec(ctx, `UPDATE class_groups SET college_dept_id=$2, major=$3, grade=$4, name=$5, education_level=$6, updated_at=now() WHERE class_id=$1`,
		id, cur.CollegeDeptID, cur.Major, cur.Grade, cur.Name, cur.EducationLevel)
	if err != nil {
		var pe *pgconn.PgError
		if errors.As(err, &pe) && pe.Code == "23503" {
			return nil, platform.Validation("学院不存在")
		}
		return nil, mapUniqueErr(err, "同学院、专业、年级、层次下已有同名班级")
	}
	return s.GetClassGroup(ctx, id)
}

// DeleteClassGroup removes a class that no user is assigned to.
func (s *Service) DeleteClassGroup(ctx context.Context, id string) error {
	if _, err := s.GetClassGroup(ctx, id); err != nil {
		return err
	}
	var students int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM users WHERE class_id=$1`, id).Scan(&students); err != nil {
		return err
	}
	if students > 0 {
		return platform.Conflict(fmt.Sprintf("仍有 %d 名学生归属于该班级，请先在用户管理中调整这些学生的班级", students))
	}
	_, err := s.pool.Exec(ctx, `DELETE FROM class_groups WHERE class_id=$1`, id)
	return err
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
