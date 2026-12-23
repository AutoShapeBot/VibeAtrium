package catalog

import (
	"context"
	"testing"
)

func TestValidateURL(t *testing.T) {
	cases := []struct {
		in string
		ok bool
	}{
		{"https://app.example.edu.cn/login", true},
		{"http://10.0.0.5:8080/x", true},
		{"", false},
		{"ftp://example.com/x", false},
		{"javascript:alert(1)", false},
		{"https://user:pass@example.com/", false},
		{"http://169.254.169.254/latest/meta-data", false},
		{"http://metadata.google.internal/", false},
	}
	for _, c := range cases {
		err := validateURL(c.in)
		if c.ok && err != nil {
			t.Errorf("validateURL(%q) unexpected error: %v", c.in, err)
		}
		if !c.ok && err == nil {
			t.Errorf("validateURL(%q) expected error", c.in)
		}
	}
}

func TestBuildChangeDiff(t *testing.T) {
	s := &Service{}
	ctx := context.Background()
	app := &Application{
		Name: "旧名称", Summary: "旧简介", EntryURL: "https://a.example/", DeptID: "d1", DeptName: "计算机学院",
		Category: "教学", Tags: []string{"教学", "展示"}, Environment: "prod",
	}
	ptr := func(v string) *string { return &v }

	if _, _, err := s.buildChangeDiff(ctx, app, nil); err == nil {
		t.Fatal("nil changes should be rejected")
	}
	if _, _, err := s.buildChangeDiff(ctx, app, &AppChanges{}); err == nil {
		t.Fatal("empty changes should be rejected")
	}
	if _, _, err := s.buildChangeDiff(ctx, app, &AppChanges{Name: ptr("旧名称")}); err == nil {
		t.Fatal("unchanged value should be rejected")
	}
	if _, _, err := s.buildChangeDiff(ctx, app, &AppChanges{EntryURL: ptr("ftp://bad")}); err == nil {
		t.Fatal("invalid entry url should be rejected")
	}
	if _, _, err := s.buildChangeDiff(ctx, app, &AppChanges{Name: ptr("   ")}); err == nil {
		t.Fatal("blank name should be rejected")
	}
	if _, _, err := s.buildChangeDiff(ctx, app, &AppChanges{Environment: ptr("staging")}); err == nil {
		t.Fatal("invalid environment should be rejected")
	}

	changes, diffs, err := s.buildChangeDiff(ctx, app, &AppChanges{
		Name:        ptr(" 新名称 "),
		EntryURL:    ptr("https://b.example/"),
		Summary:     ptr("旧简介"), // unchanged
		Tags:        &[]string{" 展示 ", "", "展示", "新标签"},
		Environment: ptr("test"),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if changes.Name == nil || *changes.Name != "新名称" {
		t.Errorf("name not trimmed/kept: %+v", changes.Name)
	}
	if changes.Summary != nil {
		t.Errorf("unchanged summary should be nil, got %q", *changes.Summary)
	}
	if changes.Tags == nil || len(*changes.Tags) != 2 || (*changes.Tags)[0] != "展示" || (*changes.Tags)[1] != "新标签" {
		t.Errorf("tags not cleaned properly: %+v", changes.Tags)
	}
	if changes.Environment == nil || *changes.Environment != "test" {
		t.Errorf("environment not captured")
	}
	fields := map[string]FieldDiff{}
	for _, d := range diffs {
		fields[d.Field] = d
	}
	for _, f := range []string{"name", "entryUrl", "tags", "environment"} {
		if _, ok := fields[f]; !ok {
			t.Errorf("missing diff for %s", f)
		}
	}
	if len(diffs) != 4 {
		t.Errorf("expected 4 diffs, got %d: %+v", len(diffs), diffs)
	}
	if fields["environment"].New != "测试" {
		t.Errorf("environment diff should be human readable, got %q", fields["environment"].New)
	}
}
