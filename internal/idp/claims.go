package idp

import (
	"context"
	"errors"

	"github.com/zitadel/oidc/v3/pkg/oidc"
	"github.com/zitadel/oidc/v3/pkg/op"
)

// ScopeDepartment carries organization & identity claims (dept_id, dept_name, identity_type, ...).
const ScopeDepartment = "department"

// SetUserinfoFromRequest implements op.CanSetUserinfoFromRequest: fills ID token / userinfo claims.
func (s *Storage) SetUserinfoFromRequest(ctx context.Context, userinfo *oidc.UserInfo, request op.IDTokenRequest, scopes []string) error {
	return s.setUserinfo(ctx, userinfo, request.GetSubject(), scopes)
}

func (s *Storage) setUserinfo(ctx context.Context, ui *oidc.UserInfo, userID string, scopes []string) error {
	u, err := s.identity.GetUser(ctx, userID)
	if err != nil {
		return err
	}
	if u.Status != "active" {
		return errors.New("user is not active")
	}
	ui.Subject = u.ID
	for _, sc := range scopes {
		switch sc {
		case oidc.ScopeProfile:
			ui.PreferredUsername = u.Username
			ui.Name = u.DisplayName
		case oidc.ScopeEmail:
			if u.Email != "" {
				ui.Email = u.Email
				ui.EmailVerified = oidc.Bool(true)
			}
		case oidc.ScopePhone:
			if u.Mobile != "" {
				ui.PhoneNumber = u.Mobile
				ui.PhoneNumberVerified = oidc.Bool(true)
			}
		case ScopeDepartment:
			ui.AppendClaims("dept_id", u.DeptID)
			ui.AppendClaims("dept_name", u.DeptName)
			ui.AppendClaims("identity_type", u.IdentityType)
			if u.Title != "" {
				ui.AppendClaims("title", u.Title)
			}
			if u.EmployeeNo != "" {
				ui.AppendClaims("employee_no", u.EmployeeNo)
			}
			if u.StudentNo != "" {
				ui.AppendClaims("student_no", u.StudentNo)
			}
			if u.EducationLevel != "" {
				ui.AppendClaims("education_level", u.EducationLevel)
			}
			if u.Grade != "" {
				ui.AppendClaims("grade", u.Grade)
			}
			if u.Major != "" {
				ui.AppendClaims("major", u.Major)
			}
			if u.ClassName != "" {
				ui.AppendClaims("class_name", u.ClassName)
			}
		}
	}
	return nil
}
