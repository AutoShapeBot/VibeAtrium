package identity

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/csv"
	"io"
	"strings"

	"github.com/AutoShapeBot/VibeAtrium/internal/platform"
)

type ImportFailure struct {
	Row        int    `json:"row"`
	Identifier string `json:"identifier"`
	Message    string `json:"message"`
}

type ImportResult struct {
	Total   int             `json:"total"`
	Created int             `json:"created"`
	Failed  []ImportFailure `json:"failed"`
}

func randomPassword() string {
	b := make([]byte, 9)
	_, _ = rand.Read(b)
	return "Va-" + base64.RawURLEncoding.EncodeToString(b)
}

func normIdentityType(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "staff", "teacher", "教职工", "教师", "员工":
		return "staff"
	case "undergrad", "本科生", "本科":
		return "undergrad"
	case "postgrad", "研究生", "硕士", "博士":
		return "postgrad"
	default:
		return ""
	}
}

// ImportUsersCSV imports staff/students from a UTF-8 CSV with a header row.
// Recognised headers (Chinese or English): username, display_name, identity_type,
// employee_no, student_no, email, mobile, dept, title, education_level, grade,
// major, class_name, password.
func (s *Service) ImportUsersCSV(ctx context.Context, r io.Reader) (*ImportResult, error) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	cr.LazyQuotes = true
	records, err := cr.ReadAll()
	if err != nil {
		return nil, platform.Validation("CSV 解析失败: " + err.Error())
	}
	return s.importRecords(ctx, records)
}

// ImportUsers imports staff/students from a CSV or XLSX file (format detected by extension, then magic bytes).
func (s *Service) ImportUsers(ctx context.Context, filename string, r io.Reader) (*ImportResult, error) {
	data, err := io.ReadAll(io.LimitReader(r, MaxImportBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, platform.Validation("导入文件为空")
	}
	if len(data) > MaxImportBytes {
		return nil, platform.Validation("导入文件超过 10MB 上限")
	}
	lower := strings.ToLower(strings.TrimSpace(filename))
	if strings.HasSuffix(lower, ".xls") {
		return nil, platform.Validation("暂不支持旧版 .xls，请另存为 .xlsx 或 .csv 后导入")
	}
	isXLSX := strings.HasSuffix(lower, ".xlsx") || (!strings.HasSuffix(lower, ".csv") && len(data) > 4 && data[0] == 'P' && data[1] == 'K')
	var records [][]string
	if isXLSX {
		rows, err := parseXLSX(data)
		if err != nil {
			return nil, err
		}
		records = rows
	} else {
		cr := csv.NewReader(bytes.NewReader(data))
		cr.FieldsPerRecord = -1
		cr.LazyQuotes = true
		recs, err := cr.ReadAll()
		if err != nil {
			return nil, platform.Validation("CSV 解析失败: " + err.Error())
		}
		records = recs
	}
	return s.importRecords(ctx, records)
}

// importRecords applies a header + rows table (from CSV or XLSX) to the user directory.
func (s *Service) importRecords(ctx context.Context, records [][]string) (*ImportResult, error) {
	if len(records) < 2 {
		return nil, platform.Validation("导入文件至少需要表头与一行数据")
	}
	if len(records)-1 > MaxImportRows {
		return nil, platform.Validation("单次导入最多 2000 行数据，请拆分后重试")
	}
	header := records[0]
	idx := map[string]int{}
	for i, h := range header {
		idx[strings.ToLower(strings.TrimSpace(strings.TrimPrefix(h, "\ufeff")))] = i
	}
	col := func(row []string, keys ...string) string {
		for _, k := range keys {
			if i, ok := idx[k]; ok && i < len(row) {
				return strings.TrimSpace(row[i])
			}
		}
		return ""
	}
	res := &ImportResult{Failed: []ImportFailure{}}
	for ri, row := range records[1:] {
		lineNo := ri + 2
		if len(row) == 0 || strings.TrimSpace(strings.Join(row, "")) == "" {
			continue
		}
		res.Total++
		username := col(row, "username", "登录名", "账号")
		display := col(row, "display_name", "姓名", "显示名")
		idTypeRaw := col(row, "identity_type", "身份类型")
		idType := normIdentityType(idTypeRaw)
		deptKey := col(row, "dept", "部门", "学院", "dept_name")
		fail := func(msg string) {
			res.Failed = append(res.Failed, ImportFailure{Row: lineNo, Identifier: username, Message: msg})
		}
		if username == "" || !usernameRe.MatchString(username) {
			fail("用户名缺失或格式不合法（3-50 位字母数字._-）")
			continue
		}
		if display == "" {
			fail("姓名不能为空")
			continue
		}
		if idType == "" {
			idType = "staff"
		}
		if deptKey == "" {
			fail("部门/学院不能为空")
			continue
		}
		deptID, err := s.FindDeptByNameOrCode(ctx, deptKey)
		if err != nil {
			fail("找不到部门/学院: " + deptKey)
			continue
		}
		in := UserInput{
			Username:     username,
			DisplayName:  display,
			IdentityType: idType,
			EmployeeNo:   col(row, "employee_no", "工号"),
			StudentNo:    col(row, "student_no", "学号"),
			Email:        col(row, "email", "邮箱"),
			Mobile:       col(row, "mobile", "手机", "手机号"),
			DeptID:       deptID,
			Title:        col(row, "title", "岗位", "职称"),
			Grade:        col(row, "grade", "年级"),
			Major:        col(row, "major", "专业"),
			Roles:        []string{"user"},
		}
		level := normIdentityType(col(row, "education_level", "培养层次"))
		if level == "" {
			if idType == "undergrad" {
				level = "undergrad"
			} else if idType == "postgrad" {
				level = "postgrad"
			}
		}
		in.EducationLevel = level
		classKey := col(row, "class_name", "班级")
		if idType != "staff" && classKey != "" && in.Major != "" && in.Grade != "" {
			cid, err := s.EnsureClassGroup(ctx, ClassGroupInput{
				CollegeDeptID: deptID, Major: in.Major, Grade: in.Grade, Name: classKey, EducationLevel: level,
			})
			if err != nil {
				fail("创建班级失败: " + err.Error())
				continue
			}
			in.ClassID = &cid
		}
		pwd := col(row, "password", "密码")
		if pwd == "" {
			pwd = randomPassword()
		}
		in.Password = pwd
		if _, err := s.CreateUser(ctx, in); err != nil {
			fail(err.Error())
			continue
		}
		res.Created++
	}
	return res, nil
}

const StudentImportTemplate = "username,display_name,identity_type,student_no,email,dept,education_level,grade,major,class_name,password\n" +
	"2024001,张三,本科生,2024001,zhangsan@example.edu.cn,计算机学院,undergrad,2024,计算机科学与技术,计算机2401班,\n" +
	"2023002,李四,研究生,2023002,lisi@example.edu.cn,计算机学院,postgrad,2023,软件工程,软工2301班,\n"

const StaffImportTemplate = "username,display_name,identity_type,employee_no,email,dept,title,password\n" +
	"t1001,王老师,教职工,1001,wang@example.edu.cn,计算机学院,讲师,\n"
