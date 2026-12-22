package identity

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AutoShapeBot/VibeAtrium/internal/platform"
)

var usernameRe = regexp.MustCompile(`^[a-zA-Z0-9._-]{3,50}$`)

type Service struct {
	pool          *pgxpool.Pool
	failThreshold int
	lockMinutes   int
}

func New(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool, failThreshold: 5, lockMinutes: 10}
}

type User struct {
	ID              string     `json:"id"`
	Username        string     `json:"username"`
	DisplayName     string     `json:"displayName"`
	IdentityType    string     `json:"identityType"`
	Email           string     `json:"email"`
	Mobile          string     `json:"mobile"`
	EmployeeNo      string     `json:"employeeNo"`
	StudentNo       string     `json:"studentNo"`
	DeptID          string     `json:"deptId"`
	DeptName        string     `json:"deptName"`
	Title           string     `json:"title"`
	EducationLevel  string     `json:"educationLevel"`
	Grade           string     `json:"grade"`
	Major           string     `json:"major"`
	ClassID         *string    `json:"classId"`
	ClassName       string     `json:"className"`
	Status          string     `json:"status"`
	Roles           []string   `json:"roles"`
	HasPassword     bool       `json:"hasPassword"`
	LastLoginAt     *time.Time `json:"lastLoginAt"`
	CreatedAt       time.Time  `json:"createdAt"`
}

// BootstrapAdmin creates the root department and an initial admin if the users table is empty.
func (s *Service) BootstrapAdmin(ctx context.Context, username, password string) (created bool, err error) {
	var n int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&n); err != nil {
		return false, err
	}
	if n > 0 {
		return false, nil
	}
	hash, err := HashPassword(password)
	if err != nil {
		return false, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)

	var deptID string
	if err := tx.QueryRow(ctx, `INSERT INTO departments(name, code) VALUES ('学校', 'root') RETURNING dept_id`).Scan(&deptID); err != nil {
		return false, err
	}
	var userID string
	if err := tx.QueryRow(ctx, `INSERT INTO users(username, password_hash, identity_type, display_name, dept_id, title)
		VALUES ($1, $2, 'staff', '平台管理员', $3, '管理员') RETURNING user_id`, username, hash, deptID).Scan(&userID); err != nil {
		return false, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO user_roles(user_id, role_code) VALUES ($1, 'platform_admin')`, userID); err != nil {
		return false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	return true, nil
}

// VerifyLogin validates credentials and applies lockout. It returns the user on success.
func (s *Service) VerifyLogin(ctx context.Context, username, password, ip string) (*User, error) {
	var uid, hash, status string
	var lockedUntil *time.Time
	err := s.pool.QueryRow(ctx, `SELECT user_id, COALESCE(password_hash,''), status, locked_until FROM users WHERE username=$1`, username).
		Scan(&uid, &hash, &status, &lockedUntil)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, platform.Unauthorized("用户名或密码错误")
		}
		return nil, err
	}
	if status != "active" {
		return nil, platform.Forbidden("账号已被禁用，请联系管理员")
	}
	if lockedUntil != nil && lockedUntil.After(time.Now()) {
		return nil, platform.Forbidden("登录失败次数过多，请稍后再试")
	}
	if hash == "" {
		return nil, platform.Unauthorized("用户名或密码错误")
	}
	ok, err := VerifyPassword(password, hash)
	if err != nil || !ok {
		_, _ = s.pool.Exec(ctx, `UPDATE users SET failed_login_count = failed_login_count + 1,
			locked_until = CASE WHEN failed_login_count + 1 >= $2 THEN now() + make_interval(mins => $3) ELSE locked_until END,
			updated_at = now() WHERE user_id=$1`, uid, s.failThreshold, s.lockMinutes)
		return nil, platform.Unauthorized("用户名或密码错误")
	}
	_, _ = s.pool.Exec(ctx, `UPDATE users SET failed_login_count=0, locked_until=NULL, last_login_at=now(), updated_at=now() WHERE user_id=$1`, uid)
	return s.GetUser(ctx, uid)
}

func (s *Service) CreateSession(ctx context.Context, userID, ip, ua string) (string, error) {
	var sid string
	err := s.pool.QueryRow(ctx, `INSERT INTO sessions(user_id, expires_at, ip, user_agent)
		VALUES ($1, now() + interval '24 hours', $2, $3) RETURNING session_id`, userID, ip, ua).Scan(&sid)
	return sid, err
}

func (s *Service) DeleteSession(ctx context.Context, sessionID string) error {
	_, err := s.pool.Exec(ctx, `UPDATE sessions SET revoked_at=now() WHERE session_id=$1 AND revoked_at IS NULL`, sessionID)
	return err
}

func (s *Service) RevokeUserSessions(ctx context.Context, tx pgx.Tx, userID string) error {
	_, err := tx.Exec(ctx, `UPDATE sessions SET revoked_at=now() WHERE user_id=$1 AND revoked_at IS NULL`, userID)
	return err
}

// UserBySession resolves a session id to an active user.
func (s *Service) UserBySession(ctx context.Context, sessionID string) (*User, error) {
	var uid string
	err := s.pool.QueryRow(ctx, `SELECT user_id FROM sessions WHERE session_id=$1 AND revoked_at IS NULL AND expires_at > now()`, sessionID).Scan(&uid)
	if err != nil {
		return nil, err
	}
	u, err := s.GetUser(ctx, uid)
	if err != nil {
		return nil, err
	}
	if u.Status != "active" {
		return nil, platform.Unauthorized("账号已被禁用")
	}
	_, _ = s.pool.Exec(ctx, `UPDATE sessions SET last_seen_at=now() WHERE session_id=$1`, sessionID)
	return u, nil
}

func (s *Service) GetUser(ctx context.Context, id string) (*User, error) {
	row := s.pool.QueryRow(ctx, userSelect+` WHERE u.user_id=$1`, id)
	u, err := scanUser(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, platform.NotFound("用户不存在")
		}
		return nil, err
	}
	u.Roles, _ = s.rolesOf(ctx, u.ID)
	return u, nil
}

const userSelect = `SELECT u.user_id, u.username, u.display_name, u.identity_type,
	COALESCE(u.email,''), COALESCE(u.mobile,''), COALESCE(u.employee_no,''), COALESCE(u.student_no,''),
	u.dept_id, d.name, COALESCE(u.title,''), COALESCE(u.education_level,''), COALESCE(u.grade,''), COALESCE(u.major,''),
	u.class_id, COALESCE(c.name,''), u.status, u.password_hash IS NOT NULL, u.last_login_at, u.created_at
	FROM users u JOIN departments d ON d.dept_id=u.dept_id LEFT JOIN class_groups c ON c.class_id=u.class_id`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanUser(row rowScanner) (*User, error) {
	var u User
	err := row.Scan(&u.ID, &u.Username, &u.DisplayName, &u.IdentityType,
		&u.Email, &u.Mobile, &u.EmployeeNo, &u.StudentNo,
		&u.DeptID, &u.DeptName, &u.Title, &u.EducationLevel, &u.Grade, &u.Major,
		&u.ClassID, &u.ClassName, &u.Status, &u.HasPassword, &u.LastLoginAt, &u.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (s *Service) rolesOf(ctx context.Context, userID string) ([]string, error) {
	rows, err := s.pool.Query(ctx, `SELECT role_code FROM user_roles WHERE user_id=$1 ORDER BY role_code`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var r string
		if err := rows.Scan(&r); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

type UserFilter struct {
	Q            string
	DeptID       string
	ClassID      string
	IdentityType string
	Status       string
	Page         int
	PageSize     int
}

func (s *Service) ListUsers(ctx context.Context, f UserFilter) ([]User, int, error) {
	if f.Page < 1 {
		f.Page = 1
	}
	if f.PageSize < 1 {
		f.PageSize = 20
	}
	where := `WHERE 1=1`
	args := []any{}
	add := func(cond string, v any) {
		args = append(args, v)
		where += " AND " + cond + " $" + itoa(len(args))
	}
	if f.Q != "" {
		args = append(args, f.Q)
		n := "$" + itoa(len(args))
		where += ` AND (u.username ILIKE '%'||` + n + `::text||'%' OR u.display_name ILIKE '%'||` + n + `::text||'%' OR COALESCE(u.student_no,'') ILIKE '%'||` + n + `::text||'%' OR COALESCE(u.employee_no,'') ILIKE '%'||` + n + `::text||'%')`
	}
	if f.DeptID != "" {
		add("u.dept_id =", f.DeptID)
	}
	if f.ClassID != "" {
		add("u.class_id =", f.ClassID)
	}
	if f.IdentityType != "" {
		add("u.identity_type =", f.IdentityType)
	}
	if f.Status != "" {
		add("u.status =", f.Status)
	}
	var total int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM users u `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args = append(args, f.PageSize, (f.Page-1)*f.PageSize)
	rows, err := s.pool.Query(ctx, userSelect+` `+where+` ORDER BY u.created_at DESC LIMIT $`+itoa(len(args)-1)+` OFFSET $`+itoa(len(args)), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []User{}
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *u)
	}
	for i := range out {
		out[i].Roles, _ = s.rolesOf(ctx, out[i].ID)
	}
	return out, total, rows.Err()
}

type UserInput struct {
	Username       string   `json:"username"`
	Password       string   `json:"password"`
	DisplayName    string   `json:"displayName"`
	IdentityType   string   `json:"identityType"`
	Email          string   `json:"email"`
	Mobile         string   `json:"mobile"`
	EmployeeNo     string   `json:"employeeNo"`
	StudentNo      string   `json:"studentNo"`
	DeptID         string   `json:"deptId"`
	Title          string   `json:"title"`
	EducationLevel string   `json:"educationLevel"`
	Grade          string   `json:"grade"`
	Major          string   `json:"major"`
	ClassID        *string  `json:"classId"`
	Roles          []string `json:"roles"`
}

func validIdentityType(t string) bool {
	return t == "staff" || t == "undergrad" || t == "postgrad"
}

func (s *Service) CreateUser(ctx context.Context, in UserInput) (*User, error) {
	in.Username = strings.TrimSpace(in.Username)
	in.DisplayName = strings.TrimSpace(in.DisplayName)
	if !usernameRe.MatchString(in.Username) {
		return nil, platform.Validation("用户名需为 3-50 位字母、数字或 . _ -")
	}
	if in.DisplayName == "" {
		return nil, platform.Validation("显示名不能为空")
	}
	if !validIdentityType(in.IdentityType) {
		in.IdentityType = "staff"
	}
	if len(in.Password) < 8 {
		return nil, platform.Validation("初始密码至少 8 位")
	}
	hash, err := HashPassword(in.Password)
	if err != nil {
		return nil, err
	}
	if in.DeptID == "" {
		return nil, platform.Validation("所属部门不能为空")
	}
	if in.IdentityType != "staff" && in.EducationLevel == "" {
		if in.IdentityType == "undergrad" {
			in.EducationLevel = "undergrad"
		} else {
			in.EducationLevel = "postgrad"
		}
	}
	var id string
	err = s.pool.QueryRow(ctx, `INSERT INTO users(username, password_hash, identity_type, display_name, email, mobile, employee_no, student_no, dept_id, title, education_level, grade, major, class_id)
		VALUES ($1,$2,$3,$4,NULLIF($5,''),NULLIF($6,''),NULLIF($7,''),NULLIF($8,''),$9,NULLIF($10,''),NULLIF($11,''),NULLIF($12,''),NULLIF($13,''),$14)
		RETURNING user_id`,
		in.Username, hash, in.IdentityType, in.DisplayName, in.Email, in.Mobile, in.EmployeeNo, in.StudentNo,
		in.DeptID, in.Title, in.EducationLevel, in.Grade, in.Major, in.ClassID).Scan(&id)
	if err != nil {
		return nil, mapUniqueErr(err, "用户名、邮箱、工号或学号已存在")
	}
	if len(in.Roles) == 0 {
		in.Roles = []string{"user"}
	}
	if err := s.SetRoles(ctx, id, in.Roles); err != nil {
		return nil, err
	}
	return s.GetUser(ctx, id)
}

type UserUpdate struct {
	DisplayName    *string   `json:"displayName"`
	Email          *string   `json:"email"`
	Mobile         *string   `json:"mobile"`
	EmployeeNo     *string   `json:"employeeNo"`
	StudentNo      *string   `json:"studentNo"`
	DeptID         *string   `json:"deptId"`
	Title          *string   `json:"title"`
	EducationLevel *string   `json:"educationLevel"`
	Grade          *string   `json:"grade"`
	Major          *string   `json:"major"`
	ClassID        *string   `json:"classId"`
	IdentityType   *string   `json:"identityType"`
}

func (s *Service) UpdateUser(ctx context.Context, id string, in UserUpdate) (*User, error) {
	cur, err := s.GetUser(ctx, id)
	if err != nil {
		return nil, err
	}
	if in.DisplayName != nil {
		cur.DisplayName = strings.TrimSpace(*in.DisplayName)
	}
	if in.Email != nil {
		cur.Email = *in.Email
	}
	if in.Mobile != nil {
		cur.Mobile = *in.Mobile
	}
	if in.EmployeeNo != nil {
		cur.EmployeeNo = *in.EmployeeNo
	}
	if in.StudentNo != nil {
		cur.StudentNo = *in.StudentNo
	}
	if in.DeptID != nil {
		cur.DeptID = *in.DeptID
	}
	if in.Title != nil {
		cur.Title = *in.Title
	}
	if in.EducationLevel != nil {
		cur.EducationLevel = *in.EducationLevel
	}
	if in.Grade != nil {
		cur.Grade = *in.Grade
	}
	if in.Major != nil {
		cur.Major = *in.Major
	}
	if in.ClassID != nil {
		if *in.ClassID == "" {
			cur.ClassID = nil
		} else {
			cur.ClassID = in.ClassID
		}
	}
	if in.IdentityType != nil && validIdentityType(*in.IdentityType) {
		cur.IdentityType = *in.IdentityType
	}
	_, err = s.pool.Exec(ctx, `UPDATE users SET display_name=$2, email=NULLIF($3,''), mobile=NULLIF($4,''), employee_no=NULLIF($5,''), student_no=NULLIF($6,''),
		dept_id=$7, title=NULLIF($8,''), education_level=NULLIF($9,''), grade=NULLIF($10,''), major=NULLIF($11,''), class_id=$12, identity_type=$13, updated_at=now()
		WHERE user_id=$1`,
		id, cur.DisplayName, cur.Email, cur.Mobile, cur.EmployeeNo, cur.StudentNo, cur.DeptID, cur.Title, cur.EducationLevel, cur.Grade, cur.Major, cur.ClassID, cur.IdentityType)
	if err != nil {
		return nil, mapUniqueErr(err, "邮箱、工号或学号已存在")
	}
	return s.GetUser(ctx, id)
}

func (s *Service) SetUserStatus(ctx context.Context, id, status string) error {
	if status != "active" && status != "disabled" && status != "resigned" {
		return platform.Validation("无效的状态")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `UPDATE users SET status=$2, updated_at=now() WHERE user_id=$1`, id, status)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return platform.NotFound("用户不存在")
	}
	if status != "active" {
		if err := s.RevokeUserSessions(ctx, tx, id); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (s *Service) ResetPassword(ctx context.Context, id, newPassword string) error {
	if len(newPassword) < 8 {
		return platform.Validation("新密码至少 8 位")
	}
	hash, err := HashPassword(newPassword)
	if err != nil {
		return err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `UPDATE users SET password_hash=$2, failed_login_count=0, locked_until=NULL, updated_at=now() WHERE user_id=$1`, id, hash)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return platform.NotFound("用户不存在")
	}
	if err := s.RevokeUserSessions(ctx, tx, id); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Service) SetRoles(ctx context.Context, userID string, roles []string) error {
	valid := map[string]bool{"user": true, "platform_admin": true, "auditor": true}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `DELETE FROM user_roles WHERE user_id=$1 AND role_code <> 'user'`, userID); err != nil {
		return err
	}
	// ensure baseline 'user' role always present
	if _, err := tx.Exec(ctx, `INSERT INTO user_roles(user_id, role_code) VALUES ($1,'user') ON CONFLICT DO NOTHING`, userID); err != nil {
		return err
	}
	for _, r := range roles {
		if !valid[r] || r == "user" {
			continue
		}
		if _, err := tx.Exec(ctx, `INSERT INTO user_roles(user_id, role_code) VALUES ($1,$2) ON CONFLICT DO NOTHING`, userID, r); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

type Role struct {
	Code        string `json:"code"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

func (s *Service) ListRoles(ctx context.Context) ([]Role, error) {
	rows, err := s.pool.Query(ctx, `SELECT code, name, description FROM roles ORDER BY code`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Role{}
	for rows.Next() {
		var r Role
		if err := rows.Scan(&r.Code, &r.Name, &r.Description); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func mapUniqueErr(err error, msg string) error {
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" {
		return platform.Conflict(msg)
	}
	return err
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	neg := n < 0
	if neg {
		n = -n
	}
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
